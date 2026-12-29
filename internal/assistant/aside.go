package assistant

// aside.go: what the assistant does while it works (Status.Doing) and what it says before it looks something up ("Let me look at Probe's board."). A run's outcome holds only
// the last text, so the ones written on the way are read from its stream and shown at once, as a person would answer in a chat.

import (
	"encoding/json"
	"strings"

	"hobstack/internal/runner"
	"hobstack/internal/store"
)

const maxAsides = 4 // per run: an answer, not a log

// listen follows the run's stream until it ends
func (m *Manager) listen(r *run, live *runner.Run) {
	past, ch, _ := live.Subscribe()
	for _, line := range past {
		m.heard(r, line)
	}
	if ch == nil {
		return
	}
	for line := range ch {
		m.heard(r, line)
	}
}

// heard: one line of the run's stream. A text followed by a tool call was an aside; the one nothing follows is the answer,
// which finish saves.
func (m *Manager) heard(r *run, line []byte) {
	var ev struct {
		Type    string `json:"type"`
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &ev) != nil || ev.Type != "assistant" {
		return
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
		Doing
	}
	if json.Unmarshal(ev.Message.Content, &blocks) != nil {
		return
	}
	for _, b := range blocks {
		if b.Type == "text" {
			r.said = strings.TrimSpace(r.said + "\n\n" + b.Text)
		}
		if b.Type == "tool_use" {
			m.mu.Lock()
			now := m.cur == r && !r.finishing
			if now {
				r.doing = &b.Doing
			}
			m.mu.Unlock()
			if now {
				m.publish("status", m.Status())
			}
		}
		if b.Type != "tool_use" || r.said == "" {
			continue
		}
		text, _ := takeBubbles(r.said)
		r.said = ""
		if text == "" {
			continue
		}
		m.mu.Lock()
		show := m.cur == r && !r.finishing && !r.woken && r.asides < maxAsides
		if show {
			r.asides++
		}
		m.mu.Unlock()
		if !show {
			continue
		}
		row := store.AssistantMessage{Role: "aside", Text: text, RunID: r.id}
		if m.d.DB.AddAssistantMessage(&row) == nil {
			m.publish("message", row)
		}
	}
}
