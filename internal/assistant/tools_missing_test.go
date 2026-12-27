package assistant

import (
	"strings"
	"testing"

	"hobstack/internal/runner"
)

func TestToolsMissing(t *testing.T) {
	// the Windows run: the server connected, none of its tools loaded
	got := toolsMissing(runner.Outcome{Init: &runner.Init{Version: "2.1.318", Tools: []string{"ToolSearch", "WebFetch"},
		MCP: map[string]string{"team": "connected"}}})
	if !strings.Contains(got, "did not load") || !strings.Contains(got, "2.1.318") || !strings.Contains(got, "connected") {
		t.Errorf("missing tools: %q", got)
	}
	// the server failed
	if got := toolsMissing(runner.Outcome{Init: &runner.Init{Version: "2.1.356", MCP: map[string]string{"team": "failed"}}}); !strings.Contains(got, "failed") {
		t.Errorf("failed server: %q", got)
	}
	// the tools are there
	if got := toolsMissing(runner.Outcome{Init: &runner.Init{Tools: []string{"mcp__team__get_project"}}}); got != "" {
		t.Errorf("tools loaded: %q", got)
	}
	// left out of the init list but called (deferred): fine
	if got := toolsMissing(runner.Outcome{Init: &runner.Init{}, ToolUses: []string{"mcp__team__get_overview"}}); got != "" {
		t.Errorf("called: %q", got)
	}
	// no init event: nothing to say
	if got := toolsMissing(runner.Outcome{}); got != "" {
		t.Errorf("no init: %q", got)
	}
}
