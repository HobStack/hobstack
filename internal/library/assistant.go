package library

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"strings"
	"time"

	"hobstack/internal/store"
)

// The assistant's own skills and MCP servers (store/assistant_library.go). Unlike a project's agents, which may use every tool
// of a server, it gets the ones that only read; one that changes something only when the user allowed it.

const (
	assistantOwner   = 0 // its "project" in Root/build and in the proxy's address
	toolsTimeout     = 30 * time.Second
	toolsMaxAge      = 24 * time.Hour // a server's tools are read again after this
	assistantWhereTo = "your settings (#/kai/settings/tools)"
)

// AssistantBuild is what a run of the assistant receives.
type AssistantBuild struct {
	Build
	Reads   []string // the permission names of the tools that only read
	Changes []string // the ones that change something, allowed by the user
	Blocked []string // every other known tool
}

var jira = regexp.MustCompile(`(?i)jira|atlassian`)

// AlwaysReadOnly: a server whose changing tools the assistant never gets, not even allowed one by one: Jira.
func AlwaysReadOnly(it store.LibraryItem) bool {
	return jira.MatchString(strings.Join(append([]string{it.Name, it.URL, it.Command}, it.Args...), " "))
}

var notInToolName = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

// permission is the name Claude Code gives a server's tool.
func permission(server, tool string) string {
	return "mcp__" + server + "__" + notInToolName.ReplaceAllString(tool, "_")
}

// sortTools splits a server's tools. Two tools whose names look the same to Claude Code are one: the stricter wins.
func (b *AssistantBuild) sortTools(it store.LibraryItem, a store.AssistantItem) {
	const reads, changes, blocked = 0, 1, 2
	kind := map[string]int{}
	var order []string
	for _, t := range a.Tools {
		k := blocked
		if t.Reads {
			k = reads
		} else if slices.Contains(a.Allowed, t.Name) && !AlwaysReadOnly(it) {
			k = changes
		}
		name := permission(it.Name, t.Name)
		if old, seen := kind[name]; !seen {
			order = append(order, name)
		} else {
			k = max(k, old)
		}
		kind[name] = k
	}
	for _, name := range order {
		switch kind[name] {
		case reads:
			b.Reads = append(b.Reads, name)
		case changes:
			b.Changes = append(b.Changes, name)
		default:
			b.Blocked = append(b.Blocked, name)
		}
	}
}

// assistantItems: the items turned on for the assistant that it can use (published skills and MCP servers), as installs
// on their newest version.
func (l *Lib) assistantItems() ([]store.LibraryInstall, map[int64]store.AssistantItem, error) {
	rows, err := l.St.AssistantLibrary()
	if err != nil {
		return nil, nil, err
	}
	var installs []store.LibraryInstall
	byItem := map[int64]store.AssistantItem{}
	for _, a := range rows {
		if !a.On {
			continue
		}
		it, err := l.St.GetLibraryItem(a.ItemID)
		if err != nil {
			return nil, nil, err
		}
		if it.Status != store.ItemPublished || it.Kind == store.KindTool {
			continue
		}
		vs, err := l.St.ListLibraryVersions(it.ID)
		if err != nil {
			return nil, nil, err
		}
		if len(vs) == 0 {
			continue
		}
		installs = append(installs, store.LibraryInstall{ItemID: it.ID, VersionID: vs[0].ID, Enabled: true})
		byItem[it.ID] = a
	}
	return installs, byItem, nil
}

func (l *Lib) assistantOwner(accountID int64, installs []store.LibraryInstall) owner {
	return owner{id: assistantOwner, installs: installs, always: map[int64]bool{},
		secrets: l.St.EffectiveAssistantSecrets,
		connected: func(itemID int64) (bool, error) {
			_, ok, err := l.St.EffectiveAssistantOAuth(itemID, accountID)
			return ok, err
		},
		missing: func(server, secret string) string {
			return fmt.Sprintf("Your server %s is off: missing key %s. The user adds it in %s.", server, secret, assistantWhereTo)
		},
		signIn: func(server string) string {
			return fmt.Sprintf("Your server %s is off: the user has to sign in to it in %s.", server, assistantWhereTo)
		},
	}
}

// BuildAssistant is Build for the assistant, whose runs use the Claude account accountID.
func (l *Lib) BuildAssistant(accountID int64) (AssistantBuild, error) {
	installs, rows, err := l.assistantItems()
	if err != nil {
		return AssistantBuild{}, err
	}
	b, err := l.build(l.assistantOwner(accountID, installs))
	out := AssistantBuild{Build: b}
	if err != nil {
		return out, err
	}
	out.Allow = nil // never a whole server
	for _, in := range installs {
		it, err := l.St.GetLibraryItem(in.ItemID)
		if err != nil {
			return out, err
		}
		if _, on := out.MCPServers[it.Name]; !on {
			continue
		}
		if len(rows[it.ID].Tools) == 0 {
			delete(out.MCPServers, it.Name)
			out.TurnLines = append(out.TurnLines, fmt.Sprintf("Your server %s is off: HobStack could not read its tools. The user can check it again in %s.", it.Name, assistantWhereTo))
			continue
		}
		out.sortTools(it, rows[it.ID])
	}
	return out, nil
}

// ReadAssistantTools asks one of the assistant's servers what it offers and saves it. The returned error is for the user.
func (l *Lib) ReadAssistantTools(itemID, accountID int64) error {
	it, err := l.St.GetLibraryItem(itemID)
	if err != nil {
		return err
	}
	if it.Kind != store.KindMCP {
		return nil
	}
	tools, err := l.assistantTools(it, accountID)
	if err != nil {
		msg := err.Error()
		if secrets, serr := l.St.EffectiveAssistantSecrets(itemID); serr == nil {
			for _, v := range secrets { // a server may repeat a key in its error
				if v != "" {
					msg = strings.ReplaceAll(msg, v, "<hidden>")
				}
			}
		}
		if r := []rune(msg); len(r) > 300 {
			msg = string(r[:300]) + "..."
		}
		if serr := l.St.SetAssistantTools(itemID, nil, msg); serr != nil {
			return serr
		}
		return errors.New(msg)
	}
	return l.St.SetAssistantTools(itemID, tools, "")
}

func (l *Lib) assistantTools(it store.LibraryItem, accountID int64) ([]store.AssistantTool, error) {
	vs, err := l.St.ListLibraryVersions(it.ID)
	if err != nil {
		return nil, err
	}
	if len(vs) == 0 {
		return nil, errors.New("it has no published version")
	}
	srv, off, err := l.server(l.assistantOwner(accountID, nil), it, vs[0].Dir)
	if err != nil {
		return nil, err
	}
	switch off {
	case offSecret:
		return nil, errors.New("it needs its keys first")
	case offSignIn:
		return nil, errors.New("sign in to it first")
	}
	ctx, cancel := context.WithTimeout(context.Background(), toolsTimeout)
	defer cancel()
	if u, ok := srv["url"].(string); ok {
		headers, _ := srv["headers"].(map[string]string)
		return listRemoteTools(ctx, u, headers)
	}
	return listLocalTools(ctx, vs[0].Dir, srv["command"].(string), srv["args"].([]string), srv["env"].(map[string]string))
}

// RefreshAssistantTools reads again the tools of the servers not read for a day, so that a tool which began to change
// things is not taken for one that reads. Called in the background when a run starts.
func (l *Lib) RefreshAssistantTools(accountID int64, now time.Time) {
	if !l.refreshing.TryLock() {
		return
	}
	defer l.refreshing.Unlock()
	installs, rows, err := l.assistantItems()
	if err != nil {
		log.Printf("library: the assistant's servers: %v", err)
		return
	}
	for _, in := range installs {
		if at := rows[in.ItemID].CheckedAt; at != nil && now.Sub(*at) < toolsMaxAge {
			continue
		}
		if err := l.ReadAssistantTools(in.ItemID, accountID); err != nil {
			log.Printf("library: the tools of the assistant's server %d: %v", in.ItemID, err)
		}
	}
}
