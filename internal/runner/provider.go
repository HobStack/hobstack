package runner

// Kind is how a runner talks to its model: a local CLI process, or an HTTP API.
type Kind string

const (
	KindCLI Kind = "cli"
	KindAPI Kind = "api"
)

// Caps is what a runner can do. Callers and the UI use it to hide actions a
// provider cannot perform (for example a runner without Shell never gets Bash).
type Caps struct {
	WriteFiles    bool // Edit / Write / NotebookEdit (or the provider's equivalent)
	Shell         bool // run commands
	MCP           bool // HobStack's MCP server and Library servers
	Resume        bool // continue a previous session
	NativeBudget  bool // the provider enforces a USD cap
	NativeCost    bool // the provider reports cost
	Hooks         bool // Claude Code-style hooks
	PermissionAsk bool // the provider can ask the user to allow a tool
	StreamTools   bool // tool uses appear in the live stream
}

// Hook is one provider hook: the event, an optional tool matcher, and the command to run.
type Hook struct {
	Event, Matcher, Command string
}

// Request is a provider-neutral run. Callers fill this; the registered Runner
// turns it into a process (or, later, an API call). The Manager never sees
// Claude CLI flags.
type Request struct {
	ID  string // the run's id (NewID()); generated if empty
	Key string // one active run per key (e.g. "agent-12")

	Dir       string   // working directory
	ExtraDirs []string // other folders the run may read

	Prompt       string // the turn message: sent on stdin for CLI runners (Windows caps a command line at 32767 characters)
	SystemPrompt string

	Model  string
	Effort string // "" = the provider's default

	Resume string // session id to continue; "" = a new session
	Fork   bool   // with Resume: start a new session from the resumed one

	MCPURL         string         // HobStack MCP endpoint, e.g. http://127.0.0.1:7777/mcp/<token>
	MCPConfig      string         // optional prebuilt JSON or a 0600 file path (Library secrets); empty = compile from MCPURL + LibraryServers
	LibraryServers map[string]any // Library MCP servers, merged next to "team"

	// Agent tool policy (HobStack names: write, shell, packages, git, web, git-read).
	// Ignored when AllowTools is set: helper runs (wizard, draft, map, ...) pass
	// an explicit allow / deny list instead.
	Tools     []string
	WriteDirs []string
	MCPAllow  []string // "mcp__<server>" for Library servers
	CmdDeny   []string // denied command prefixes
	CmdAllow  []string // prefixes granted from Needs you
	Hooks     []Hook
	PluginDir string // Library plugin folder; "" = none

	// Helper-run permissions: exact tool names. When AllowTools is non-nil the
	// agent Tools / WriteDirs / command lists are not used.
	AllowTools []string
	DenyTools  []string

	BudgetUSD float64 // 0 = no cap

	Env     []string // K=V added to the environment; non-empty = the inherited account variables are removed
	HookEnv []string // K=V appended without removing anything (the HOBSTACK_* variables of project hooks)

	RunnerID string // "claude" or "opencode"; "" = the Manager's default runner
	// NeedCoding: a coding task; Start refuses a runner without KindCLI + WriteFiles + MCP.
	NeedCoding bool
}

// Spec is the compiled CLI launch: binary arguments ready for the process host.
// Callers no longer build it; Runner.Compile does.
type Spec struct {
	ID      string
	Key     string
	Dir     string
	Args    []string
	Prompt  string
	Env     []string
	HookEnv []string
	// PromptArg: put Prompt on the command line (OpenCode `run <message>`) instead of stdin.
	PromptArg bool
	// Cleanup runs after the process ends (and if Start fails after Compile), e.g. delete a 0600 config.
	Cleanup func()
}

// Tracker reads one run's live output and builds the Outcome at the end.
type Tracker interface {
	Observe(line []byte)
	EventKind(line []byte) string // "result", "turn", or ""
	Activity() (changes, commands int)
	ChangedPaths() []string
	Outcome(runID string, waitErr error, stopped bool) Outcome
}

// Runner is one model provider (Claude Code today; OpenCode and others next).
type Runner interface {
	ID() string
	Kind() Kind
	Caps() Caps
	// Binary is the executable for a KindCLI runner ("" = not installed).
	Binary() string
	// Compile turns a Request into CLI arguments. KindAPI runners return an error.
	Compile(req Request) (Spec, error)
	NewTracker() Tracker
	// Env is the process environment. extra/hook come from the Request.
	Env(extra, hook []string) []string
}

// CodingCaps: a coding task needs a CLI runner that can write files and call HobStack MCP.
func CodingCaps(r Runner) bool {
	if r == nil || r.Kind() != KindCLI {
		return false
	}
	c := r.Caps()
	return c.WriteFiles && c.MCP
}
