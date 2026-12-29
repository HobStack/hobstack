//go:build !windows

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

func TestDecideCodex(t *testing.T) {
	root := t.TempDir()
	home, out := filepath.Join(root, "home"), filepath.Join(root, "home-other")
	os.MkdirAll(home, 0o755)
	os.MkdirAll(out, 0o755)
	if err := os.Symlink(out, filepath.Join(home, "link")); err != nil {
		t.Fatal(err)
	}
	rulesOf := func(tools ...string) runner.ToolRules {
		allow, deny := prompt.Rules(tools, []string{home}, []string{"mcp__stock-db"}, []string{"git push"}, nil)
		return runner.ToolRules{Allow: allow, Deny: deny}
	}
	work, chat := rulesOf("write", "shell"), rulesOf("shell")
	call := func(tool, command string) codexEvent {
		return codexEvent{Tool: tool, Cwd: home, Input: map[string]any{"command": command}}
	}
	patch := func(headers ...string) codexEvent {
		return call("apply_patch", "*** Begin Patch\n"+strings.Join(headers, "\n@@\n-a\n+b\n")+"\n+b\n*** End Patch")
	}
	for _, c := range []struct {
		name  string
		rules runner.ToolRules
		ev    codexEvent
		want  bool
	}{
		{"patch inside", work, patch("*** Update File: a.go", "*** Add File: x/y/b.go"), true},
		{"one file outside", work, patch("*** Update File: a.go", "*** Update File: ../home-other/b.go"), false},
		{"absolute path outside", work, patch("*** Add File: " + filepath.Join(out, "a")), false},
		{"moved outside", work, patch("*** Update File: a.go\n*** Move to: ../home-other/a.go"), false},
		{"through a link", work, patch("*** Add File: link/a.go"), false},
		{"delete outside", work, patch("*** Delete File: ../home-other/a"), false},
		{"patch with no file", work, call("apply_patch", "nonsense"), false},
		{"patch in chat", chat, patch("*** Update File: a.go"), false},
		{"command", chat, call("Bash", "go test ./..."), true},
		{"blocked command", work, call("Bash", "cd x && git push"), false},
		{"patch typed in the shell", work, call("Bash", "apply_patch <<'EOF'\n*** Begin Patch\nEOF"), false},
		{"the same after cd", work, call("Bash", "cd .. && apply_patch <<'EOF'\nEOF"), false},
		{"the word in an argument", work, call("Bash", "grep apply_patch a.go"), true},
		{"team tool", chat, call("mcp__team__report_done", ""), true},
		{"library server", chat, call("mcp__stock-db__query", ""), true},
		{"another server", work, call("mcp__other__query", ""), false},
		{"image", chat, call("view_image", ""), true},
		{"subagent", work, call("spawn_agent", ""), false},
		{"no tool", work, codexEvent{}, false},
	} {
		if ok, why := decideCodex(c.rules, c.ev); ok != c.want {
			t.Errorf("%s: %v (%s)", c.name, ok, why)
		}
	}
}

func TestRunCodex(t *testing.T) {
	dir := t.TempDir()
	rules, calls := filepath.Join(dir, "rules.json"), filepath.Join(dir, "calls.jsonl")
	data, _ := json.Marshal(runner.ToolRules{Allow: []string{"Read", "Bash", "Edit(/" + dir + "/**)"}, Deny: []string{"Bash(git push:*)"}, Calls: calls})
	os.WriteFile(rules, data, 0o600)
	ask := func(file, in string) (int, string) {
		var out, errOut bytes.Buffer
		return RunCodex(file, strings.NewReader(in), &out, &errOut), errOut.String()
	}
	patch := `{"cwd":"` + dir + `","tool_name":"apply_patch","tool_input":{"command":"*** Begin Patch\n*** Add File: a\n+x\n*** End Patch"}}`
	if code, _ := ask(rules, patch); code != 2 {
		t.Error("a change that cannot be recorded was allowed")
	}
	os.WriteFile(calls, nil, 0o600)
	for _, c := range []struct {
		file, in string
		want     int
	}{
		{filepath.Join(dir, "missing"), patch, 2},
		{rules, "nonsense", 2},
		{rules, patch, 0},
		{rules, `{"tool_name":"Bash","tool_input":{"command":"ls"}}`, 0},
		{rules, `{"tool_name":"Bash","tool_input":{"command":"git push"}}`, 2},
	} {
		if code, why := ask(c.file, c.in); code != c.want || code == 2 && !strings.HasPrefix(why, runner.GuardPrefix) {
			t.Errorf("%s: %d %s", c.in, code, why)
		}
	}
	got, _ := os.ReadFile(calls)
	lines := strings.Split(strings.TrimSpace(string(got)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"cwd":"`+dir) || strings.Contains(lines[0], "denied") || !strings.Contains(lines[1], "denied") {
		t.Errorf("recorded: %s", got)
	}
}
