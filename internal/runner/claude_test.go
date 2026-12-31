package runner

import (
	"slices"
	"testing"
)

func TestHooksJSONTimeout(t *testing.T) {
	out := hooksJSON([]HookCmd{{Event: "PreToolUse", Matcher: "Bash", Command: "x", Timeout: 1800}, {Event: "Stop", Command: "y"}})
	pre := out["PreToolUse"][0]["hooks"].([]map[string]any)[0]
	if pre["timeout"] != 1800 {
		t.Fatalf("timeout = %v", pre["timeout"])
	}
	stop := out["Stop"][0]["hooks"].([]map[string]any)[0]
	if _, has := stop["timeout"]; has {
		t.Fatal("timeout without Timeout")
	}
}

// What is optional appears only when the run asks for it.
func TestClaudeArgsOptional(t *testing.T) {
	flags := []string{"--effort", "--max-budget-usd", "--resume", "--fork-session", "--add-dir", "--plugin-dir"}
	args := Spec{Model: "opus", Fork: true}.ClaudeArgs() // Fork without Resume means nothing
	for _, f := range flags {
		if slices.Contains(args, f) {
			t.Errorf("%s in %v", f, args)
		}
	}
	args = Spec{Model: "opus", Effort: "high", BudgetUSD: 1.5, Resume: "s", Fork: true, AddDirs: []string{"/a"}, PluginDirs: []string{"/p"}}.ClaudeArgs()
	for _, f := range flags {
		if !slices.Contains(args, f) {
			t.Errorf("no %s in %v", f, args)
		}
	}
}

// The servers go inline, or as the path of the file that already holds them.
func TestClaudeMCPConfig(t *testing.T) {
	spec := Spec{MCPServers: map[string]any{"team": map[string]any{"type": "http", "url": "http://x"}}}
	args := spec.ClaudeArgs()
	if got := args[slices.Index(args, "--mcp-config")+1]; got != `{"mcpServers":{"team":{"type":"http","url":"http://x"}}}` {
		t.Fatal(got)
	}
	spec.MCPFile = "/run/r1.mcp.json"
	args = spec.ClaudeArgs()
	if got := args[slices.Index(args, "--mcp-config")+1]; got != spec.MCPFile {
		t.Fatal(got)
	}
}

func TestUnknownEngine(t *testing.T) {
	m := NewManager("claude", t.TempDir())
	if _, err := m.Start(Spec{Key: "a", Engine: "nope"}, nil); err == nil {
		t.Fatal("an unknown engine must not start")
	}
	if n := m.ActiveCount(); n != 0 {
		t.Fatalf("the slot stays reserved: %d", n)
	}
}
