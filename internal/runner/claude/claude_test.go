package claude

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"hobstack/internal/prompt"
	"hobstack/internal/runner"
)

func argAfter(args []string, flag string) string {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func TestCapsAndKind(t *testing.T) {
	r := New(func() string { return "/bin/claude" })
	if r.ID() != ID || r.Kind() != runner.KindCLI || r.Binary() != "/bin/claude" {
		t.Fatalf("id=%s kind=%s bin=%s", r.ID(), r.Kind(), r.Binary())
	}
	c := r.Caps()
	if !c.WriteFiles || !c.Shell || !c.MCP || !c.Resume || !c.NativeBudget || !c.NativeCost || !c.Hooks || !c.PermissionAsk || !c.StreamTools {
		t.Fatalf("claude caps = %+v", c)
	}
}

func TestCompileAgentRequest(t *testing.T) {
	req := runner.Request{
		ID: "r1", Key: "agent-1", Dir: "/proj",
		Prompt: "do the work", SystemPrompt: "you are Rook",
		Model: "sonnet", Effort: "xhigh",
		Resume: "s-1", Fork: true,
		MCPURL:    "http://127.0.0.1:7777/mcp/tok",
		Tools:     []string{"write", "shell"},
		WriteDirs: []string{"/proj"},
		MCPAllow:  []string{"mcp__stock-db"},
		CmdDeny:   []string{"git push"},
		CmdAllow:  []string{"git stash"},
		Hooks:     []runner.Hook{{Event: "PreToolUse", Matcher: "Edit", Command: "hobstack hook-run"}},
		PluginDir: "/lib/plugin",
		ExtraDirs: []string{"/other", "/files"},
		BudgetUSD: 1.5,
		Env:       []string{"CLAUDE_CODE_OAUTH_TOKEN=t"},
		HookEnv:   []string{"HOBSTACK_PROJECT=3"},
	}
	spec, err := New(nil).Compile(req)
	if err != nil {
		t.Fatal(err)
	}
	if spec.ID != "r1" || spec.Key != "agent-1" || spec.Dir != "/proj" || spec.Prompt != "do the work" {
		t.Fatalf("spec = %+v", spec)
	}
	if slices.Contains(spec.Args, spec.Prompt) {
		t.Fatal("the turn must stay on stdin, not in Args")
	}
	joined := strings.Join(spec.Args, " ")
	for _, want := range []string{"-p", "--output-format stream-json", "--verbose", "--model sonnet",
		"--append-system-prompt you are Rook", "--setting-sources user", "--permission-mode dontAsk",
		"--strict-mcp-config", "--effort xhigh", "--max-budget-usd 1.50", "--resume s-1", "--fork-session",
		"--add-dir /other", "--add-dir /files", "--plugin-dir /lib/plugin"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %v", want, spec.Args)
		}
	}
	if argAfter(spec.Args, "--mcp-config") != prompt.MCPConfig(req.MCPURL, nil) {
		t.Fatalf("mcp-config = %s", argAfter(spec.Args, "--mcp-config"))
	}
	settings := argAfter(spec.Args, "--settings")
	if settings != prompt.Settings(req.Tools, req.WriteDirs, req.MCPAllow, req.CmdDeny, req.CmdAllow,
		[]prompt.HookCmd{{Event: "PreToolUse", Matcher: "Edit", Command: "hobstack hook-run"}}) {
		t.Fatalf("settings = %s", settings)
	}
	if !slices.Equal(spec.Env, req.Env) || !slices.Equal(spec.HookEnv, req.HookEnv) {
		t.Fatalf("env = %v hook = %v", spec.Env, spec.HookEnv)
	}
}

func TestCompileHelperRequest(t *testing.T) {
	req := runner.Request{
		Dir: "/tmp", Prompt: "analyse", SystemPrompt: "read only", Model: "haiku",
		MCPURL:     "http://127.0.0.1:1/mcp/abc",
		AllowTools: []string{"Read", "Glob", "Grep", "LS", "mcp__team__propose_setup"},
		DenyTools:  []string{"Write", "Edit", "Bash"},
		ExtraDirs:  []string{"/b"},
		Resume:     "sid-1",
	}
	spec := MustSpec(req)
	var cfg struct {
		Permissions struct{ Allow, Deny []string } `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(argAfter(spec.Args, "--settings")), &cfg); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cfg.Permissions.Allow, req.AllowTools) || !slices.Equal(cfg.Permissions.Deny, req.DenyTools) {
		t.Fatalf("helper settings = %+v", cfg)
	}
	if argAfter(spec.Args, "--resume") != "sid-1" || argAfter(spec.Args, "--add-dir") != "/b" {
		t.Fatalf("args = %v", spec.Args)
	}
	if strings.Contains(strings.Join(spec.Args, " "), "--fork-session") {
		t.Fatal("fork without Fork")
	}
}

func TestCompileMCPConfigPath(t *testing.T) {
	spec := MustSpec(runner.Request{MCPConfig: "/run/r1.mcp.json", MCPURL: "http://x/mcp/t"})
	if argAfter(spec.Args, "--mcp-config") != "/run/r1.mcp.json" {
		t.Fatalf("mcp-config = %s", argAfter(spec.Args, "--mcp-config"))
	}
}

func TestLimitWrappers(t *testing.T) {
	msg := "You've hit your 5-hour limit · resets 9:50pm (Europe/Bucharest)"
	if !IsLimitError(msg) {
		t.Fatal("limit message")
	}
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	if _, ok := LimitReset(msg, now); !ok {
		t.Fatal("reset time")
	}
}
