package assistant

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"hobstack/internal/store"
)

// hook_card.go: a hook added or changed with do_action, in words on its card, and Undo for an added one.

var hookWhen = map[string]string{
	store.HookPreToolUse: "Before an agent uses a tool", store.HookPostToolUse: "After an agent used a tool", store.HookStop: "When an agent is about to stop",
	store.HookSessionStart: "When an agent's session starts", store.HookUserPromptSubmit: "When a message reaches an agent",
	store.HookPreCompact: "Before an agent's conversation is compacted", store.HookTaskCreated: "When a task is created",
	store.HookReportSent: "When a report is sent", store.HookSentBack: "When a task is sent back", store.HookNeedsYou: "When a task starts waiting for you",
	store.HookRunFailed: "When a run fails", store.HookBeforeMove: "Before a task moves", store.HookEnteredColumn: "When a task enters",
	store.HookGitBeforeCommit: "Before a commit", store.HookGitAfterCommit: "After a commit", store.HookGitBeforePush: "Before a push",
	store.HookGitAfterPush: "After a push", store.HookGitRemoteCommits: "When the remote gets new commits", store.HookGitNewVersion: "When a new version (tag) appears",
}

// addedHook: the body of an action that adds a hook
func addedHook(o op) (map[string]any, bool) {
	if o.Kind != opAction || !strings.HasPrefix(o.Path, "POST /api/projects/") || !strings.HasSuffix(o.Path, "/hooks") {
		return nil, false
	}
	body, ok := o.Send.(map[string]any)
	return body, ok
}

// hookLines: the hook as the card says it
func (m *Manager) hookLines(project int64, body map[string]any) []Change {
	text := func(key string) string { s, _ := body[key].(string); return s }
	column := func(key string) string {
		names := map[string]string{"": "any column", "queued": "Queued", "in_progress": "In progress", "review": "Review", "done": "Done"}
		if stages, err := m.d.DB.ListStages(project); err == nil {
			for _, s := range stages {
				names[fmt.Sprintf("stage:%d", s.ID)] = s.Name
			}
		}
		if n := names[key]; n != "" {
			return n
		}
		return key
	}
	event := text("event")
	when := hookWhen[event]
	switch {
	case when == "":
		when = event
	case event == store.HookEnteredColumn:
		when += " " + column(text("column"))
	case event == store.HookBeforeMove:
		when += " from " + column(text("from")) + " to " + column(text("to"))
	}
	if s := text("matcher"); s != "" {
		when += " (" + s + ")"
	}
	if s := text("branch"); s != "" {
		when += ", on " + s
	}
	if id := int64(toFloat(body["folderId"])); id != 0 {
		if folders, err := m.d.DB.ListFolders(project); err == nil {
			for _, f := range folders {
				if f.ID == id {
					when += ", in " + f.Name
				}
			}
		}
	}
	what := "What the agent is told"
	if text("action") == store.HookActionCommand {
		what = "The command that runs"
	}
	lines := []Change{{Label: "Name", To: text("name"), Full: true}, {Label: "When", To: when, Full: true}, {Label: what, To: text("text"), Full: true}}
	if body["enabled"] == false {
		lines = append(lines, Change{Label: "Now", To: "Off, until you turn it on", Full: true})
	}
	return lines
}

// hookAsks: why its card waits
func hookAsks(body map[string]any) string {
	if body["action"] == store.HookActionCommand {
		return "Needs your OK: from now on this command runs by itself on your computer"
	}
	return "Needs your OK: from now on the agents get this instruction by themselves"
}

// madeHook: the hook an applied card added, as long as nobody changed it.
func (m *Manager) madeHook(o op, body map[string]any) (int64, error) {
	list, err := m.d.DB.ListHooks(o.ProjectID)
	if err != nil {
		return 0, err
	}
	i := slices.IndexFunc(list, func(h store.Hook) bool {
		return h.Name == body["name"] && h.Event == body["event"] && h.Action == body["action"] && h.Text == body["text"]
	})
	if i < 0 {
		return 0, errors.New("the hook was changed or removed since; see the project's Hooks tab")
	}
	return list[i].ID, nil
}
