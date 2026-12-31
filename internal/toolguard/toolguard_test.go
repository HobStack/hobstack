package toolguard

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hobstack/internal/prompt"
	"hobstack/internal/runner"
)

func TestDecide(t *testing.T) {
	root := t.TempDir()
	home, out := filepath.Join(root, "home"), filepath.Join(root, "home-other")
	os.MkdirAll(home, 0o755)
	os.MkdirAll(out, 0o755)
	if err := os.Symlink(out, filepath.Join(home, "link")); err != nil {
		t.Skip("no symlinks here")
	}
	rulesOf := func(tools ...string) runner.ToolRules {
		allow, deny := prompt.Rules(tools, []string{home}, []string{"mcp__stock-db"}, []string{"git push"}, nil)
		return runner.ToolRules{Allow: allow, Deny: deny}
	}
	work, chat := rulesOf("write", "shell"), rulesOf("shell")
	in := func(kv ...string) map[string]any {
		m := map[string]any{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	for _, c := range []struct {
		name  string
		rules runner.ToolRules
		ev    event
		want  bool
	}{
		{"edit inside", work, event{Tool: "search_replace", Input: in("file_path", filepath.Join(home, "a.go"))}, true},
		{"new file in a new folder", work, event{Tool: "write", Input: in("file_path", filepath.Join(home, "x", "y", "a.go"))}, true},
		{"relative path", work, event{Tool: "write", Cwd: home, Input: in("file_path", "a.go")}, true},
		{"relative path that leaves", work, event{Tool: "write", Cwd: home, Input: in("file_path", "../a.go")}, false},
		{"folder with the same prefix", work, event{Tool: "write", Input: in("file_path", filepath.Join(out, "a.go"))}, false},
		{"through a link", work, event{Tool: "write", Input: in("file_path", filepath.Join(home, "link", "a.go"))}, false},
		{"the resolved path wins", work, event{Tool: "write", Resolved: filepath.Join(out, "a"), Input: in("file_path", filepath.Join(home, "a"))}, false},
		{"delete outside", work, event{Tool: "Delete", Input: in("path", filepath.Join(out, "a"))}, false},
		{"write with no path", work, event{Tool: "write"}, false},
		{"write in chat", chat, event{Tool: "write", Input: in("file_path", filepath.Join(home, "a.go"))}, false},
		{"read", chat, event{Tool: "read_file", Input: in("target_file", "/etc/hosts")}, true},
		{"command", chat, event{Tool: "run_terminal_command", Input: in("command", "go test ./...")}, true},
		{"blocked command", work, event{Tool: "run_terminal_command", Input: in("command", "cd x && git push")}, false},
		{"team tool", chat, event{Tool: "team__report_done"}, true},
		{"library server", chat, event{Tool: "stock-db__query"}, true},
		{"another server", work, event{Tool: "other__query"}, false},
		{"web without web", work, event{Tool: "web_fetch", Input: in("url", "https://x")}, false},
		{"web", rulesOf("web"), event{Tool: "web_fetch", Input: in("url", "https://x")}, true},
		{"its own todo list", work, event{Tool: "todo_write"}, false},
		{"unknown tool", work, event{Tool: "send_feedback"}, false},
		{"no tool", work, event{}, false},
	} {
		if ok, why := decide(c.rules, c.ev); ok != c.want {
			t.Errorf("%s: %v (%s)", c.name, ok, why)
		}
	}
}

// What the guard cannot read is refused, never let through.
func TestRunFailsClosed(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "rules.json")
	data, _ := json.Marshal(runner.ToolRules{Allow: []string{"Read"}})
	os.WriteFile(good, data, 0o600)
	var out, errOut bytes.Buffer
	if code := Run(filepath.Join(dir, "missing.json"), strings.NewReader(`{"toolName":"read_file"}`), &out, &errOut); code != 2 {
		t.Fatalf("no rules file: %d", code)
	}
	if code := Run(good, strings.NewReader("nonsense"), &out, &errOut); code != 2 {
		t.Fatalf("bad input: %d", code)
	}
	if code := Run(good, strings.NewReader(`{"toolName":"read_file"}`), &out, &errOut); code != 0 || out.Len() != 0 {
		t.Fatalf("allowed: %d %s", code, out.String())
	}
	if Run(good, strings.NewReader(`{"toolName":"write","toolInput":{"file_path":"/x"}}`), &out, &errOut); !strings.Contains(out.String(), `"decision":"deny"`) {
		t.Fatalf("refused: %s", out.String())
	}
}
