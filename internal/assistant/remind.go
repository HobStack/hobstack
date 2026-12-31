package assistant

import (
	"errors"
	"fmt"
	"log"

	"hobstack/internal/remind"
	"hobstack/internal/store"
)

// SetClock gives the assistant remind_user and cancel_reminder (remind.Clock, shared with the leads).
func (m *Manager) SetClock(c *remind.Clock) { m.clock = c }

func (m *Manager) remindUser(args map[string]any) (string, error) {
	if m.clock == nil {
		return "", errors.New("reminders are not available")
	}
	r, err := m.clock.Add(0, argString(args, "text"), args["in_seconds"], argString(args, "at"))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Set (reminder %d): the user gets it on %s, on their screen and as your message here. Confirm it in a few words; do not repeat it when it comes.",
		r.ID, remind.Say(r.DueAt)), nil
}

func (m *Manager) cancelReminder(args map[string]any) (string, error) {
	if m.clock == nil {
		return "", errors.New("reminders are not available")
	}
	id := int64(toFloat(args["reminder"]))
	if id <= 0 {
		return "", errors.New("reminder: its id, from remind_user or get_overview")
	}
	n, err := m.clock.Cancel(0, id)
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", fmt.Errorf("no reminder with id %d is waiting (get_overview lists them)", id)
	}
	return "Cancelled.", nil
}

// Remind: a reminder of its own came due. It is a message in its chat, and what the bubble says (store.AssistantNudge).
func (m *Manager) Remind(text string) {
	row := store.AssistantMessage{Role: "assistant", Text: text, RunID: store.ReminderRun}
	if err := m.d.DB.AddAssistantMessage(&row); err != nil {
		log.Printf("assistant: reminder: %v", err)
		return
	}
	m.mu.Lock()
	m.notes = append(m.notes, "Your reminder came due and the user got it: "+text)
	m.mu.Unlock()
	m.publish("message", row)
	m.publish("status", m.Status())
}
