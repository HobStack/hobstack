package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// EngineGrok runs an agent with Grok Build (the grok command), signed in with the user's own account.
const EngineGrok = "grok"

var (
	// ErrNoGrok: the grok command is not on this machine.
	ErrNoGrok = errors.New("Grok (the grok command) is not installed; install it from Settings → AI providers, or choose another model")
	// ErrGrokSignedOut: `grok models` says nobody is signed in.
	ErrGrokSignedOut = errors.New("Grok is not signed in; run `grok login` in a terminal")
)

// SetGrok makes the Grok engine available. exe is the hobstack binary: without it there is no guard, so no Grok runs.
func (m *Manager) SetGrok(home, dir, exe string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.grok = toolSetup{home: home, dir: dir, exe: exe}
}

// FindGrok looks for the grok command where its installer puts it, then in PATH. "" = not installed.
func FindGrok(home string) string {
	return findBinary("grok", filepath.Join(home, ".local", "bin"), filepath.Join(home, ".grok", "bin"), "/opt/homebrew/bin", "/usr/local/bin")
}

var grokModelLine = regexp.MustCompile(`(?m)^\s*[-*]\s+([a-z0-9][a-z0-9._-]*)`)

// GrokModels asks grok which models an account has (`grok models`), in its order. home = the GROK_HOME of an account
// added in HobStack; "" = the one signed in on the machine. The generic "default" and the
// Claude ones are left out: an agent on Claude runs on Claude Code.
func GrokModels(ctx context.Context, bin, home string) ([]ToolModel, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "models")
	if home != "" {
		cmd.Env = append(withoutVars(os.Environ(), append([]string{"GROK_HOME"}, grokVars...)), "GROK_HOME="+home)
	}
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	if strings.Contains(string(out), "not authenticated") { // it still exits with 0 and lists "default"
		return nil, ErrGrokSignedOut
	}
	var list []ToolModel
	for _, m := range grokModelLine.FindAllStringSubmatch(string(out), -1) {
		if m[1] != "default" && !strings.HasPrefix(m[1], "claude-") {
			list = append(list, ToolModel{Name: m[1], Label: m[1]})
		}
	}
	return list, nil
}

// GrokAuthFile: the user's own sign-in, shared by all the agents (grok renews it in place).
func GrokAuthFile(home string) string {
	if dir := os.Getenv("GROK_HOME"); dir != "" {
		return filepath.Join(dir, "auth.json")
	}
	return filepath.Join(home, ".grok", "auth.json")
}

// grokEngine runs `grok -p`. Verified with grok 2.0.31.
type grokEngine struct{}

// launch prepares the agent's own GROK_HOME and the command line. The home exists because grok has no flags for MCP
// servers and hooks, and because without it the user's Claude and Cursor settings would count too, their allow rules
// included. The sessions are in it, so it stays between runs; config.toml (it can hold secrets) is removed after each.
func (grokEngine) launch(m *Manager, spec Spec) (launch, error) {
	m.mu.Lock()
	g := m.grok
	m.mu.Unlock()
	if g.dir == "" || g.exe == "" {
		return launch{}, errors.New("Grok is not available in this HobStack")
	}
	bin := FindGrok(g.home)
	if bin == "" {
		return launch{}, ErrNoGrok
	}
	// spec.BudgetUSD does not apply: grok reports no cost, so a run counts as $0 and never reaches the budget
	home := filepath.Join(g.dir, spec.Key)
	if err := os.MkdirAll(filepath.Join(home, "hooks"), 0o700); err != nil {
		return launch{}, err
	}
	rulesFile := filepath.Join(home, "hobstack-rules.json")
	rules, err := json.Marshal(ToolRules{Allow: spec.Allow, Deny: spec.Deny})
	if err != nil {
		return launch{}, err
	}
	config, err := grokConfig(spec)
	if err != nil {
		return launch{}, err
	}
	hooks, err := json.Marshal(map[string]any{"hooks": grokHooks(g.exe, rulesFile, spec.Hooks)})
	if err != nil {
		return launch{}, err
	}
	configFile := filepath.Join(home, "config.toml")
	for path, data := range map[string][]byte{rulesFile: rules, configFile: []byte(config), filepath.Join(home, "hooks", "hobstack.json"): hooks} {
		if err := writePrivate(path, data); err != nil {
			return launch{}, err
		}
	}
	// Claude's account is not for grok, nor for the commands it runs
	env := cleanEnv(os.Environ())
	if own := engineEnv(spec.Env, EngineGrok); len(own) > 0 {
		env = append(withoutVars(env, grokVars), own...)
	} else {
		env = append(env, "GROK_AUTH_PATH="+GrokAuthFile(g.home))
	}
	env = append(env, "GROK_HOME="+home, "GROK_MEMORY=0", "GROK_DISABLE_AUTOUPDATER=1")
	t := grokTranslator{calls: map[string]grokCall{}}
	return launch{name: "grok", bin: bin, args: grokArgs(spec), env: append(env, spec.HookEnv...), translate: t.line,
		cleanup: func() {
			if spec.OneShot {
				os.RemoveAll(home) // what grok still holds goes at the next start (RemoveToolHomes)
				return
			}
			os.Remove(configFile)
		}}, nil
}

// grokHow explains to the model what differs from the words of HobStack's instructions, which name the tools as Claude Code does.
const grokHow = "Tools named mcp__<server>__<tool> in these instructions are MCP tools: here you find them with search_tool " +
	"and call them with use_tool, under the name <server>__<tool> (mcp__team__report_done is team__report_done). " +
	"A tool call that is refused stays refused: do not retry it, go on or say what you need."

func grokArgs(spec Spec) []string {
	args := []string{
		"-p", // the turn comes on stdin
		"--output-format", "streaming-messages-json",
		"--permission-mode", "dontAsk",
		"--no-subagents", "--no-plan", "--no-auto-update",
		"--rules", spec.System + "\n\n" + grokHow, // added to grok's own system prompt
	}
	if spec.Model != "default" { // models.GrokDefault: grok picks
		args = append(args, "--model", spec.Model)
	}
	if spec.Effort != "" {
		effort := spec.Effort
		if effort == "max" {
			effort = "xhigh" // grok's highest
		}
		args = append(args, "--effort", effort)
	}
	if spec.Resume != "" {
		args = append(args, "--resume", spec.Resume)
		if spec.Fork {
			args = append(args, "--fork-session")
		}
	}
	// web search runs on the provider's side, where no hook sees it: without the web tool it is off
	if !slices.Contains(spec.Allow, "WebSearch") {
		args = append(args, "--disable-web-search")
	}
	// Spec.AddDirs has no equivalent flag to use (--add-dir is refused in a resumed session and in a folder that is not
	// trusted) and needs none: reading is allowed everywhere, writing by the Edit rules
	for _, r := range grokRuleList(spec.Allow) {
		args = append(args, "--allow", r)
	}
	for _, r := range grokRuleList(spec.Deny) {
		args = append(args, "--deny", r)
	}
	return args
}

// grokRuleList translates the rules grok has a word for. The rest (TaskCreate, NotebookEdit...) are applied by the guard,
// which refuses whatever no rule allows.
func grokRuleList(rules []string) []string {
	var out []string
	add := func(r string) {
		if !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	for _, r := range rules {
		name, arg, scoped := strings.Cut(r, "(")
		switch {
		case strings.HasPrefix(r, "mcp__"):
			add(r)
		case name == "Edit" || name == "Write": // one rule in grok; Edit covers both
			if !scoped {
				add("Edit")
				continue
			}
			dir := RuleDir(arg)
			add("Edit(" + filepath.ToSlash(dir) + "/**)")
			// macOS: /tmp and /var are links, and grok compares the resolved path
			if real, err := filepath.EvalSymlinks(dir); err == nil && real != dir {
				add("Edit(" + filepath.ToSlash(real) + "/**)")
			}
		case name == "Bash", !scoped && slices.Contains([]string{"Read", "Grep", "Glob", "WebSearch", "WebFetch"}, name):
			add(r)
		}
	}
	return out
}

var driveRule = regexp.MustCompile(`^/([a-z])(/|$)`)

// RuleDir is the folder of a path rule's argument: "//Users/ana/shop/**)" is /Users/ana/shop; on Windows "//c/x/**" is c:\x.
func RuleDir(arg string) string {
	dir := strings.TrimPrefix(strings.TrimSuffix(strings.TrimSuffix(arg, ")"), "/**"), "/")
	if os.PathSeparator == '\\' {
		dir = driveRule.ReplaceAllString(dir, "$1:/")
	}
	return filepath.FromSlash(dir)
}

// grokHooks: the guard before every tool call, then the project's own hooks. Grok reads Claude Code's hook format and
// understands its tool names in matchers. The guard's failClosed refuses the call when the guard itself fails.
func grokHooks(exe, rulesFile string, hooks []HookCmd) map[string][]map[string]any {
	out := map[string][]map[string]any{"PreToolUse": {{
		"hooks": []map[string]any{{"type": "command", "command": exe, "args": []string{"grok-guard", rulesFile}, "timeout": 20, "failClosed": true}},
	}}}
	for event, groups := range hooksJSON(hooks) {
		out[event] = append(out[event], groups...)
	}
	return out
}

// grokConfig is the agent's config.toml: nothing from the user's Claude Code and Cursor, the run's MCP servers and skills.
func grokConfig(spec Spec) (string, error) {
	var b strings.Builder
	b.WriteString("# Written by HobStack before each run; changes are lost.\n[cli]\nauto_update = false\n")
	// "imported" is what makes grok leave out the allow rules of ~/.claude/settings*.json
	b.WriteString("\n[claude_compat]\nimported = true\n")
	for _, vendor := range []string{"claude", "cursor"} {
		fmt.Fprintf(&b, "\n[compat.%s]\nskills = false\nrules = false\nagents = false\nmcps = false\nhooks = false\n", vendor)
	}
	b.WriteString("\n[compat.codex]\nskills = false\nhooks = false\n")
	if len(spec.PluginDirs) > 0 {
		var paths []string
		for _, d := range spec.PluginDirs {
			paths = append(paths, tomlString(filepath.Join(d, "skills")))
		}
		b.WriteString("\n[skills]\npaths = [" + strings.Join(paths, ", ") + "]\n")
	}
	servers, err := mcpServers(spec.MCPServers)
	if err != nil {
		return "", fmt.Errorf("%w with Grok", err)
	}
	for _, m := range servers {
		b.WriteString("\n[mcp_servers." + tomlString(m.name) + "]\n")
		if m.URL != "" {
			b.WriteString("url = " + tomlString(m.URL) + "\n")
			writeTable(&b, "headers", m.Headers)
			continue
		}
		b.WriteString("command = " + tomlString(m.Command) + "\nargs = " + tomlList(m.Args) + "\n")
		writeTable(&b, "env", m.Env)
	}
	return b.String(), nil
}
