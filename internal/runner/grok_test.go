//go:build !windows

package runner

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// grokManager: a manager whose grok is the fake one.
func grokManager(t *testing.T) (m *Manager, dir string) {
	t.Helper()
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	fake, err := filepath.Abs("testdata/fakegrok.sh")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(fake, filepath.Join(bin, "grok")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GROK_HOME", "")
	dir = filepath.Join(home, "homes")
	m = NewManager("", t.TempDir()) // no claude: a Grok agent does not need it
	m.SetGrok(home, dir, "/opt/hobstack")
	return m, dir
}

func recorded(t *testing.T, name string) string {
	t.Helper()
	p, err := filepath.Abs("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A recorded run comes out in HobStack's words: changes, commands, tools, refusals.
func TestGrokRun(t *testing.T) {
	t.Setenv("FAKE_GROK", recorded(t, "grok_run.jsonl"))
	m, _ := grokManager(t)
	var bash []string
	run, done := start(t, m, Spec{Key: "agent-1", Dir: t.TempDir(), Engine: EngineGrok, Prompt: "go", BudgetUSD: 0.05, // the budget does not stop grok
		OnBash: func(c string) { bash = append(bash, c) }})
	o := wait(t, done)
	if o.Status != "done" || o.Engine != EngineGrok || o.SessionID == "" || !strings.HasPrefix(o.Result, "Zed") || o.Tokens == 0 || o.ContextWindow != 256000 {
		t.Fatalf("outcome = %+v", o)
	}
	if len(o.Changes) != 2 {
		t.Fatalf("changes = %+v", o.Changes)
	}
	edit, create := o.Changes[0], o.Changes[1]
	if edit.Tool != "Edit" || edit.Kind != "edit" || edit.Path != "/work/repo/a.txt" || !slices.Equal(edit.Patch[0].Lines, []string{"-hello", "+world"}) || edit.Patch[0].OldStart != 1 {
		t.Errorf("edit = %+v", edit)
	}
	if create.Tool != "Write" || create.Kind != "create" || !slices.Equal(create.Patch[0].Lines, []string{"+one"}) {
		t.Errorf("create = %+v", create)
	}
	if want := []Command{{"git push origin main", false}, {"ls -la && git status --short", true}}; !slices.Equal(o.Commands, want) {
		t.Errorf("commands = %+v", o.Commands)
	}
	if len(bash) != 2 {
		t.Errorf("OnBash = %v", bash)
	}
	if !slices.Contains(o.ToolUses, "mcp__team__report_done") || slices.Contains(o.ToolUses, "use_tool") {
		t.Errorf("tools = %v", o.ToolUses)
	}
	if len(o.Denials) != 2 || o.Denials[0].Tool != "Bash" || o.Denials[0].Command != "git push origin main" || o.Denials[1].Tool != "Write" || o.Denials[1].Detail != "/work/outside/x.txt" {
		t.Errorf("denials = %+v", o.Denials)
	}
	// what the UI reads: plain text results, not grok's JSON
	history, _, _ := run.Subscribe()
	all := string(joinLines(history))
	if strings.Contains(all, "EditsApplied") || strings.Contains(all, "output_for_prompt") || !strings.Contains(all, `"content":"Reported."`) {
		t.Errorf("grok's own results reach the UI: %s", all)
	}
}

// A write that needed an approval ends grok's turn: a finished run with a refused call, not a failed one.
func TestGrokTurnEndedByARefusal(t *testing.T) {
	t.Setenv("FAKE_GROK", recorded(t, "grok_ended.jsonl"))
	m, _ := grokManager(t)
	o := wait(t, second(start(t, m, Spec{Key: "agent-1", Dir: t.TempDir(), Engine: EngineGrok})))
	if o.Status != "done" || o.Error != "" || len(o.Denials) != 2 {
		t.Fatalf("outcome = %+v", o)
	}
}

func TestGrokSignedOut(t *testing.T) {
	t.Setenv("FAKE_GROK", "signedout")
	m, _ := grokManager(t)
	o := wait(t, second(start(t, m, Spec{Key: "agent-1", Dir: t.TempDir(), Engine: EngineGrok})))
	if o.Status != "failed" || !strings.Contains(o.Error, "Not signed in") {
		t.Fatalf("outcome = %+v", o)
	}
	// words of a Claude account error must not blame the project's account
	o.Error = "Not logged in; you hit your weekly limit"
	if o.AuthFailed() || o.LimitHit() {
		t.Error("a Grok failure counts as the Claude account's")
	}
	o.Engine = ""
	if !o.AuthFailed() || !o.LimitHit() {
		t.Error("the same failure of claude must count")
	}
}

func TestGrokPreparesTheRun(t *testing.T) {
	show := t.TempDir()
	t.Setenv("FAKE_GROK", "show")
	t.Setenv("SHOW_DIR", show)
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "inherited")
	m, dir := grokManager(t)
	o := wait(t, second(start(t, m, Spec{Key: "agent-7", Dir: t.TempDir(), Engine: EngineGrok, Prompt: "the turn",
		Env: []string{"CLAUDE_CODE_OAUTH_TOKEN=secret"}, HookEnv: []string{"HOBSTACK_AGENT=Rook"},
		Allow: []string{"Read", "Edit(//w/**)"}, Deny: []string{"Bash(git push:*)"},
		Hooks: []HookCmd{{Event: "PreToolUse", Matcher: "Bash", Command: "x hook-run y"}},
		MCPServers: map[string]any{"team": map[string]any{"type": "http", "url": "http://127.0.0.1/mcp/tok"},
			"db": map[string]any{"command": "npx", "args": []string{"-y", `a"b`}, "env": map[string]string{"KEY": "s3cret"}}}})))
	if o.Status != "done" {
		t.Fatalf("outcome = %+v", o)
	}
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if read(filepath.Join(show, "turn")) != "the turn" {
		t.Error("the turn does not arrive on stdin")
	}
	auth, rest, _ := strings.Cut(strings.TrimSpace(read(filepath.Join(show, "env"))), "|")
	if !strings.HasSuffix(auth, "/.grok/auth.json") || rest != "|Rook" {
		t.Errorf("env = %s | %s (the Claude account must not reach grok)", auth, rest)
	}
	cfg := read(filepath.Join(show, "config.toml"))
	for _, want := range []string{"[claude_compat]\nimported = true", "[compat.claude]\nskills = false", `[mcp_servers."team"]` + "\n" + `url = "http://127.0.0.1/mcp/tok"`,
		`args = ["-y", "a\"b"]`, `env = { "KEY" = "s3cret" }`} {
		if !strings.Contains(cfg, want) {
			t.Errorf("config.toml without %s:\n%s", want, cfg)
		}
	}
	home := filepath.Join(dir, "agent-7")
	if _, err := os.Stat(filepath.Join(home, "config.toml")); !errors.Is(err, os.ErrNotExist) {
		t.Error("config.toml (the secrets) stays after the run")
	}
	var rules ToolRules
	json.Unmarshal([]byte(read(filepath.Join(home, "hobstack-rules.json"))), &rules)
	if !slices.Equal(rules.Deny, []string{"Bash(git push:*)"}) || len(rules.Allow) != 2 {
		t.Errorf("rules = %+v", rules)
	}
	hooks := read(filepath.Join(home, "hooks", "hobstack.json"))
	guard, own := strings.Index(hooks, "grok-guard"), strings.Index(hooks, "hook-run")
	if guard < 0 || own < guard || !strings.Contains(hooks, `"failClosed":true`) {
		t.Errorf("hooks = %s", hooks)
	}
}

func TestGrokRefusesToStart(t *testing.T) {
	m, _ := grokManager(t)
	m.SetGrok(t.TempDir(), t.TempDir(), "") // no guard
	if _, err := m.Start(Spec{Key: "a", Engine: EngineGrok}, nil); err == nil {
		t.Error("a run without the guard started")
	}
	if m.ActiveCount() != 0 {
		t.Error("the slot stays taken")
	}
}

func TestGrokArgs(t *testing.T) {
	args := grokArgs(Spec{Model: "grok-4.7", Effort: "max", Resume: "s1", Fork: true, AddDirs: []string{"/other"},
		Allow: []string{"Read", "mcp__team__*", "Bash", "Edit(//w/x/**)", "Write(//w/x/**)", "NotebookEdit(//w/x/**)"},
		Deny:  []string{"TaskCreate", "Agent", "Bash(git push:*)"}})
	all := strings.Join(args, " ")
	for _, want := range []string{"--model grok-4.7", "--effort xhigh", "--resume s1 --fork-session", "--disable-web-search",
		"--allow Read --allow mcp__team__* --allow Bash --allow Edit(/w/x/**) --deny Bash(git push:*)", "--permission-mode dontAsk"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in %s", want, all)
		}
	}
	for _, not := range []string{"TaskCreate", "NotebookEdit", "/other"} {
		if strings.Contains(all, not) {
			t.Errorf("%q in %s", not, all)
		}
	}
	if strings.Contains(strings.Join(grokArgs(Spec{Allow: []string{"WebSearch", "WebFetch"}}), " "), "--disable-web-search") {
		t.Error("web off for an agent with web")
	}
}

func TestGrokModelLines(t *testing.T) {
	var got []string
	for _, m := range grokModelLine.FindAllStringSubmatch("You are logged in with cursor.com.\n\nDefault model: grok-4.7\n\nAvailable models:\n  - default\n  * grok-4.7 (default)\n  - glm-5p3\n", -1) {
		got = append(got, m[1])
	}
	if !slices.Equal(got, []string{"default", "grok-4.7", "glm-5p3"}) {
		t.Fatal(got)
	}
}

func TestRemoveToolHomes(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"agent-1", "agent-2", "assistant", "draft-ab12", "map-3", "other"} {
		os.MkdirAll(filepath.Join(dir, n, "sessions"), 0o700)
	}
	RemoveToolHomes(dir, func(id int64) bool { return id == 1 })
	left, _ := os.ReadDir(dir)
	if len(left) != 3 || left[0].Name() != "agent-1" || left[1].Name() != "assistant" || left[2].Name() != "other" {
		t.Fatalf("left = %v", left)
	}
}

func TestGrokDefaultModelAndOneShot(t *testing.T) {
	if slices.Contains(grokArgs(Spec{Model: "default"}), "--model") {
		t.Error("grok/default must leave the model to grok")
	}
	t.Setenv("FAKE_GROK", recorded(t, "grok_run.jsonl"))
	m, dir := grokManager(t)
	o := wait(t, second(start(t, m, Spec{Key: "draft-1", Dir: t.TempDir(), Engine: EngineGrok, OneShot: true})))
	if _, err := os.Stat(filepath.Join(dir, "draft-1")); o.Status != "done" || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("status %s, the data of a one-shot run stays: %v", o.Status, err)
	}
}

// Spec.Env holds the accounts of every provider; each run gets only its own.
func TestEngineEnv(t *testing.T) {
	env := []string{"CLAUDE_CODE_OAUTH_TOKEN=secret", "GROK_AUTH_PATH=/a/auth.json"}
	if got := engineEnv(env, EngineClaude); len(got) != 1 || got[0] != env[0] {
		t.Errorf("claude: %v", got)
	}
	t.Setenv("XAI_API_KEY", "key") // it wins over a sign-in, so an account's run must not see it
	t.Setenv("GROK_AUTH_PATH", "/other")
	m, _ := grokManager(t)
	l, err := grokEngine{}.launch(m, Spec{Key: "agent-1", Dir: t.TempDir(), Engine: EngineGrok, Env: env})
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range l.env {
		if kv == env[0] || kv == "XAI_API_KEY=key" || kv == "GROK_AUTH_PATH=/other" {
			t.Errorf("grok gets %s", kv)
		}
	}
	if !slices.Contains(l.env, env[1]) {
		t.Error("grok does not get its account")
	}
}
