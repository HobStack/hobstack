package team

import (
	"errors"
	"log"
	"strings"

	"hobstack/internal/mcp"
	"hobstack/internal/store"
)

// maxNotice: one short sentence, it has to fit beside the desktop icon.
const maxNotice = 140

// SetNoticeHooks connects notify_user to the pages: viewing = the user has the agent's chat before their eyes, sent = a
// notice was saved (web shows it on the system when nothing else on screen would).
func (t *Team) SetNoticeHooks(viewing func(agentID int64) bool, sent func(store.Notice)) {
	t.noticeViewing, t.noticeSent = viewing, sent
}

// NotifyUser (MCP notify_user, root leads): what the user asked to be told. It stays on the lead, in the sidebar and
// beside the desktop icon, until the user opens the lead's chat.
func (t *Team) NotifyUser(c mcp.Caller, text string) (string, error) {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return "", errors.New("text: one short sentence with the news")
	}
	if n := len([]rune(text)); n > maxNotice {
		return "", errors.New("text is too long: one short sentence, at most 140 characters; the details go in your chat message")
	}
	if !c.IsRoot {
		return "", errors.New("only a lead that talks to the user can notify them; report to your lead")
	}
	t.mu.Lock()
	if ar, ok := t.active[c.AgentID]; ok && ar.runID == c.RunID {
		ar.told = text
		t.active[c.AgentID] = ar
	}
	t.mu.Unlock()
	if t.noticeViewing != nil && t.noticeViewing(c.AgentID) {
		return "The user is reading this chat right now: your message here is enough.", nil
	}
	if err := t.sendNotice(c.ProjectID, c.AgentID, text); err != nil {
		return "", err
	}
	return "The user sees it now, on their screen and on you in the sidebar, until they open this chat. Still write the details as your message here.", nil
}

// sendNotice saves the agent's notice and lets everyone show it.
func (t *Team) sendNotice(projectID, agentID int64, text string) error {
	if err := t.st.SetNotice(agentID, text); err != nil {
		return err
	}
	t.noticesChanged(projectID)
	if t.noticeSent != nil {
		list, err := t.st.ListNotices(projectID)
		if err != nil {
			log.Printf("notify_user: %v", err)
		}
		for _, n := range list {
			if n.AgentID == agentID {
				t.noticeSent(n)
			}
		}
	}
	return nil
}

// SeeNotice: the user has the agent's chat before their eyes.
func (t *Team) SeeNotice(agentID int64) {
	seen, err := t.st.SeeNotice(agentID)
	if err != nil {
		log.Printf("notice seen: %v", err)
	}
	if !seen {
		return
	}
	if a, err := t.st.GetAgent(agentID); err == nil {
		t.noticesChanged(a.ProjectID)
	}
}

// noticesChanged tells the project's lists ("projects") and the desktop icon's page ("notices").
func (t *Team) noticesChanged(projectID int64) {
	t.emit(projectID, "notice", map[string]int64{"projectId": projectID})
	if t.hub != nil {
		t.hub.PublishApp("notices", map[string]int64{"projectId": projectID})
	}
}
