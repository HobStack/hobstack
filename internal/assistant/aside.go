package assistant

// aside.go: what the assistant does while it works (Status.Doing) and what it says before it looks something up ("Let me look at Probe's board."). A run's outcome holds only
// the last text, so the ones written on the way are read from its stream and shown at once, as a person would answer in a chat.

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"hobstack/internal/replies"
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
		Type  string         `json:"type"`
		Text  string         `json:"text"`
		Name  string         `json:"name"`
		Input map[string]any `json:"input"`
	}
	if json.Unmarshal(ev.Message.Content, &blocks) != nil {
		return
	}
	for _, b := range blocks {
		if b.Type == "text" {
			r.said = strings.TrimSpace(r.said + "\n\n" + b.Text)
		}
		if b.Type == "tool_use" {
			d := m.doingOf(b.Name, b.Input)
			m.mu.Lock()
			now := m.cur == r && !r.finishing
			if now {
				r.doing = d
			}
			m.mu.Unlock()
			if now {
				m.publish("status", m.Status())
			}
		}
		if b.Type != "tool_use" || r.said == "" {
			continue
		}
		text, _ := replies.Take(r.said)
		text, _ = takeBubbles(text)
		r.said = ""
		if text == "" {
			continue
		}
		m.mu.Lock()
		show := m.cur == r && !r.finishing && !r.woken && r.about == 0 && r.asides < maxAsides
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

var aboutPath = regexp.MustCompile(`^/api/(projects|agents|tasks)/(\d+)`)

// doingOf: a tool call as the pages tell it, with the name of what it is about when it can be told
func (m *Manager) doingOf(name string, in map[string]any) *Doing {
	d := &Doing{Name: name}
	d.Input.URL, _ = in["url"].(string)
	d.Input.File, _ = in["file_path"].(string)
	db := m.d.DB
	if at := aboutPath.FindStringSubmatch(argString(in, "path")); at != nil {
		id, _ := strconv.ParseInt(at[2], 10, 64)
		switch at[1] {
		case "projects":
			if p, err := db.GetProject(id); err == nil {
				d.About = p.Name
			}
		case "agents":
			if a, err := db.GetAgent(id); err == nil {
				d.About = a.Name
			}
		case "tasks":
			if t, err := db.GetTask(id); err == nil {
				d.About = t.Ref() + " " + t.Title
			}
		}
		return d
	}
	if argString(in, "machine") != "" { // the ids and the names are that computer's
		d.About = argString(in, "agent")
		return d
	}
	if d.About = argString(in, "agent"); d.About != "" {
		return d
	}
	p, err := m.findProject(in["project"])
	if err != nil {
		return d
	}
	d.About = p.Name
	if in["task"] != nil {
		d.About = "" // of a task, not of its whole project
		if t, err := m.findTask(p, in["task"]); err == nil {
			d.About = t.Ref() + " " + t.Title
		}
	}
	return d
}
