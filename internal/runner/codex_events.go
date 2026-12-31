package runner

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Codex's --json events are its own: threads, turns and items. They are translated here to Claude Code's stream-json.
// Three things are not in them and come from elsewhere: the refused calls and the content of the patches, which the guard
// writes down (CodexCall), and the context's size, which is in the session's file.

// CodexCall: a tool call the guard saw, one per line of ToolRules.Calls. Only the refused ones and the patches are there.
type CodexCall struct {
	Tool   string         `json:"tool"`
	Input  map[string]any `json:"input"`
	Denied string         `json:"denied,omitempty"` // why; "" = it ran
}

// CodexToolName: a tool of codex, as its hooks name it, in our words.
func CodexToolName(name string) string {
	switch name {
	case "apply_patch":
		return "Edit"
	case "view_image":
		return "Read"
	}
	return name
}

type codexTranslator struct {
	home, calls string
	run         string // before the item ids, which start again at every run
	model       string
	read        int64       // how much of calls was read
	patches     []CodexCall // not matched to a file_change yet
	started     map[string]bool
	denials     []map[string]any
	base        codexTokens // what the session had used before this run
	thread      string
	text        string // the last message
	lastError   string
}

func newCodexTranslator(spec Spec, home, calls string) *codexTranslator {
	t := &codexTranslator{home: home, calls: calls, run: spec.ID, model: spec.Model, started: map[string]bool{}}
	if spec.Resume != "" {
		t.base = readCodexSession(home, spec.Resume).Total
	}
	return t
}

type codexItem struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Text     string `json:"text"`
	Message  string `json:"message"`
	Severity string `json:"severity"`
	Status   string `json:"status"`
	Command  string `json:"command"`
	Output   string `json:"aggregated_output"`
	Exit     *int   `json:"exit_code"`
	Changes  []struct {
		Path string `json:"path"`
		Kind string `json:"kind"` // add, update, delete
	} `json:"changes"`
	Server string         `json:"server"`
	Tool   string         `json:"tool"`
	Args   map[string]any `json:"arguments"`
	Result *struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	} `json:"result"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
	Query string `json:"query"`
}

// line translates one line of output. A line that is not what we expect passes unchanged.
func (t *codexTranslator) line(raw []byte) [][]byte {
	var ev struct {
		Type    string      `json:"type"`
		Thread  string      `json:"thread_id"`
		Item    codexItem   `json:"item"`
		Usage   codexTokens `json:"usage"`
		Message string      `json:"message"`
		Error   struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &ev) != nil {
		return [][]byte{raw}
	}
	out := t.readCalls()
	switch ev.Type {
	case "thread.started":
		t.thread = ev.Thread
		out = append(out, mustJSON(map[string]any{"type": "system", "subtype": "init", "session_id": ev.Thread, "model": t.model}))
	case "item.started", "item.completed":
		out = append(out, t.item(ev.Item, ev.Type == "item.completed")...)
	case "error": // also a lost connection that codex tries again
		t.lastError = ev.Message
	case "turn.completed":
		out = append(out, t.result(ev.Usage, "")...)
	case "turn.failed":
		msg := ev.Error.Message
		if msg == "" {
			msg = t.lastError
		}
		if msg == "" {
			msg = "the turn failed"
		}
		out = append(out, t.result(codexTokens{}, msg)...)
	}
	return out
}

func (t *codexTranslator) item(it codexItem, done bool) [][]byte {
	id := t.run + "-" + it.ID
	switch it.Type {
	case "agent_message":
		if !done || it.Text == "" {
			return nil
		}
		t.text = it.Text
		return [][]byte{t.assistant(map[string]any{"type": "text", "text": it.Text})}
	case "command_execution":
		return t.step(id, "Bash", map[string]any{"command": unwrapShell(it.Command)}, done, it.Output,
			it.Status == "failed" || it.Status == "declined" || it.Exit != nil && *it.Exit != 0)
	case "mcp_tool_call":
		var texts []string
		if it.Result != nil {
			for _, c := range it.Result.Content {
				texts = append(texts, c.Text)
			}
		}
		if it.Error != nil {
			texts = append(texts, it.Error.Message)
		}
		if it.Args == nil {
			it.Args = map[string]any{}
		}
		return t.step(id, "mcp__"+it.Server+"__"+it.Tool, it.Args, done, strings.Join(texts, "\n"), it.Status == "failed" || it.Error != nil)
	case "web_search":
		return t.step(id, "WebSearch", map[string]any{"query": it.Query}, done, "", false)
	case "file_change":
		if done {
			return t.fileChange(id, it)
		}
	}
	return nil // reasoning, warnings, and the wrapper ("tool_call") around the calls above
}

// step: a call when it starts, its result when it ends.
func (t *codexTranslator) step(id, name string, input map[string]any, done bool, output string, failed bool) [][]byte {
	var out [][]byte
	if !t.started[id] {
		t.started[id] = true
		out = append(out, t.toolUse(id, name, input))
	}
	if done {
		out = append(out, t.toolResult(id, output, failed, nil))
	}
	return out
}

func (t *codexTranslator) assistant(blocks ...any) []byte {
	return mustJSON(map[string]any{"type": "assistant", "message": map[string]any{"role": "assistant", "content": blocks}})
}

func (t *codexTranslator) toolUse(id, name string, input map[string]any) []byte {
	return t.assistant(map[string]any{"type": "tool_use", "id": id, "name": name, "input": input})
}

func (t *codexTranslator) toolResult(id, text string, failed bool, change map[string]any) []byte {
	ev := map[string]any{"type": "user", "message": map[string]any{"role": "user",
		"content": []any{map[string]any{"type": "tool_result", "tool_use_id": id, "content": text, "is_error": failed}}}}
	if change != nil {
		ev["tool_use_result"] = change
	}
	return mustJSON(ev)
}

// readCalls takes what the guard wrote since the last event: a refused call is shown as one that failed.
func (t *codexTranslator) readCalls() [][]byte {
	f, err := os.Open(t.calls)
	if err != nil {
		return nil
	}
	defer f.Close()
	if _, err := f.Seek(t.read, io.SeekStart); err != nil {
		return nil
	}
	data, _ := io.ReadAll(f)
	end := bytes.LastIndexByte(data, '\n') + 1 // a line still being written waits
	t.read += int64(end)
	var out [][]byte
	for _, line := range bytes.Split(data[:end], []byte("\n")) {
		var c CodexCall
		if json.Unmarshal(line, &c) != nil {
			continue
		}
		if c.Denied == "" {
			t.patches = append(t.patches, c)
			continue
		}
		name, input := CodexToolName(c.Tool), c.Input
		delete(input, "cwd") // the guard's own note, not the agent's
		if patch, _ := input["command"].(string); name == "Edit" {
			input = map[string]any{"file_path": strings.Join(PatchPaths(patch), ", ")}
		}
		t.denials = append(t.denials, map[string]any{"tool_name": name, "tool_input": input})
		id := t.run + "-denied-" + itoa(len(t.denials))
		out = append(out, t.toolUse(id, name, input), t.toolResult(id, c.Denied, true, nil))
	}
	return out
}

func itoa(n int) string { return string(mustJSON(n)) }

// fileChange: one Edit or Write for each file of a patch, with its lines from the patch the guard saw.
func (t *codexTranslator) fileChange(id string, it codexItem) [][]byte {
	files := map[string]patchFile{}
	var paths []string
	for _, c := range it.Changes {
		paths = append(paths, c.Path)
	}
	// the newest patch on the same files: one that did not apply is in the list too, before it
	for i := len(t.patches) - 1; i >= 0; i-- {
		text, _ := t.patches[i].Input["command"].(string)
		cwd, _ := t.patches[i].Input["cwd"].(string)
		found := map[string]patchFile{}
		for _, f := range parsePatch(text) {
			p := f.path
			if !filepath.IsAbs(p) {
				p = filepath.Join(cwd, p)
			}
			found[p] = f
		}
		if len(found) > 0 && !slices.ContainsFunc(paths, func(p string) bool { _, ok := found[p]; return !ok }) {
			files = found
			t.patches = t.patches[i+1:]
			break
		}
	}
	failed := it.Status == "failed" || it.Status == "declined"
	var out [][]byte
	for i, c := range it.Changes {
		cid := id + "-" + itoa(i)
		f := files[c.Path]
		name, input := "Edit", map[string]any{"file_path": c.Path}
		var change map[string]any
		switch c.Kind {
		case "add":
			name = "Write"
			content := strings.Join(f.added(), "\n")
			input["content"] = content
			change = map[string]any{"type": "create", "content": content}
		case "delete":
			name = "Delete"
		default:
			change = map[string]any{"type": "update", "structuredPatch": f.numbered(c.Path)}
		}
		out = append(out, t.toolUse(cid, name, input), t.toolResult(cid, "", failed, change))
	}
	return out
}

// result ends the turn. codex counts the tokens of the whole session, so what it had before the run is taken off. The
// context is what the last request held.
func (t *codexTranslator) result(total codexTokens, failure string) [][]byte {
	s := readCodexSession(t.home, t.thread)
	if total == (codexTokens{}) {
		total = s.Total
	}
	var out [][]byte
	if s.Last.Input > 0 {
		out = append(out, mustJSON(map[string]any{"type": "assistant",
			"message": map[string]any{"role": "assistant", "content": []any{}, "usage": s.Last.usage()}}))
	}
	used := total.minus(t.base)
	t.base = total
	ev := map[string]any{"type": "result", "subtype": "success", "is_error": false, "session_id": t.thread, "result": t.text,
		"total_cost_usd": 0, "usage": used.usage()} // codex reports no cost
	if s.Window > 0 {
		ev["modelUsage"] = map[string]any{t.model: map[string]any{"outputTokens": used.Output, "contextWindow": s.Window}}
	}
	if failure != "" {
		ev["subtype"], ev["is_error"], ev["errors"] = "error_during_execution", true, []any{failure}
	}
	if len(t.denials) > 0 {
		ev["permission_denials"] = t.denials
	}
	return append(out, mustJSON(ev))
}

// codexTokens: Input includes the cached ones, unlike in Claude Code's usage.
type codexTokens struct {
	Input      int64 `json:"input_tokens"`
	Cached     int64 `json:"cached_input_tokens"`
	CacheWrite int64 `json:"cache_write_input_tokens"`
	Output     int64 `json:"output_tokens"`
}

func (c codexTokens) usage() map[string]any {
	return map[string]any{"input_tokens": max(0, c.Input-c.Cached-c.CacheWrite), "cache_read_input_tokens": c.Cached,
		"cache_creation_input_tokens": c.CacheWrite, "output_tokens": c.Output}
}

func (c codexTokens) minus(b codexTokens) codexTokens {
	if c.Input < b.Input || c.Output < b.Output {
		return c // the count started again
	}
	return codexTokens{c.Input - b.Input, max(0, c.Cached-b.Cached), max(0, c.CacheWrite-b.CacheWrite), c.Output - b.Output}
}

// codexSession: the counters at the end of a session's file.
type codexSession struct {
	Total  codexTokens `json:"total_token_usage"`
	Last   codexTokens `json:"last_token_usage"`
	Window int64       `json:"model_context_window"`
}

var codexThread = regexp.MustCompile(`^[0-9a-f-]{20,40}$`)

// readCodexSession reads the last counters of a session; zero when there are none.
func readCodexSession(home, thread string) (s codexSession) {
	if !codexThread.MatchString(thread) {
		return s
	}
	files, _ := filepath.Glob(filepath.Join(home, "sessions", "*", "*", "*", "rollout-*-"+thread+".jsonl"))
	if len(files) == 0 {
		return s
	}
	f, err := os.Open(files[len(files)-1])
	if err != nil {
		return s
	}
	defer f.Close()
	const tail = 4 << 20 // the counters come after every request; only a huge tool result can be between them and the end
	if info, err := f.Stat(); err == nil && info.Size() > tail {
		f.Seek(-tail, io.SeekEnd)
	}
	data, _ := io.ReadAll(f)
	for data = bytes.TrimSpace(data); len(data) > 0; {
		i := bytes.LastIndexByte(data, '\n')
		line := data[i+1:]
		data = data[:max(i, 0)]
		if !bytes.Contains(line, []byte(`"token_count"`)) {
			continue
		}
		var ev struct {
			Payload struct {
				Type string        `json:"type"`
				Info *codexSession `json:"info"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &ev) == nil && ev.Payload.Type == "token_count" && ev.Payload.Info != nil {
			return *ev.Payload.Info
		}
	}
	return s
}

var shellWrap = regexp.MustCompile(`(?s)^\S*/?(?:ba|z|da|k)?sh -l?c (.+)$`)

// unwrapShell: codex shows a command as `/bin/zsh -lc 'go test'`; the agent asked for `go test`.
func unwrapShell(cmd string) string {
	m := shellWrap.FindStringSubmatch(cmd)
	if m == nil {
		return cmd
	}
	var b strings.Builder
	quote := rune(0)
	esc := false
	for _, r := range m[1] {
		switch {
		case esc:
			if quote == '"' && !strings.ContainsRune("\"\\$`", r) {
				b.WriteRune('\\')
			}
			b.WriteRune(r)
			esc = false
		case r == '\\' && quote != '\'':
			esc = true
		case quote != 0 && r == quote:
			quote = 0
		case quote == 0 && (r == '\'' || r == '"'):
			quote = r
		case quote == 0 && r == ' ':
			return cmd // more than one word: not the form we know
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
