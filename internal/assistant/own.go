package assistant

import (
	"log"
	"slices"
	"strings"

	"hobstack/internal/appprefs"
	"hobstack/internal/library"
	"hobstack/internal/prompt"
	"hobstack/internal/store"
)

// own.go: the skills and MCP servers that are the assistant's (library.BuildAssistant), as a run gets them.

type ownThings struct {
	allow, deny []string
	config      string // the file for --mcp-config, "" = none (it holds keys: removed when the run ends)
	plugin      string // --plugin-dir, "" = no skills
	turn        string // what the run's turn says about them
	asked       string // the skills the user called with "/", said after the messages
}

// ownThings prepares them for a run. A look gets none (it has read a lot of what the user wrote); a run nobody asked for only
// reads. Something that fails leaves the run without them.
func (m *Manager) ownThings(r *run, p appprefs.Assistant) ownThings {
	if m.d.Library == nil || r.look {
		return ownThings{}
	}
	go m.d.Library.RefreshAssistantTools(p.AccountID, m.now())
	b, err := m.d.Library.BuildAssistant(p.AccountID)
	if err != nil {
		log.Printf("assistant: its skills and servers: %v", err)
		return ownThings{}
	}
	var x ownThings
	var lines []string
	if len(b.MCPServers) > 0 {
		path, err := m.d.Library.WriteMCPConfig(r.id, prompt.MCPConfig(m.d.BaseURL+"/mcp/"+r.token, b.MCPServers))
		if err != nil {
			log.Printf("assistant: its servers: %v", err)
		} else {
			x.config = path
			x.allow, x.deny = append(x.allow, b.Reads...), append(x.deny, b.Blocked...)
			if r.woken {
				x.deny = append(x.deny, b.Changes...)
			} else {
				x.allow = append(x.allow, b.Changes...)
			}
			names := make([]string, 0, len(b.MCPServers))
			for name := range b.MCPServers {
				names = append(names, name)
			}
			slices.Sort(names)
			lines = append(lines, "Your own MCP servers: "+strings.Join(names, ", ")+".")
		}
	}
	if b.PluginDir != "" && m.d.HookExe != "" {
		x.plugin = b.PluginDir
		x.allow = append(x.allow, prompt.ReadRule(b.PluginDir)) // the files a skill comes with
		if names := library.RequestedSkills(userTexts(r.msgs), b.Skills); len(names) > 0 && !r.woken {
			x.asked = "\n\n" + library.RequestedLine(names)
		}
	}
	lines = append(lines, b.TurnLines...)
	x.turn = strings.Join(lines, "\n")
	return x
}

func userTexts(msgs []store.AssistantMessage) []string {
	var out []string
	for _, x := range msgs {
		if x.Role == "user" {
			out = append(out, x.Text)
		}
	}
	return out
}
