package prompt

import "hobstack/internal/runner"

// Settings and MCPConfig: the rules and the servers as claude receives them (the tests check that form).
func Settings(tools, writeDirs, extraAllow, cmdDeny, granted []string, hooks []runner.HookCmd) string {
	allow, deny := Rules(tools, writeDirs, extraAllow, cmdDeny, granted)
	return runner.ClaudeSettings(allow, deny, hooks)
}

func MCPConfig(url string, extra map[string]any) string {
	return runner.MCPConfigJSON(MCPServers(url, extra))
}
