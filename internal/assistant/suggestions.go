package assistant

// suggestions.go: the open suggestions and questions stand in the work column, not in the chat. The user can talk about one
// (Reply); the run that does an accepted one leaves in the chat only its summary (store.AssistantMessage.About).

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"hobstack/internal/store"
)

// Suggestions: the cards that wait for the user, newest first; without those of a project deleted since.
func (m *Manager) Suggestions() []BatchView {
	out := []BatchView{}
	list, _ := m.d.DB.OpenSuggestions()
	for _, b := range list {
		var ops []op
		if json.Unmarshal([]byte(b.Ops), &ops) == nil && !projectGone(b, ops) {
			out = append(out, m.View(b))
		}
	}
	return out
}

func isSuggestion(b store.AssistantBatch) bool {
	return b.Tool == "suggest_idea" || b.Tool == "ask_question"
}

// SendAbout is Send for a reply to a suggestion (its card's id; 0 = an ordinary message).
func (m *Manager) SendAbout(text string, page Page, about int64, files ...store.AssistantFile) (store.AssistantMessage, error) {
	if about != 0 {
		if b, err := m.d.DB.GetAssistantBatch(about); err != nil || !isSuggestion(b) {
			return store.AssistantMessage{}, errors.New("the suggestion you reply to is gone")
		}
	}
	return m.send(text, page, about, files)
}

// aboutText: the suggestions the messages reply to, for the turn: they were often made in another run.
func (m *Manager) aboutText(msgs []store.AssistantMessage) string {
	var out strings.Builder
	seen := map[int64]bool{}
	for _, msg := range msgs {
		if msg.Role != "user" || msg.About == 0 || seen[msg.About] {
			continue
		}
		seen[msg.About] = true
		b, err := m.d.DB.GetAssistantBatch(msg.About)
		if err != nil {
			continue
		}
		v := m.View(b)
		what, state := "suggestion", map[string]string{store.BatchProposed: "it waits for their decision", store.BatchApplied: "they said yes", store.BatchDropped: "they put it aside"}[b.Status]
		if b.Tool == "ask_question" {
			what = "question"
		}
		fmt.Fprintf(&out, "\n\nWith %q the user replies to your %s #%d (%s): %s", cut(msg.Text, 60), what, b.ID, state, m.cardName(b))
		for _, c := range v.Changes {
			fmt.Fprintf(&out, "\n- %s: %s", c.Label, c.To)
		}
		if b.Then != "" {
			out.WriteString("\n- What you would do: " + b.Then)
		}
		if b.Status == store.BatchProposed {
			out.WriteString("\nTalk about it; it stays open. When they decide here in words, use decide_suggestion.")
		}
	}
	return out.String()
}

// splitPending: what the next run takes. An accepted suggestion is done in a run of its own, so its steps, which the chat
// does not show, never mix with an answer to the user.
func splitPending(list []store.AssistantMessage) (now, later []store.AssistantMessage) {
	for i, msg := range list {
		if msg.Role == "event" && msg.About != 0 {
			i = max(i, 1)
			return list[:i:i], list[i:]
		}
	}
	return list, nil
}

// aboutOf: the accepted suggestion the current run does; 0 = none
func (m *Manager) aboutOf(runID string) int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cur == nil || m.cur.id != runID {
		return 0
	}
	return m.cur.about
}

const summaryRule = "\n\nThe user sees none of your steps, only your last message. Make it a short summary in their language: what changed and where, " +
	"one line for each project, then in one line what still waits for their Apply, if anything does. No introduction, no reasons, nothing they already read on the card."

// decideSuggestion is the decide_suggestion tool: the user decided in words, while talking about it.
func (m *Manager) decideSuggestion(r *run, args map[string]any) (string, error) {
	if r.woken {
		return "", errors.New("nobody wrote to you now: the user decides")
	}
	id := int64(toFloat(args["suggestion"]))
	b, err := m.d.DB.GetAssistantBatch(id)
	if err != nil || !isSuggestion(b) {
		return "", fmt.Errorf("no suggestion #%d", id)
	}
	if b.Status != store.BatchProposed {
		return "", ErrBatchState
	}
	switch argString(args, "decision") {
	case "yes":
		if b.Tool == "ask_question" {
			return "", errors.New("a question is answered, not accepted: keep the answer with remember_fact, then decide \"later\"")
		}
		if _, err := m.applyBatch(id, false, nil); err != nil {
			return "", err
		}
		m.mu.Lock()
		r.about = id
		m.mu.Unlock()
		return "They said yes. Do it now, the way you agreed in the conversation. The card said: " + b.Then + summaryRule, nil
	case "later":
		_, err = m.Drop(id)
	case "never":
		_, err = m.Never(id)
	default:
		return "", errors.New("decision: yes, later or never")
	}
	if err != nil {
		return "", err
	}
	return "Done: it is off their list.", nil
}
