package runner

import (
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"strconv"
)

// ErrNoClaude: Claude Code is not installed (or HobStack did not find it).
var ErrNoClaude = errors.New("Claude Code (claude) is not installed; install it from HobStack's start page")

// claudeEngine runs `claude -p`. HobStack's own words for a run (Spec) and for its events are Claude Code's, so this
// engine only writes the command line; the output needs no translation.
type claudeEngine struct{}

func (claudeEngine) launch(m *Manager, spec Spec) (launch, error) {
	bin := m.Claude()
	if bin == "" {
		return launch{}, ErrNoClaude
	}
	return launch{name: "claude", bin: bin, args: spec.ClaudeArgs(), env: procEnv(engineEnv(spec.Env, EngineClaude), spec.HookEnv)}, nil
}

// ClaudeArgs is the command line for claude, without the binary.
func (s Spec) ClaudeArgs() []string {
	args := []string{
		"-p", // the turn goes on stdin (Spec.Prompt): Windows caps a command line at 32767 characters
		"--output-format", "stream-json", "--verbose",
		"--model", s.Model,
		"--append-system-prompt", s.System,
		// the user's global settings stay; the project repo's
		// .claude/settings.json is not loaded (permissions come only from us)
		"--setting-sources", "user",
		"--settings", ClaudeSettings(s.Allow, s.Deny, s.Hooks),
		// without it, a tool that is not allowed blocks the run waiting for an approval
		"--permission-mode", "dontAsk",
		"--mcp-config", s.mcpConfig(),
		"--strict-mcp-config",
	}
	// effort is optional: without it claude uses its default for the model
	if s.Effort != "" {
		args = append(args, "--effort", s.Effort)
	}
	// the budget is optional: with a Claude subscription you do not pay per run
	if s.BudgetUSD > 0 {
		args = append(args, "--max-budget-usd", strconv.FormatFloat(s.BudgetUSD, 'f', 2, 64))
	}
	if s.Resume != "" {
		args = append(args, "--resume", s.Resume)
		if s.Fork {
			args = append(args, "--fork-session") // new session started from the resumed one
		}
	}
	for _, dir := range s.AddDirs {
		args = append(args, "--add-dir", dir)
	}
	for _, dir := range s.PluginDirs {
		args = append(args, "--plugin-dir", dir)
	}
	return args
}

// mcpConfig: the value of --mcp-config, the file when there is one (its secrets stay out of the process list).
func (s Spec) mcpConfig() string {
	if s.MCPFile != "" {
		return s.MCPFile
	}
	return MCPConfigJSON(s.MCPServers)
}

// MCPConfigJSON is Claude Code's MCP configuration for the given servers.
func MCPConfigJSON(servers map[string]any) string {
	b, _ := json.Marshal(map[string]any{"mcpServers": servers})
	return string(b)
}

// ClaudeSettings returns the JSON for --settings. In -p mode, what is missing from
// allow or appears in deny is refused automatically, without asking anyone.
func ClaudeSettings(allow, deny []string, hooks []HookCmd) string {
	cfg := map[string]any{
		"permissions": map[string]any{"allow": allow, "deny": deny},
	}
	if len(hooks) > 0 {
		cfg["hooks"] = hooksJSON(hooks)
	}
	b, _ := json.Marshal(cfg)
	return string(b)
}

// hooksJSON builds the "hooks" key: {Event: [{"matcher": m, "hooks": [{"type": "command", "command": c}]}]},
// with "timeout" only on the hooks that set one (the git Before rules).
func hooksJSON(hooks []HookCmd) map[string][]map[string]any {
	out := map[string][]map[string]any{}
	for _, h := range hooks {
		cmd := map[string]any{"type": "command", "command": h.Command}
		if h.Timeout > 0 {
			cmd["timeout"] = h.Timeout
		}
		out[h.Event] = append(out[h.Event], map[string]any{
			"matcher": h.Matcher,
			"hooks":   []map[string]any{cmd},
		})
	}
	return out
}

// startError explains a process that could not start.
func (l launch) startError(err error) error {
	if n := cmdLineLen(l.bin, l.args); runtime.GOOS == "windows" && n > winCmdLineMax {
		return fmt.Errorf("cannot start %s: the command line has %d characters, over the %d Windows allows; shorten the project's brief or context or the agent's instructions: %w", l.name, n, winCmdLineMax, err)
	}
	return fmt.Errorf("cannot start %s: %w", l.name, err)
}
