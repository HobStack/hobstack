package team

import (
	"errors"
	"fmt"
	"log"

	"hobstack/internal/mcp"
	"hobstack/internal/remind"
	"hobstack/internal/store"
)

// SetClock lets notify_user take a time (remind.Clock, shared with the assistant).
func (t *Team) SetClock(c *remind.Clock) { t.clock = c }

// NotifyLater: notify_user with a time, or cancel = drop the lead's notices that still wait.
func (t *Team) NotifyLater(c mcp.Caller, text string, in any, at string, cancel bool) (string, error) {
	if !c.IsRoot {
		return "", errors.New("only a lead that talks to the user can notify them; report to your lead")
	}
	if t.clock == nil {
		return "", errors.New("notices at a set time are not available")
	}
	if cancel {
		n, err := t.clock.Cancel(c.AgentID, 0)
		return fmt.Sprintf("%d waiting notices cancelled.", n), err
	}
	r, err := t.clock.Add(c.AgentID, text, in, at)
	if err != nil {
		return "", err
	}
	return "Set: the user gets it on " + remind.Say(r.DueAt) + ", on their screen and as your message in this chat. You do nothing more for it.", nil
}

// Remind: a notice a lead set for this moment. The lead does not run now, so its words also go in its chat.
func (t *Team) Remind(r store.Reminder) {
	a, err := t.st.GetAgent(r.AgentID)
	if err != nil {
		return // deleted meanwhile
	}
	m := store.Message{ProjectID: a.ProjectID, AgentID: a.ID, Kind: store.KindMsg, Author: a.Name, Text: r.Text}
	if err := t.st.AddMessage(&m); err != nil {
		log.Printf("reminder: %v", err)
	} else {
		t.emit(a.ProjectID, "message", m)
	}
	if t.noticeViewing != nil && t.noticeViewing(a.ID) {
		return
	}
	if err := t.sendNotice(a.ProjectID, a.ID, r.Text); err != nil {
		log.Printf("reminder: %v", err)
	}
}
