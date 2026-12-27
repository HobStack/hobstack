package opencode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"hobstack/internal/runner"
)

func TestCapsAndKind(t *testing.T) {
	r := New(func() string { return "/bin/opencode" }, t.TempDir())
	if r.ID() != ID || r.Kind() != runner.KindCLI || r.Binary() != "/bin/opencode" {
		t.Fatalf("id=%s kind=%s bin=%s", r.ID(), r.Kind(), r.Binary())
	}
	c := r.Caps()
	if !c.WriteFiles || !c.Shell || !c.MCP || !c.Resume || !c.NativeCost || !c.StreamTools || c.Hooks || c.NativeBudget {
		t.Fatalf("caps = %+v", c)
	}
	if !runner.CodingCaps(r) {
		t.Fatal("OpenCode must satisfy coding caps")
	}
}

func TestCompileArgvAndConfig(t *testing.T) {
	dir := t.TempDir()
	r := New(func() string { return "opencode" }, dir)
	req := runner.Request{
		ID: "r1", Key: "agent-1", Dir: "/proj",
		Prompt: "do the work", SystemPrompt: "you are Rook",
		Model: "anthropic/claude-sonnet-5-5", Effort: "high",
		Resume: "ses_abc", Fork: true,
		MCPURL: "http://127.0.0.1:7777/mcp/tok",
		LibraryServers: map[string]any{
			"stock-db": map[string]any{"type": "http", "url": "http://127.0.0.1:9/mcp", "headers": map[string]string{"Authorization": "Bearer s3cr3t"}},
		},
		Tools: []string{"write", "shell"}, WriteDirs: []string{"/proj"},
		MCPAllow: []string{"mcp__stock-db"}, ExtraDirs: []string{"/other"},
	}
	spec, err := r.Compile(req)
	if err != nil {
		t.Fatal(err)
	}
	defer spec.Cleanup()
	joined := strings.Join(spec.Args, " ")
	for _, want := range []string{"run", "--format json", "--auto", "--agent hobstack", "--dir /proj",
		"--model anthropic/claude-sonnet-5-5", "--variant high", "--session ses_abc", "--fork"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %v", want, spec.Args)
		}
	}
	if slices.Contains(spec.Args, spec.Prompt) {
		t.Fatal("Compile must leave the prompt off Args; Manager appends it (PromptArg)")
	}
	if !spec.PromptArg || spec.Prompt != "do the work" {
		t.Fatalf("promptArg=%v prompt=%q", spec.PromptArg, spec.Prompt)
	}
	cfgPath := ""
	for _, kv := range spec.Env {
		if strings.HasPrefix(kv, "OPENCODE_CONFIG=") {
			cfgPath = strings.TrimPrefix(kv, "OPENCODE_CONFIG=")
		}
	}
	if cfgPath == "" {
		t.Fatal("OPENCODE_CONFIG missing")
	}
	info, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("config mode = %o, want 0600", info.Mode().Perm())
	}
	raw, _ := os.ReadFile(cfgPath)
	if strings.Contains(string(raw), "s3cr3t") && !strings.Contains(cfgPath, dir) {
		t.Fatal("secret leaked outside the config dir")
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	mcp := cfg["mcp"].(map[string]any)["servers"].(map[string]any)
	team := mcp["team"].(map[string]any)
	if team["url"] != req.MCPURL || team["type"] != "remote" {
		t.Fatalf("team mcp = %+v", team)
	}
	stock := mcp["stock-db"].(map[string]any)
	if stock["type"] != "remote" {
		t.Fatalf("library server = %+v", stock)
	}
	sys := cfg["agents"].(map[string]any)["hobstack"].(map[string]any)["system"].(string)
	if !strings.Contains(sys, "you are Rook") || !strings.Contains(sys, "team_create_task") {
		t.Fatalf("system = %s", sys)
	}
}

func TestCompileHelperPermissions(t *testing.T) {
	r := New(nil, t.TempDir())
	spec, err := r.Compile(runner.Request{
		ID: "h1", Prompt: "analyse", MCPURL: "http://x/mcp/t",
		AllowTools: []string{"Read", "Glob", "Grep", "LS", "mcp__team__propose_setup"},
		DenyTools:  []string{"Write", "Bash"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer spec.Cleanup()
	raw, _ := os.ReadFile(filepath.Join(r.configDir, "h1.opencode.json"))
	if !strings.Contains(string(raw), `"action": "team_propose_setup"`) && !strings.Contains(string(raw), `"action":"team_propose_setup"`) {
		// indent uses spaces
		if !strings.Contains(string(raw), "team_propose_setup") {
			t.Fatalf("helper config missing team_propose_setup:\n%s", raw)
		}
	}
}

func TestTrackerOutcome(t *testing.T) {
	var tr tracker
	tr.observe([]byte(`{"type":"step_start","sessionID":"ses_1","part":{"type":"step-start"}}`))
	tr.observe([]byte(`{"type":"tool_use","sessionID":"ses_1","part":{"id":"t1","tool":"edit","state":{"status":"completed","input":{"filePath":"/p/a.go"}}}}`))
	tr.observe([]byte(`{"type":"tool_use","sessionID":"ses_1","part":{"id":"t2","tool":"bash","state":{"status":"completed","input":{"command":"go test ./..."}}}}`))
	tr.observe([]byte(`{"type":"step_finish","sessionID":"ses_1","part":{"reason":"tool-calls","cost":0.01,"tokens":{"input":4,"output":10,"reasoning":0,"cache":{"read":100,"write":2}}}}`))
	tr.observe([]byte(`{"type":"text","sessionID":"ses_1","part":{"type":"text","text":"done"}}`))
	o := tr.Outcome("r", nil, false)
	if o.Status != "done" || o.SessionID != "ses_1" || o.Result != "done" || o.CostUSD != 0.01 || o.Tokens != 116 {
		t.Fatalf("%+v", o)
	}
	if len(o.Changes) != 1 || o.Changes[0].Path != "/p/a.go" || len(o.Commands) != 1 || o.Commands[0].Text != "go test ./..." {
		t.Fatalf("changes=%+v commands=%+v", o.Changes, o.Commands)
	}
}

func TestTrackerError(t *testing.T) {
	var tr tracker
	tr.observe([]byte(`{"type":"error","sessionID":"ses_1","error":{"name":"ProviderError","data":{"message":"no key"}}}`))
	o := tr.Outcome("r", nil, false)
	if o.Status != "failed" || o.Error != "no key" {
		t.Fatalf("%+v", o)
	}
}

func TestFindMissing(t *testing.T) {
	if p := Find(t.TempDir()); p != "" && !strings.Contains(p, "opencode") {
		t.Fatalf("Find = %q", p)
	}
}

func TestConvertLocalMCP(t *testing.T) {
	got := convertMCP(map[string]any{"command": "npx", "args": []any{"-y", "srv"}, "env": map[string]string{"K": "v"}})
	if got["type"] != "local" {
		t.Fatalf("%+v", got)
	}
	cmd := got["command"].([]string)
	if strings.Join(cmd, " ") != "npx -y srv" {
		t.Fatalf("command = %v", cmd)
	}
}
