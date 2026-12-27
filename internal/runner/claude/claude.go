// Package claude is the Claude Code runner: it compiles a provider-neutral
// runner.Request into `claude -p` flags and reads stream-json.
package claude

import (
	"encoding/json"
	"strconv"
	"time"

	"hobstack/internal/prompt"
	"hobstack/internal/runner"
)

// ID is the registry name of this runner.
const ID = "claude"

// Runner implements runner.Runner for the Claude Code CLI.
type Runner struct {
	bin func() string
}

// New returns a Claude Code runner. bin is read at each Start so an in-app
// install (Manager.SetClaude) is picked up without re-registering.
func New(bin func() string) *Runner {
	if bin == nil {
		bin = func() string { return "" }
	}
	return &Runner{bin: bin}
}

// Attach registers the Claude Code runner as the Manager's default.
func Attach(m *runner.Manager) {
	m.Use(New(m.Claude))
}

func (r *Runner) ID() string { return ID }

func (r *Runner) Kind() runner.Kind { return runner.KindCLI }

func (r *Runner) Caps() runner.Caps {
	return runner.Caps{
		WriteFiles:    true,
		Shell:         true,
		MCP:           true,
		Resume:        true,
		NativeBudget:  true,
		NativeCost:    true,
		Hooks:         true,
		PermissionAsk: true,
		StreamTools:   true,
	}
}

func (r *Runner) Binary() string { return r.bin() }

func (r *Runner) NewTracker() runner.Tracker { return &tracker{} }

// Env is the Claude process environment (account token, hook variables).
func (r *Runner) Env(extra, hook []string) []string {
	return runner.ProcEnv(extra, hook)
}

// Compile turns req into the `claude -p` arguments HobStack has always used.
// The turn itself is not an argument: it goes on stdin (runner.Request.Prompt).
func (r *Runner) Compile(req runner.Request) (runner.Spec, error) {
	args := []string{
		"-p",
		"--output-format", "stream-json", "--verbose",
	}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	if req.SystemPrompt != "" {
		args = append(args, "--append-system-prompt", req.SystemPrompt)
	}
	args = append(args,
		"--setting-sources", "user",
		"--settings", settingsOf(req),
		// without it, a tool that is not allowed blocks the run waiting for an approval
		"--permission-mode", "dontAsk",
		"--mcp-config", mcpConfigOf(req),
		"--strict-mcp-config",
	)
	if req.Effort != "" {
		args = append(args, "--effort", req.Effort)
	}
	if req.BudgetUSD > 0 {
		args = append(args, "--max-budget-usd", strconv.FormatFloat(req.BudgetUSD, 'f', 2, 64))
	}
	if req.Resume != "" {
		args = append(args, "--resume", req.Resume)
		if req.Fork {
			args = append(args, "--fork-session")
		}
	}
	for _, dir := range req.ExtraDirs {
		args = append(args, "--add-dir", dir)
	}
	if req.PluginDir != "" {
		args = append(args, "--plugin-dir", req.PluginDir)
	}
	return runner.Spec{
		ID:      req.ID,
		Key:     req.Key,
		Dir:     req.Dir,
		Args:    args,
		Prompt:  req.Prompt,
		Env:     req.Env,
		HookEnv: req.HookEnv,
	}, nil
}

// MustSpec compiles req or panics: for tests that still inspect CLI flags.
func MustSpec(req runner.Request) runner.Spec {
	spec, err := New(func() string { return "claude" }).Compile(req)
	if err != nil {
		panic(err)
	}
	return spec
}

func settingsOf(req runner.Request) string {
	if req.AllowTools != nil {
		deny := req.DenyTools
		if deny == nil {
			deny = []string{}
		}
		cfg := map[string]any{"permissions": map[string]any{
			"allow": req.AllowTools,
			"deny":  deny,
		}}
		b, _ := json.Marshal(cfg)
		return string(b)
	}
	hooks := make([]prompt.HookCmd, len(req.Hooks))
	for i, h := range req.Hooks {
		hooks[i] = prompt.HookCmd{Event: h.Event, Matcher: h.Matcher, Command: h.Command}
	}
	return prompt.Settings(req.Tools, req.WriteDirs, req.MCPAllow, req.CmdDeny, req.CmdAllow, hooks)
}

func mcpConfigOf(req runner.Request) string {
	if req.MCPConfig != "" {
		return req.MCPConfig
	}
	return prompt.MCPConfig(req.MCPURL, req.LibraryServers)
}

// IsLimitError says whether a run failed because the Claude account hit a usage limit.
func IsLimitError(msg string) bool { return runner.IsLimitError(msg) }

// LimitReset reads when the Claude usage limit resets from the error message.
func LimitReset(msg string, now time.Time) (time.Time, bool) {
	return runner.LimitReset(msg, now)
}
