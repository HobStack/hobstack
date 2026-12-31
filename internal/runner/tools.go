package runner

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// What Grok and Codex have in common: a folder of its own for each agent, a configuration in TOML and HobStack's guard.

// GuardPrefix starts every refusal of HobStack's guard (internal/toolguard), so the refusals are recognized in the output.
const GuardPrefix = "HobStack: "

// ToolRules is the file the guard reads: the run's permissions, as in Spec.
type ToolRules struct {
	Allow []string `json:"allow"`
	Deny  []string `json:"deny"`
	Calls string   `json:"calls,omitempty"` // Codex: where the guard writes the calls its output does not show (CodexCall)
}

// toolSetup: what the manager needs to start a tool.
type toolSetup struct {
	home string // the user's home (the sign-in is in ~/.grok, ~/.codex)
	dir  string // each agent's own folder is under it
	exe  string // the hobstack binary, called back as the guard
}

// ToolModel: a model of the user's account; Name goes on the command line.
type ToolModel struct{ Name, Label string }

// RemoveToolHomes deletes the folders of Grok's or Codex's runs in dir that nothing continues: of agents that no longer exist and of
// HobStack's own short runs (the wizard, drafts, the map...). The assistant's stays, its session goes on; so do
// the accounts' sign-ins.
// Call it at startup, before any run.
func RemoveToolHomes(dir string, exists func(agentID int64) bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return // nothing ran on it yet
	}
	for _, e := range entries {
		kind, num, _ := strings.Cut(e.Name(), "-")
		switch kind {
		case "agent":
			if id, err := strconv.ParseInt(num, 10, 64); err != nil || exists(id) {
				continue
			}
		case "setup", "draft", "moderator", "map", "notes":
		default:
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			log.Printf("removing old run data: %v", err)
		}
	}
}

// writePrivate writes a 0600 file, whatever the mode of the one it replaces.
func writePrivate(path string, data []byte) error {
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

// mcpServer: a server of Spec.MCPServers, which come as Claude Code's configuration (maps of any kind).
type mcpServer struct {
	name    string
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
}

func mcpServers(servers map[string]any) ([]mcpServer, error) {
	out := make([]mcpServer, 0, len(servers))
	for name, v := range servers {
		s := mcpServer{name: name}
		raw, err := json.Marshal(v)
		if err == nil {
			err = json.Unmarshal(raw, &s)
		}
		if err != nil || (s.URL == "") == (s.Command == "") {
			return nil, fmt.Errorf("the MCP server %s cannot be used", name)
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out, nil
}

func writeTable(b *strings.Builder, key string, m map[string]string) {
	if len(m) == 0 {
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		keys[i] = tomlString(k) + " = " + tomlString(m[k])
	}
	b.WriteString(key + " = { " + strings.Join(keys, ", ") + " }\n")
}

// tomlString: a TOML basic string. JSON's escapes are valid in it, except that TOML also wants DEL escaped.
func tomlString(s string) string {
	b, _ := json.Marshal(s)
	return strings.ReplaceAll(string(b), "\x7f", `\u007f`)
}

func tomlList(items []string) string {
	out := make([]string, len(items))
	for i, s := range items {
		out[i] = tomlString(s)
	}
	return "[" + strings.Join(out, ", ") + "]"
}
