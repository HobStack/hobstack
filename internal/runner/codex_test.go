//go:build !windows

package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// codexManager: a manager whose codex is the fake one, signed in.
func codexManager(t *testing.T) (m *Manager, home, dir string) {
	t.Helper()
	home = t.TempDir()
	for _, d := range []string{filepath.Join(home, ".local", "bin"), filepath.Join(home, ".codex")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(recorded(t, "fakecodex.sh"), filepath.Join(home, ".local", "bin", "codex")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".codex", "auth.json"), []byte("machine"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CODEX_API_KEY", "")
	dir = filepath.Join(home, "homes")
	m = NewManager("", t.TempDir())
	m.SetCodex(home, dir, "/opt/it's/hobstack")
	return m, home, dir
}

const codexTestThread = "01a2c1e0-ef94-7f03-971e-679787382848" // the thread of codex_run.jsonl

// writeCodexSession: the counters codex leaves in the session's file.
func writeCodexSession(t *testing.T, home string, total, last int) {
	t.Helper()
	dir := filepath.Join(home, "sessions", "2026", "12", "29")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	line := fmt.Sprintf(`{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":%d,"cached_input_tokens":98000,"output_tokens":49},"last_token_usage":{"input_tokens":%d,"cached_input_tokens":1000,"output_tokens":60},"model_context_window":258400}}}`, total, last)
	if err := os.WriteFile(filepath.Join(dir, "rollout-x-"+codexTestThread+".jsonl"), []byte("{}\n"+line+"\n{\"type\":\"other\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A recorded run comes out in HobStack's words, with what only the guard saw: the refusals and the changed lines.
func TestCodexRun(t *testing.T) {
	t.Setenv("FAKE_CODEX", recorded(t, "codex_run.jsonl"))
	t.Setenv("FAKE_CALLS", recorded(t, "codex_calls.jsonl"))
	m, _, dir := codexManager(t)
	writeCodexSession(t, filepath.Join(dir, "agent-1"), 100000, 13000)
	o := wait(t, second(start(t, m, Spec{Key: "agent-1", Dir: t.TempDir(), Engine: EngineCodex, Prompt: "go", BudgetUSD: 0.05, Resume: codexTestThread})))
	if o.Status != "done" || o.Engine != EngineCodex || o.SessionID != codexTestThread || o.CostUSD != 0 {
		t.Fatalf("outcome = %+v", o)
	}
	// codex counts the whole session (111659 in, 749 out); before this run it had 100000 and 49
	if o.Tokens != 11659+700 {
		t.Errorf("tokens = %d", o.Tokens)
	}
	if o.ContextWindow != 258400 || o.ContextTokens < 13000 {
		t.Errorf("context = %d of %d", o.ContextTokens, o.ContextWindow)
	}
	if len(o.Changes) != 2 {
		t.Fatalf("changes = %+v", o.Changes)
	}
	edit, create := o.Changes[0], o.Changes[1]
	if edit.Tool != "Edit" || edit.Path != "/work/notes.txt" || !slices.Equal(edit.Patch[0].Lines, []string{"-hello from notes", "+bye"}) {
		t.Errorf("edit = %+v (not the patch that failed before it)", edit)
	}
	if create.Tool != "Write" || create.Kind != "create" || !slices.Equal(create.Patch[0].Lines, []string{"+one", "+two"}) {
		t.Errorf("create = %+v", create)
	}
	if !slices.Contains(o.Commands, Command{"cat notes.txt", true}) || !slices.Contains(o.Commands, Command{"false", false}) {
		t.Errorf("commands = %+v", o.Commands)
	}
	if !slices.Contains(o.ToolUses, "mcp__team__report_done") {
		t.Errorf("tools = %v", o.ToolUses)
	}
	if len(o.Denials) != 2 || o.Denials[0].Tool != "Bash" || o.Denials[0].Command != "git push origin main" || o.Denials[1].Tool != "Edit" || o.Denials[1].Detail != "../x.txt" {
		t.Errorf("denials = %+v", o.Denials)
	}
}

func TestCodexFailures(t *testing.T) {
	m, home, _ := codexManager(t)
	t.Setenv("FAKE_CODEX", "lost")
	o := wait(t, second(start(t, m, Spec{Key: "agent-1", Dir: t.TempDir(), Engine: EngineCodex, Resume: "x"})))
	if o.Status != "failed" || !strings.Contains(o.Error, "no rollout found") {
		t.Fatalf("outcome = %+v", o)
	}
	failed := filepath.Join(t.TempDir(), "failed.jsonl")
	os.WriteFile(failed, []byte(`{"type":"thread.started","thread_id":"t"}`+"\n"+`{"type":"turn.failed","error":{"message":"the model gpt-0 is not supported"}}`+"\n"), 0o600)
	t.Setenv("FAKE_CODEX", failed)
	o = wait(t, second(start(t, m, Spec{Key: "agent-1", Dir: t.TempDir(), Engine: EngineCodex})))
	if o.Status != "failed" || !strings.Contains(o.Error, "gpt-0") {
		t.Fatalf("outcome = %+v", o)
	}
	os.Remove(filepath.Join(home, ".codex", "auth.json"))
	if _, err := m.Start(Spec{Key: "agent-1", Engine: EngineCodex}, nil); !errors.Is(err, ErrCodexSignedOut) {
		t.Fatalf("signed out: %v", err)
	}
	m.SetCodex(home, t.TempDir(), "") // no guard
	if _, err := m.Start(Spec{Key: "agent-1", Engine: EngineCodex}, nil); err == nil || m.ActiveCount() != 0 {
		t.Fatalf("a run without the guard: %v, %d active", err, m.ActiveCount())
	}
}

func TestCodexPreparesTheRun(t *testing.T) {
	show, account, plugin := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("FAKE_CODEX", "show")
	t.Setenv("SHOW_DIR", show)
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "inherited")
	m, _, dir := codexManager(t)
	t.Setenv("CODEX_API_KEY", "key") // it would win over the account's sign-in
	os.WriteFile(filepath.Join(account, "auth.json"), []byte("work"), 0o600)
	os.MkdirAll(filepath.Join(plugin, "skills", "greet"), 0o755)
	home := filepath.Join(dir, "agent-7")
	os.MkdirAll(filepath.Join(home, "skills"), 0o700)
	os.Symlink("/gone", filepath.Join(home, "skills", "old"))
	o := wait(t, second(start(t, m, Spec{Key: "agent-7", Dir: t.TempDir(), Engine: EngineCodex, Prompt: "the turn", System: "You are \"Rook\"",
		Model: "gpt-6-luna", Effort: "high", Resume: "s1", Fork: true, PluginDirs: []string{plugin},
		Env: []string{"CLAUDE_CODE_OAUTH_TOKEN=secret", "CODEX_HOME=" + account}, HookEnv: []string{"HOBSTACK_AGENT=Rook"},
		Allow: []string{"Read", "Edit(//w/**)"}, Deny: []string{"Bash(git push:*)"},
		Hooks: []HookCmd{{Event: "PreToolUse", Matcher: "Bash", Command: "x hook-run y"}},
		MCPServers: map[string]any{"team": map[string]any{"type": "http", "url": "http://127.0.0.1/mcp/tok", "headers": map[string]string{"A": "b"}},
			"db": map[string]any{"command": "npx", "args": []string{"-y"}, "env": map[string]string{"KEY": "s3cret"}}}})))
	if o.Status != "done" {
		t.Fatalf("outcome = %+v", o)
	}
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(b))
	}
	if read(filepath.Join(show, "turn")) != "the turn" || read(filepath.Join(show, "env")) != "||Rook" || read(filepath.Join(show, "auth")) != "work" {
		t.Errorf("turn, env or account: %s | %s", read(filepath.Join(show, "env")), read(filepath.Join(show, "auth")))
	}
	if args := read(filepath.Join(show, "args")); !strings.HasSuffix(args, "--model gpt-6-luna --effort high fork s1 -") {
		t.Errorf("args = %s", args)
	}
	cfg := read(filepath.Join(show, "config.toml"))
	for _, want := range []string{`You are \"Rook\"`, `sandbox_mode = "danger-full-access"`, `web_search = "disabled"`, "unified_exec_tty = false", "[agents]\nenabled = false",
		"[mcp_servers.\"team\"]\nurl = \"http://127.0.0.1/mcp/tok\"\nhttp_headers = { \"A\" = \"b\" }", "required = true", `env = { "KEY" = "s3cret" }`} {
		if !strings.Contains(cfg, want) {
			t.Errorf("config.toml without %s:\n%s", want, cfg)
		}
	}
	if _, err := os.Stat(filepath.Join(home, "config.toml")); !errors.Is(err, os.ErrNotExist) {
		t.Error("config.toml (the secrets) stays after the run")
	}
	if skills, _ := os.ReadDir(filepath.Join(home, "skills")); len(skills) != 1 || skills[0].Name() != "greet" {
		t.Errorf("skills = %v", skills)
	}
	var hooks struct {
		Hooks map[string][]struct {
			Matcher string
			Hooks   []struct{ Command string }
		}
	}
	if err := json.Unmarshal([]byte(read(filepath.Join(home, "hooks.json"))), &hooks); err != nil {
		t.Fatal(err)
	}
	pre := hooks.Hooks["PreToolUse"]
	if len(pre) != 2 || pre[0].Matcher != "" || pre[1].Matcher != "Bash" || pre[0].Hooks[0].Command != `'/opt/it'\''s/hobstack' codex-guard '`+filepath.Join(home, "hobstack-rules.json")+`' || exit 2` {
		t.Errorf("hooks = %+v", pre)
	}
}

// A run that may neither write nor run commands is also in Codex's own sandbox.
func TestCodexReadOnly(t *testing.T) {
	cfg, err := codexConfig(Spec{Allow: []string{"Read", "WebSearch"}})
	if err != nil || !strings.Contains(cfg, `sandbox_mode = "read-only"`) || !strings.Contains(cfg, `web_search = "live"`) {
		t.Fatalf("%v\n%s", err, cfg)
	}
	if slices.Contains(codexArgs(Spec{Model: "default"}), "--model") {
		t.Error("codex/default must leave the model to codex")
	}
}

func TestCodexModels(t *testing.T) {
	_, home, _ := codexManager(t)
	account := t.TempDir()
	bin := FindCodex(home)
	if _, err := CodexModels(context.Background(), bin, home, account); !errors.Is(err, ErrCodexSignedOut) {
		t.Fatalf("an account before its login: %v", err)
	}
	os.WriteFile(filepath.Join(account, "auth.json"), []byte("x"), 0o600)
	list, err := CodexModels(context.Background(), bin, home, account)
	if err != nil || !slices.Equal(list, []ToolModel{{"gpt-6-luna", "GPT-6-Luna"}}) {
		t.Fatalf("%v, %v", list, err)
	}
}

func TestUnwrapShell(t *testing.T) {
	for in, want := range map[string]string{
		`/bin/zsh -lc 'go test ./...'`:   "go test ./...",
		`/bin/zsh -lc false`:             "false",
		`bash -c "echo \"a\" 'b' \$x"`:   `echo "a" 'b' $x`,
		`/bin/zsh -lc 'echo '\''a'\'''`:  "echo 'a'",
		`/bin/zsh -lc "echo 'it'\"'\"x"`: `echo 'it'"'"x`,
		`git status`:                     "git status",
		`/bin/zsh -lc a b`:               "/bin/zsh -lc a b",
	} {
		if got := unwrapShell(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

func TestPatch(t *testing.T) {
	text := "*** Begin Patch\n*** Update File: a.txt\n*** Move to: ../b.txt\n@@ top\n one\n-two\n+2\n+2b\n@@\n-five\n+5\n*** Add File: /x/new\n+++ plus\n*** Delete File: old\n*** End Patch"
	if got := PatchPaths(text); !slices.Equal(got, []string{"a.txt", "../b.txt", "/x/new", "old"}) {
		t.Fatalf("paths = %v", got)
	}
	files := parsePatch(text)
	if got := files[1].added(); !slices.Equal(got, []string{"++ plus"}) {
		t.Errorf("added = %v", got)
	}
	path := filepath.Join(t.TempDir(), "a.txt")
	os.WriteFile(path, []byte("zero\none\n2\n2b\nthree\n5\n"), 0o600)
	h := files[0].numbered(path)
	if len(h) != 2 || h[0].NewStart != 2 || h[0].OldStart != 2 || h[1].NewStart != 6 || h[1].OldStart != 5 || h[1].OldLines != 1 {
		t.Errorf("hunks = %+v", h)
	}
}
