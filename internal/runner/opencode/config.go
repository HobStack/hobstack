package opencode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"hobstack/internal/runner"
)

// writeConfig writes a per-run 0600 OpenCode config: MCP servers (HobStack + Library),
// the system prompt as a custom agent, and permission rules from the Request.
func writeConfig(dir string, req runner.Request) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, req.ID+".opencode.json")
	cfg := map[string]any{
		"$schema": "https://opencode.ai/config.json",
		"mcp":     map[string]any{"servers": mcpServers(req)},
		"agents": map[string]any{
			"hobstack": map[string]any{
				"mode":   "primary",
				"system": systemOf(req),
			},
		},
		"permissions": permissionsOf(req),
	}
	if req.Model != "" {
		cfg["model"] = req.Model
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return "", err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}

func systemOf(req runner.Request) string {
	sys := strings.TrimSpace(req.SystemPrompt)
	note := "HobStack MCP tools are named team_<tool> (for example team_create_task, team_report_done, team_ask_user). When instructions mention mcp__team__X, call team_X."
	if sys == "" {
		return note
	}
	return sys + "\n\n" + note
}

func mcpServers(req runner.Request) map[string]any {
	servers := map[string]any{}
	if req.MCPURL != "" {
		servers["team"] = map[string]any{"type": "remote", "url": req.MCPURL, "oauth": false, "codemode": false}
	}
	extra := req.LibraryServers
	if extra == nil && strings.HasPrefix(strings.TrimSpace(req.MCPConfig), "{") {
		var wrap struct {
			MCPServers map[string]any `json:"mcpServers"`
		}
		if json.Unmarshal([]byte(req.MCPConfig), &wrap) == nil {
			extra = wrap.MCPServers
		}
	}
	for name, raw := range extra {
		if name == "" || name == "team" {
			continue
		}
		servers[name] = convertMCP(raw)
	}
	return servers
}

// convertMCP turns a Claude-style Library server into OpenCode's remote/local shape.
func convertMCP(raw any) map[string]any {
	m, _ := raw.(map[string]any)
	if m == nil {
		return map[string]any{"type": "remote", "url": "", "disabled": true}
	}
	if url, _ := m["url"].(string); url != "" {
		out := map[string]any{"type": "remote", "url": url, "oauth": false, "codemode": false}
		if h, ok := m["headers"]; ok {
			out["headers"] = h
		}
		return out
	}
	cmd, _ := m["command"].(string)
	var args []string
	switch a := m["args"].(type) {
	case []string:
		args = a
	case []any:
		for _, x := range a {
			if s, ok := x.(string); ok {
				args = append(args, s)
			}
		}
	}
	command := append([]string{}, cmd)
	command = append(command, args...)
	out := map[string]any{"type": "local", "command": command, "codemode": false}
	if env, ok := m["env"]; ok {
		out["environment"] = env
	}
	return out
}

func permissionsOf(req runner.Request) []map[string]string {
	allow := func(action, resource string) map[string]string {
		return map[string]string{"action": action, "resource": resource, "effect": "allow"}
	}
	deny := func(action, resource string) map[string]string {
		return map[string]string{"action": action, "resource": resource, "effect": "deny"}
	}
	// start from deny-all for helper runs; agent runs allow read and the ticked tools
	var rules []map[string]string
	if req.AllowTools != nil {
		rules = append(rules, deny("*", "*"))
		for _, t := range req.AllowTools {
			rules = append(rules, allow(openCodeAction(t), "*"))
		}
		for _, t := range req.DenyTools {
			rules = append(rules, deny(openCodeAction(t), "*"))
		}
		rules = append(rules, allow("team_*", "*"))
		return rules
	}
	rules = append(rules,
		allow("read", "*"), allow("glob", "*"), allow("grep", "*"),
		allow("team_*", "*"),
	)
	for _, name := range req.MCPAllow {
		// "mcp__stock-db" -> "stock-db_*"
		n := strings.TrimPrefix(name, "mcp__")
		if n != "" && n != "team" {
			rules = append(rules, allow(n+"_*", "*"))
		}
	}
	write := false
	shell := false
	web := false
	for _, t := range req.Tools {
		switch t {
		case "write":
			write = true
		case "shell", "git", "git-read", "packages":
			shell = true
		case "web":
			web = true
		}
	}
	if write {
		if len(req.WriteDirs) == 0 {
			rules = append(rules, allow("edit", "*"))
		} else {
			for _, d := range req.WriteDirs {
				rules = append(rules, allow("edit", strings.TrimSuffix(d, "/")+"/*"))
			}
		}
	} else {
		rules = append(rules, deny("edit", "*"))
	}
	if shell {
		rules = append(rules, allow("shell", "*"))
		for _, p := range req.CmdDeny {
			rules = append(rules, deny("shell", p+" *"), deny("shell", p))
		}
		for _, p := range req.CmdAllow {
			rules = append(rules, allow("shell", p+" *"), allow("shell", p))
		}
	} else {
		rules = append(rules, deny("shell", "*"))
	}
	if web {
		rules = append(rules, allow("webfetch", "*"), allow("websearch", "*"))
	} else {
		rules = append(rules, deny("webfetch", "*"), deny("websearch", "*"))
	}
	for _, d := range req.ExtraDirs {
		rules = append(rules, allow("external_directory", strings.TrimSuffix(d, "/")+"/*"))
		rules = append(rules, allow("read", strings.TrimSuffix(d, "/")+"/*"))
	}
	return rules
}

// openCodeAction maps a Claude / HobStack tool name to an OpenCode permission action.
func openCodeAction(name string) string {
	switch name {
	case "Read", "LS":
		return "read"
	case "Glob":
		return "glob"
	case "Grep":
		return "grep"
	case "Write", "Edit", "MultiEdit", "NotebookEdit":
		return "edit"
	case "Bash":
		return "shell"
	case "WebFetch":
		return "webfetch"
	case "WebSearch":
		return "websearch"
	}
	if strings.HasPrefix(name, "mcp__team__") {
		return "team_" + strings.TrimPrefix(name, "mcp__team__")
	}
	if strings.HasPrefix(name, "mcp__") {
		return strings.TrimPrefix(name, "mcp__") + "_*"
	}
	return name
}
