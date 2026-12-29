package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// EngineCodex runs an agent with OpenAI's Codex (the codex command), signed in with the user's own account.
const EngineCodex = "codex"

var (
	// ErrNoCodex: the codex command is not on this machine.
	ErrNoCodex = errors.New("Codex (the codex command) is not installed; install it from Settings → AI providers, or choose another model")
	// ErrCodexSignedOut: there is no sign-in HobStack can pass on. Codex can also keep it in the system's keychain, tied
	// to its own folder, where the agents' folders cannot use it.
	ErrCodexSignedOut = errors.New("Codex is not signed in; log in from Settings → AI providers (a sign-in kept in the system keychain cannot be used: set cli_auth_credentials_store = \"file\" in ~/.codex/config.toml and log in again)")
	// ErrCodexWindows: the guard's command line was not checked there, and Codex runs a call whose guard fails.
	ErrCodexWindows = errors.New("agents on Codex are not available on Windows yet; choose another model")
)

// CodexAvailable: whether agents can run on Codex on this system.
func CodexAvailable() bool { return runtime.GOOS != "windows" }

// SetCodex makes the Codex engine available: each agent's own CODEX_HOME is under dir. exe is the hobstack binary,
// called back as the guard.
func (m *Manager) SetCodex(home, dir, exe string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.codex = toolSetup{home: home, dir: dir, exe: exe}
}

// FindCodex looks for the codex command where its installer puts it, then in PATH. "" = not installed.
func FindCodex(home string) string {
	return findBinary("codex", filepath.Join(home, ".local", "bin"), "/opt/homebrew/bin", "/usr/local/bin")
}

// codexUserHome: where the user's own codex keeps its sign-in.
func codexUserHome(home string) string {
	if dir := os.Getenv("CODEX_HOME"); dir != "" {
		return dir
	}
	return filepath.Join(home, ".codex")
}

// CodexModels returns the models an account can use, in Codex's order (`codex debug models`). dir = the CODEX_HOME of an
// account added in HobStack; "" = the one signed in on the machine.
func CodexModels(ctx context.Context, bin, home, dir string) ([]ToolModel, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	env := os.Environ()
	signIn := codexUserHome(home)
	if dir != "" {
		env, signIn = append(withoutVars(env, codexVars), "CODEX_HOME="+dir), dir
	}
	status := exec.CommandContext(ctx, bin, "login", "status") // exits with 1 when nobody is signed in
	status.Env = env
	if err := status.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrCodexSignedOut
	}
	if !codexSignIn(signIn) && (dir != "" || os.Getenv("CODEX_API_KEY") == "") {
		return nil, ErrCodexSignedOut
	}
	cmd := exec.CommandContext(ctx, bin, "debug", "models")
	cmd.Env = env
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("codex debug models: %w", err)
	}
	return parseCodexModels(out)
}

func parseCodexModels(out []byte) ([]ToolModel, error) {
	var res struct {
		Models []struct {
			Slug       string `json:"slug"`
			Name       string `json:"display_name"`
			Visibility string `json:"visibility"`
		} `json:"models"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, fmt.Errorf("codex debug models: %w", err)
	}
	var list []ToolModel
	for _, m := range res.Models {
		if m.Visibility == "list" { // the others are internal
			if m.Name == "" {
				m.Name = m.Slug
			}
			list = append(list, ToolModel{Name: m.Slug, Label: m.Name})
		}
	}
	return list, nil
}

func codexSignIn(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "auth.json"))
	return err == nil && info.Size() > 0
}

// codexEngine runs `codex exec`. Verified with codex 0.180.0.
type codexEngine struct{}

// launch prepares the agent's own CODEX_HOME and the command line. The home keeps out the user's own Codex settings
// (plugins, MCP servers, approvals) and holds the agent's sessions, so it stays between runs; config.toml (it can hold
// secrets) is removed after each.
func (codexEngine) launch(m *Manager, spec Spec) (launch, error) {
	m.mu.Lock()
	c := m.codex
	m.mu.Unlock()
	if !CodexAvailable() {
		return launch{}, ErrCodexWindows
	}
	if c.dir == "" || c.exe == "" {
		return launch{}, errors.New("Codex is not available in this HobStack")
	}
	bin := FindCodex(c.home)
	if bin == "" {
		return launch{}, ErrNoCodex
	}
	env, signIn, byKey := cleanEnv(os.Environ()), codexUserHome(c.home), os.Getenv("CODEX_API_KEY") != ""
	for _, kv := range engineEnv(spec.Env, EngineCodex) { // the project's account: the folder of its login
		if dir, ok := strings.CutPrefix(kv, "CODEX_HOME="); ok {
			env, signIn, byKey = withoutVars(env, codexVars), dir, false
		}
	}
	if !byKey && !codexSignIn(signIn) {
		return launch{}, ErrCodexSignedOut
	}
	home := filepath.Join(c.dir, spec.Key)
	if err := os.MkdirAll(filepath.Join(home, "skills"), 0o700); err != nil {
		return launch{}, err
	}
	if err := linkCodexSignIn(signIn, home); err != nil {
		return launch{}, err
	}
	if err := linkSkills(spec.PluginDirs, filepath.Join(home, "skills")); err != nil {
		return launch{}, err
	}
	calls := filepath.Join(home, "hobstack-calls.jsonl")
	rulesFile := filepath.Join(home, "hobstack-rules.json")
	rules, err := json.Marshal(ToolRules{Allow: spec.Allow, Deny: spec.Deny, Calls: calls})
	if err != nil {
		return launch{}, err
	}
	config, err := codexConfig(spec)
	if err != nil {
		return launch{}, err
	}
	hooks, err := json.Marshal(map[string]any{"hooks": codexHooks(c.exe, rulesFile, spec.Hooks)})
	if err != nil {
		return launch{}, err
	}
	configFile := filepath.Join(home, "config.toml")
	for path, data := range map[string][]byte{rulesFile: rules, configFile: []byte(config), filepath.Join(home, "hooks.json"): hooks, calls: nil} {
		if err := writePrivate(path, data); err != nil {
			return launch{}, err
		}
	}
	t := newCodexTranslator(spec, home, calls)
	return launch{name: "codex", bin: bin, args: codexArgs(spec), env: append(append(env, "CODEX_HOME="+home), spec.HookEnv...), translate: t.line,
		cleanup: func() {
			if spec.OneShot {
				os.RemoveAll(home) // the links in it go, not what they point at
				return
			}
			os.Remove(configFile)
		}}, nil
}

// linkCodexSignIn makes the agent use the sign-in in dir: codex renews its tokens in place, so there must be one copy, and
// its lock files are shared too, so two agents do not renew it at once.
func linkCodexSignIn(dir, home string) error {
	for _, name := range []string{"auth.json", "auth.json.lock", "auth.lock"} {
		link := filepath.Join(home, name)
		if err := os.Remove(link); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := os.Symlink(filepath.Join(dir, name), link); err != nil {
			return err
		}
	}
	return nil
}

// linkSkills puts the run's skills in the agent's skills folder, and takes out the ones it no longer has.
func linkSkills(pluginDirs []string, dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Type()&os.ModeSymlink != 0 {
			if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
	}
	for _, p := range pluginDirs {
		skills, _ := os.ReadDir(filepath.Join(p, "skills")) // a plugin may have none
		for _, s := range skills {
			link := filepath.Join(dir, s.Name())
			if _, err := os.Lstat(link); err == nil {
				continue // the same name twice: the first one wins
			}
			if err := os.Symlink(filepath.Join(p, "skills", s.Name()), link); err != nil {
				return err
			}
		}
	}
	return nil
}

// codexHow explains to the model what differs from the words of HobStack's instructions, which name the tools as Claude Code does.
const codexHow = "Bash in these instructions is your shell command tool; Edit and Write are apply_patch (always use the tool, not the shell). " +
	"A tool call that is refused stays refused: do not retry it or work around it, go on or say what you need."

func codexArgs(spec Spec) []string {
	args := []string{"exec",
		"--json",
		"--skip-git-repo-check",
		"--ignore-rules",                  // the user's own allow rules are not HobStack's
		"--dangerously-bypass-hook-trust", // the only hooks in the agent's home are the ones HobStack wrote
	}
	if spec.Model != "default" { // codex picks
		args = append(args, "--model", spec.Model)
	}
	if spec.Effort != "" {
		args = append(args, "--effort", spec.Effort)
	}
	if spec.Resume != "" {
		verb := "resume"
		if spec.Fork {
			verb = "fork"
		}
		args = append(args, verb, spec.Resume)
	}
	return append(args, "-") // the turn comes on stdin
}

// codexHooks: the guard before every tool call, then the project's own hooks (the format is Claude Code's). Codex lets a
// call run when its hook fails; only exit code 2 stops it, so any failure of the guard, a missing binary included,
// becomes 2.
func codexHooks(exe, rulesFile string, hooks []HookCmd) map[string][]map[string]any {
	guard := shellWord(exe) + " codex-guard " + shellWord(rulesFile) + " || exit 2"
	out := map[string][]map[string]any{"PreToolUse": {{
		"hooks": []map[string]any{{"type": "command", "command": guard, "timeout": 600}},
	}}}
	for event, groups := range hooksJSON(hooks) {
		if slices.Contains(codexEvents, event) {
			out[event] = append(out[event], groups...)
		}
	}
	return out
}

// codexEvents: the events of Claude Code's hooks that Codex has too.
var codexEvents = []string{"PreToolUse", "PostToolUse", "PermissionRequest", "UserPromptSubmit", "Stop", "SubagentStart",
	"SubagentStop", "PreCompact", "PostCompact", "SessionStart", "SessionEnd"}

func shellWord(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// codexConfig is the agent's config.toml.
func codexConfig(spec Spec) (string, error) {
	// No approvals: nobody answers them, the guard decides. Codex's sandbox would keep commands from the caches of go, npm or
	// composer, so agents that work do not have it (as on Claude Code); a run that may neither write nor run commands does.
	sandbox := "read-only"
	if slices.ContainsFunc(spec.Allow, func(r string) bool {
		name, _, _ := strings.Cut(r, "(")
		return name == "Bash" || name == "Edit" || name == "Write"
	}) {
		sandbox = "danger-full-access"
	}
	search := "disabled" // it runs on OpenAI's side, where no hook sees it
	if slices.Contains(spec.Allow, "WebSearch") {
		search = "live"
	}
	var b strings.Builder
	b.WriteString("# Written by HobStack before each run; changes are lost.\n")
	b.WriteString("developer_instructions = " + tomlString(spec.System+"\n\n"+codexHow) + "\n")
	b.WriteString("approval_policy = \"never\"\nsandbox_mode = " + tomlString(sandbox) + "\nweb_search = " + tomlString(search) + "\n")
	b.WriteString("cli_auth_credentials_store = \"file\"\n")
	b.WriteString("project_doc_fallback_filenames = [\"CLAUDE.md\"]\n") // where there is no AGENTS.md
	b.WriteString("\n[agents]\nenabled = false\n\n[skills.bundled]\nenabled = false\n")
	// unified_exec_tty: without a terminal no shell stays open, so no command can be typed into one past the guard
	b.WriteString("\n[features]\n")
	for _, f := range []string{"unified_exec_tty", "apps", "plugins", "goals", "memories", "image_generation", "browser_use", "computer_use"} {
		b.WriteString(f + " = false\n")
	}
	servers, err := mcpServers(spec.MCPServers)
	if err != nil {
		return "", fmt.Errorf("%w with Codex", err)
	}
	for _, s := range servers {
		b.WriteString("\n[mcp_servers." + tomlString(s.name) + "]\n")
		if s.URL != "" {
			b.WriteString("url = " + tomlString(s.URL) + "\n")
			writeTable(&b, "http_headers", s.Headers)
		} else {
			b.WriteString("command = " + tomlString(s.Command) + "\nargs = " + tomlList(s.Args) + "\n")
			writeTable(&b, "env", s.Env)
		}
		b.WriteString("default_tools_approval_mode = \"approve\"\nstartup_timeout_sec = 30\ntool_timeout_sec = 600\n")
		if s.name == "team" {
			b.WriteString("required = true\n") // without HobStack's own tools the run is useless
		}
	}
	return b.String(), nil
}
