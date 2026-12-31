// Package runner starts the agents' command line tools (`claude -p`), reads their stream-json output,
// writes it to the log and streams it live to subscribers (SSE). It knows nothing about
// projects or agents: it receives the run described in HobStack's words (Spec), and an engine (engine.go)
// writes the command line.
package runner

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrBusy     = errors.New("the agent already has an active run")
	ErrNotFound = errors.New("run not found")
)

// Spec describes a run, whatever tool runs it: what the model gets, what it may do and where it works.
type Spec struct {
	ID      string               // the run's id (NewID()); generated if empty
	Key     string               // one active run per key (e.g. "agent-12")
	Dir     string               // working directory
	Prompt  string               // the turn message: sent on stdin (not as an argument: Windows caps a command line at 32767 characters) and shown in the start event
	Env     []string             // K=V added to the environment; non-empty = the inherited account variables are removed (see procEnv)
	HookEnv []string             // K=V appended to the environment without removing anything (the HOBSTACK_* variables of project hooks)
	OnBash  func(command string) // called after each Bash tool result (failed or not) with its command, from the reading goroutine: must not block; nil = none

	Engine string // the tool that runs it (EngineClaude...); "" = claude
	Model  string
	Effort string // "" = the model's default
	System string // added to the tool's own system prompt

	// The permissions, in Claude Code's rule syntax: "Bash", "Bash(git push:*)", "Edit(//dir/**)", "mcp__team__*".
	// Deny wins; what neither list names is refused (nobody is there to approve it).
	Allow, Deny []string

	MCPServers map[string]any // the run's MCP servers by name, as in Claude Code's configuration
	MCPFile    string         // the same servers, already in a 0600 file (they hold secrets); "" = none
	AddDirs    []string       // folders the run works with besides Dir
	PluginDirs []string       // Claude Code plugins (the project's Library)
	Hooks      []HookCmd
	BudgetUSD  float64 // 0 = no limit
	Resume     string  // the session to continue; "" = a new one
	Fork       bool    // continue Resume in a new session, leaving it as it is
	OneShot    bool    // nothing continues this run's session, so an engine may delete it at the end
}

// HookCmd is one Claude Code hook: the event, the tool matcher (PreToolUse / PostToolUse), the
// command that runs and its timeout in seconds (0 = the tool's default).
type HookCmd struct {
	Event, Matcher, Command string
	Timeout                 int
}

// Command is a Bash command run by the agent; OK is false when the result was is_error (failed or blocked).
type Command struct {
	Text string
	OK   bool
}

// Outcome is the result of a finished run, extracted from stream-json.
type Outcome struct {
	Engine        string // the tool that ran it (Spec.Engine); "" = claude
	RunID         string
	Status        string // "done", "failed" or "stopped"
	SessionID     string // for --resume
	Result        string // the agent's final text
	CostUSD       float64
	Tokens        int64 // input + cache + output, from the result's "usage"
	ContextTokens int64 // the context at the agent's last message (input + cache); 0 = unknown
	ContextWindow int64 // the main model's window; 0 = unknown
	Error         string
	Denials       []Denial     // actions refused by permissions
	Changes       []FileChange // files modified by the agent, in the order of the results
	Commands      []Command    // the Bash commands run (including the failed ones)
	ToolUses      []string     // the names of all tool_uses in the run (e.g. mcp__server__tool)
	RateLimit     *RateLimit   // the account limits from the last rate_limit_event; nil = the run did not report them
	NeedsAuth     []string     // MCP servers that reported status "needs-auth" in the init event (sign-in required)
	Init          *Init        // what claude's init event reported; nil = it sent none
}

// AuthFailed says whether the run failed because the project's Claude account is not signed in, LimitHit because that
// account is used up. Another engine has its own account, so its errors say nothing about the project's.
func (o Outcome) AuthFailed() bool {
	return o.onClaude() && o.Status == "failed" && IsAuthError(o.Error)
}
func (o Outcome) LimitHit() bool {
	return o.onClaude() && o.Status == "failed" && IsLimitError(o.Error)
}

// onClaude: only Claude Code reports the cost, the context and the account of a run.
func (o Outcome) onClaude() bool { return o.Engine == "" || o.Engine == EngineClaude }

// Init: what claude's system/init event reported: its version, the tools the run can call and each MCP server's
// status ("connected", "failed", "needs-auth"...).
type Init struct {
	Version string
	Tools   []string
	MCP     map[string]string
}

// HasToolsOf: whether the run got at least one tool of the MCP server (mcp__<server>__*).
func (in *Init) HasToolsOf(server string) bool {
	for _, t := range in.Tools {
		if strings.HasPrefix(t, "mcp__"+server+"__") {
			return true
		}
	}
	return false
}

// RateLimit: how much of the Claude account's limits is used (0..1) and when each window resets.
type RateLimit struct {
	Status         string // allowed, allowed_warning, rejected
	FiveHourUsed   float64
	FiveHourResets time.Time
	SevenDayUsed   float64
	SevenDayResets time.Time
}

// Run is a single `claude -p` execution. It keeps the event history in
// memory, so an SSE client that connects late receives everything.
type Run struct {
	ID        string    `json:"id"`
	Key       string    `json:"key"`
	Prompt    string    `json:"prompt"`
	StartedAt time.Time `json:"startedAt"`

	mu      sync.Mutex
	history [][]byte
	subs    map[chan []byte]struct{}
	done    bool
	status  string
	stopped bool
	reaped  bool         // stopped by HobStack after the result (claude did not exit on its own)
	onBash  func(string) // Spec.OnBash
	engine  string       // Spec.Engine
	log     *os.File
	cancel  context.CancelFunc

	activity atomic.Int64 // files modified + Bash commands so far (for report_done during the run)

	changedMu sync.Mutex
	changed   []string // the paths modified with Edit / Write so far, in order, with repeats (report_done's how_it_works)
}

// publish adds an event to the history and to the log and sends it to subscribers.
// It is called from two goroutines (stdout and stderr), hence under a mutex.
func (r *Run) publish(line []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.history = append(r.history, line)
	if r.log != nil {
		r.log.Write(line)
		r.log.Write([]byte("\n"))
	}
	for ch := range r.subs {
		select {
		case ch <- line:
		default:
			// the client cannot keep up; a refresh reloads the whole history
		}
	}
}

// Subscribe returns the history so far and a channel for what follows.
// If the run has already finished, the channel is nil and done is true.
func (r *Run) Subscribe() (replay [][]byte, ch chan []byte, done bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	replay = append([][]byte(nil), r.history...)
	if r.done {
		return replay, nil, true
	}
	ch = make(chan []byte, 1024)
	r.subs[ch] = struct{}{}
	return replay, ch, false
}

func (r *Run) Unsubscribe(ch chan []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.subs[ch]; ok {
		delete(r.subs, ch)
		close(ch)
	}
}

func (r *Run) finish(status string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.done = true
	r.status = status
	for ch := range r.subs {
		delete(r.subs, ch)
		close(ch)
	}
	if r.log != nil {
		r.log.Close()
		r.log = nil
	}
}

func (r *Run) Status() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.done {
		return "running"
	}
	return r.status
}

// Manager keeps track of the runs in the current process.
type Manager struct {
	logDir string

	mu        sync.Mutex
	claudeBin string // "" = Claude Code is not installed yet (SetClaude sets it after installation)
	runs      map[string]*Run
	active    map[string]string // Key -> the active run's id
	grok      toolSetup
	codex     toolSetup
}

func NewManager(claudeBin, logDir string) *Manager {
	return &Manager{
		claudeBin: claudeBin,
		logDir:    logDir,
		runs:      map[string]*Run{},
		active:    map[string]string{},
	}
}

// RemoveEmptyLogs deletes the empty run logs in dir, left by runs that never started (versions before 1.6
// created the file before starting claude). Call it at startup, before any run. Returns how many it removed.
func RemoveEmptyLogs(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if e.Type().IsRegular() && filepath.Ext(e.Name()) == ".jsonl" {
			if info, err := e.Info(); err == nil && info.Size() == 0 && os.Remove(filepath.Join(dir, e.Name())) == nil {
				n++
			}
		}
	}
	return n
}

func (m *Manager) Get(id string) (*Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.runs[id]
	if !ok {
		return nil, ErrNotFound
	}
	return r, nil
}

// Activity: how many files the run has modified and how many Bash commands it has run so far. ok = false if
// the run is not (or no longer) known.
func (m *Manager) Activity(id string) (int, bool) {
	r, err := m.Get(id)
	if err != nil {
		return 0, false
	}
	return int(r.activity.Load()), true
}

// ChangedFiles: the paths (absolute, as in the tool input) the run has modified with Edit / Write / MultiEdit /
// NotebookEdit so far, without repeats. ok = false if the run is not (or no longer) known.
func (m *Manager) ChangedFiles(id string) ([]string, bool) {
	r, err := m.Get(id)
	if err != nil {
		return nil, false
	}
	r.changedMu.Lock()
	defer r.changedMu.Unlock()
	seen := map[string]bool{}
	out := []string{}
	for _, p := range r.changed {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out, true
}

// Start starts the run described by spec. onDone (can be nil) is
// called once, from a goroutine, after the process has ended.
func (m *Manager) Start(spec Spec, onDone func(Outcome)) (*Run, error) {
	if spec.ID == "" {
		spec.ID = NewID()
	}
	m.mu.Lock()
	if _, busy := m.active[spec.Key]; busy {
		m.mu.Unlock()
		return nil, ErrBusy
	}
	m.active[spec.Key] = spec.ID // we reserve the slot before unlocking
	m.mu.Unlock()

	release := func() {
		m.mu.Lock()
		delete(m.active, spec.Key)
		m.mu.Unlock()
	}

	eng, err := engineFor(spec.Engine)
	if err != nil {
		release()
		return nil, err
	}
	l, err := eng.launch(m, spec)
	if err != nil {
		release()
		return nil, err
	}
	if l.cleanup != nil {
		free := release
		release = func() { l.cleanup(); free() } // before the slot is free: the next run writes its own files
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, l.bin, l.args...)
	cmd.Dir = spec.Dir
	cmd.Env = l.env
	if spec.Prompt != "" {
		cmd.Stdin = strings.NewReader(spec.Prompt) // -p without a text argument reads the turn from stdin
	}
	setProcessGroup(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		release()
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		release()
		return nil, err
	}
	logFile, err := os.Create(filepath.Join(m.logDir, spec.ID+".jsonl"))
	if err != nil {
		cancel()
		release()
		return nil, err
	}

	run := &Run{
		ID:        spec.ID,
		Key:       spec.Key,
		Prompt:    spec.Prompt,
		onBash:    spec.OnBash,
		engine:    spec.Engine,
		StartedAt: time.Now(),
		subs:      map[chan []byte]struct{}{},
		log:       logFile,
		cancel:    cancel,
	}

	if err := cmd.Start(); err != nil {
		logFile.Close()
		os.Remove(logFile.Name()) // nothing ran: no empty run log (the error goes to the app log through the caller)
		cancel()
		release()
		return nil, l.startError(err)
	}

	m.mu.Lock()
	m.runs[run.ID] = run
	m.mu.Unlock()

	run.publish(mustJSON(map[string]any{"type": "app_start", "prompt": spec.Prompt}))
	go m.pump(run, l, cmd, stdout, stderr, onDone)
	return run, nil
}

// AfterResultGrace: how long we wait for claude to exit after the "result" event. In -p, claude does not exit while it
// has a command started in the background (e.g. a dev server); the run would stay "working" forever, and new messages
// would sit in the queue. After the grace we stop the process (a variable, for tests).
// A result is not always the last one: when a resumed session has a background task that finished, claude answers
// its notification first as a turn of its own (an empty result), then starts the prompt's turn. A new turn after a
// result (system init, or the assistant writing) cancels the grace; it starts again at the next result.
var AfterResultGrace = 10 * time.Second

func (m *Manager) pump(run *Run, l launch, cmd *exec.Cmd, stdout, stderr io.Reader, onDone func(Outcome)) {
	tr := tracker{onBash: run.onBash, tool: l.name} // used only by the stdout goroutine, read after wg.Wait
	var stderrErr string                            // the last "Error: ..." line of stderr, from its own goroutine, read after wg.Wait
	var wg sync.WaitGroup
	wg.Add(2)

	exited := make(chan struct{}) // closed after cmd.Wait
	var graceMu sync.Mutex
	var grace *time.Timer // running between a result and either the process's exit or a new turn
	reap := func() {
		select {
		case <-exited:
			return
		default:
		}
		run.mu.Lock()
		run.reaped = true
		run.mu.Unlock()
		run.publish(mustJSON(map[string]any{"type": "app_stderr", "text": l.name + " did not exit after its result (a background command is still running); HobStack ended the run"}))
		endAfterResult(cmd)
	}
	// onEvent: the grace starts at each result and stops when a new turn begins
	onEvent := func(kind string) {
		graceMu.Lock()
		defer graceMu.Unlock()
		switch kind {
		case "result":
			if grace != nil {
				grace.Stop()
			}
			grace = time.AfterFunc(AfterResultGrace, reap)
		case "turn":
			if grace != nil {
				grace.Stop()
				grace = nil
			}
		}
	}

	// event: one event in our format, from the stdout goroutine
	event := func(line []byte) {
		tr.observe(line)
		onEvent(eventKind(line))
		run.activity.Store(int64(len(tr.changes) + len(tr.commands)))
		run.changedMu.Lock()
		for _, c := range tr.changes[len(run.changed):] {
			run.changed = append(run.changed, c.Path)
		}
		run.changedMu.Unlock()
		run.publish(line)
	}

	go func() {
		defer wg.Done()
		sc := bufio.NewScanner(stdout)
		// a stream-json line can exceed 64KB (e.g. a whole file that was read)
		sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
		for sc.Scan() {
			raw := append([]byte(nil), sc.Bytes()...)
			if l.translate == nil {
				event(raw)
				continue
			}
			for _, line := range l.translate(raw) {
				event(line)
			}
		}
	}()

	go func() {
		defer wg.Done()
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			run.publish(mustJSON(map[string]any{"type": "app_stderr", "text": sc.Text()}))
			if msg, ok := strings.CutPrefix(sc.Text(), "Error: "); ok {
				stderrErr = msg
			}
		}
	}()

	wg.Wait()
	waitErr := cmd.Wait()
	close(exited)
	graceMu.Lock()
	if grace != nil {
		grace.Stop()
	}
	graceMu.Unlock()

	run.mu.Lock()
	stopped := run.stopped
	if run.reaped && !stopped {
		waitErr = nil // the result had already arrived: the run ended normally
	}
	run.mu.Unlock()

	if l.translate != nil && !tr.hasResult && stderrErr != "" {
		waitErr = errors.New(l.name + ": " + stderrErr) // e.g. not signed in: grok says it only on stderr
	}
	out := tr.outcome(run.ID, waitErr, stopped)
	out.Engine = run.engine
	done := map[string]any{"type": "app_done", "status": out.Status}
	if out.Error != "" {
		done["error"] = out.Error
	}
	run.publish(mustJSON(done))
	run.finish(out.Status)

	if l.cleanup != nil {
		l.cleanup()
	}
	m.mu.Lock()
	if m.active[run.Key] == run.ID {
		delete(m.active, run.Key)
	}
	m.mu.Unlock()

	if onDone != nil {
		onDone(out)
	}
}

// Stop stops the run (the whole process group). The result comes through onDone.
func (m *Manager) Stop(id string) error {
	run, err := m.Get(id)
	if err != nil {
		return err
	}
	run.mu.Lock()
	run.stopped = true
	run.mu.Unlock()
	run.cancel()
	return nil
}

// ActiveCount: how many runs are running now (agents, wizard, draft).
func (m *Manager) ActiveCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.active)
}

// SetClaude changes the claude binary (after the in-app install).
func (m *Manager) SetClaude(bin string) {
	m.mu.Lock()
	m.claudeBin = bin
	m.mu.Unlock()
}

// Claude returns the claude binary in use ("" = missing).
func (m *Manager) Claude() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.claudeBin
}

// Shutdown stops all active runs (on Ctrl+C).
func (m *Manager) Shutdown() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.active))
	for _, id := range m.active {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Stop(id)
	}
}

// NewID generates a run id sortable by time: 20260929-130056-af8b6e.
func NewID() string {
	b := make([]byte, 3)
	rand.Read(b)
	return time.Now().Format("20060102-150405") + "-" + hex.EncodeToString(b)
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// eventKind: "result" for a result event, "turn" for what only a turn in progress writes (system init, an assistant
// message), "" for the rest (hooks, notifications, rate limits...), which do not change the grace.
func eventKind(line []byte) string {
	var ev struct {
		Type    string `json:"type"`
		Subtype string `json:"subtype"`
	}
	if json.Unmarshal(line, &ev) != nil {
		return ""
	}
	switch {
	case ev.Type == "result":
		return "result"
	case ev.Type == "assistant", ev.Type == "system" && ev.Subtype == "init":
		return "turn"
	}
	return ""
}

// winCmdLineMax: CreateProcess refuses a longer command line ("The filename or extension is too long").
const winCmdLineMax = 32767

// cmdLineLen: about the length of the command line Windows builds (each argument quoted, with a space).
func cmdLineLen(bin string, args []string) int {
	n := len(bin) + 2
	for _, a := range args {
		n += len(a) + 3
	}
	return n
}
