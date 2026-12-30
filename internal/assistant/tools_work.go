package assistant

// tools_work.go: get_task and get_agent_chat, so the assistant reports on work from what happened, not from guesses.

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"hobstack/internal/store"
)

const (
	taskTextMax   = 3000 // a task's description or result in get_task
	taskEventsMax = 10
	taskTalkMax   = 6 // reports, comments, feedback and answers, in full up to talkTextMax
	talkTextMax   = 1500
	chatMessages  = 20
	chatTextMax   = 900
)

// Read runs one of the read tools of this file.
func (m *Manager) Read(tool string, args map[string]any) (string, error) {
	p, err := m.findProject(args["project"])
	if err != nil {
		return "", err
	}
	if tool == "get_agent_chat" {
		return m.agentChat(p, argString(args, "agent"))
	}
	t, err := m.findTask(p, args["task"])
	if err != nil {
		return "", err
	}
	return m.task(p, t)
}

func localTime(t time.Time) string { return t.Local().Format(time.RFC3339) }

func (m *Manager) task(p store.Project, t store.Task) (string, error) {
	raw, err := m.api("GET", fmt.Sprintf("/api/tasks/%d", t.ID), nil)
	if err != nil {
		return "", err
	}
	var v struct {
		StatusLine struct {
			Text string `json:"text"`
		} `json:"statusLine"`
		Task      store.Task        `json:"task"`
		Events    []store.TaskEvent `json:"events"`
		Assignee  string            `json:"assignee"`
		Stage     string            `json:"stage"`
		Working   string            `json:"working"`
		Todos     []store.Todo      `json:"todos"`
		Decisions []store.Decision  `json:"decisions"`
	}
	var talk struct {
		Conversation []struct {
			At   time.Time `json:"at"`
			Kind string    `json:"kind"`
			From string    `json:"from"`
			Text string    `json:"text"`
		} `json:"conversation"`
	}
	if err := errors.Join(json.Unmarshal(raw, &v), json.Unmarshal(raw, &talk)); err != nil {
		return "", err
	}
	if n := len(v.Events) - taskEventsMax; n > 0 {
		v.Events = v.Events[n:]
	}
	events := []string{}
	for _, e := range v.Events {
		events = append(events, localTime(e.At)+" "+e.Actor+": "+cut(e.Text, textMax))
	}
	if n := len(talk.Conversation) - taskTalkMax; n > 0 {
		talk.Conversation = talk.Conversation[n:]
	}
	said := []string{}
	for _, c := range talk.Conversation {
		said = append(said, strings.TrimSpace(localTime(c.At)+" "+c.From+" "+c.Kind)+": "+cut(c.Text, talkTextMax))
	}
	open, err := m.d.DB.ListOpenQuestions(p.ID)
	if err != nil {
		return "", err
	}
	type question struct {
		ID      int64    `json:"id"`
		Text    string   `json:"text"`
		Options []string `json:"options"`
	}
	questions := []question{}
	for _, q := range open {
		if q.TaskID != nil && *q.TaskID == t.ID {
			questions = append(questions, question{q.ID, cut(q.Text, 1000), q.Options})
		}
	}
	steps := []string{} // left for the user, not done yet
	for _, x := range v.Todos {
		if x.DoneAt == nil {
			steps = append(steps, cut(x.Text, textMax))
		}
	}
	choices := []string{}
	for _, d := range v.Decisions {
		if d.AnsweredAt == nil {
			choices = append(choices, cut(d.Question, textMax)+" ("+strings.Join(d.Options, " / ")+")")
		}
	}
	t = v.Task
	return asJSON(map[string]any{
		"id": t.ID, "ref": t.Ref(), "title": t.Title, "status": t.Status, "stopped": t.Stopped, "waitsForUserOK": t.Held, "statusLine": v.StatusLine.Text,
		"column": v.Stage, "assignee": v.Assignee, "workingNow": v.Working, "sentBack": t.SendBacks,
		"goal": t.Goal, "doneWhen": t.DoneWhen, "doneMet": t.DoneMet, "description": cut(t.Description, taskTextMax),
		"outcome": t.Outcome, "verified": t.Verified, "notDone": t.NotDone, "result": cut(t.Result, taskTextMax),
		"feedback": cut(t.Feedback, 1000), "lastEvents": events, "conversation": said, "openQuestions": questions,
		"stepsLeftForUser": steps, "choicesForUser": choices, "updatedAt": localTime(t.UpdatedAt),
	})
}

func (m *Manager) agentChat(p store.Project, name string) (string, error) {
	agents, err := m.d.DB.ListAgents(p.ID)
	if err != nil {
		return "", err
	}
	a, ok := agentNamed(agents, name)
	if !ok {
		return "", fmt.Errorf("no agent named %q in %s; agents: %s", name, p.Name, agentNames(agents))
	}
	list, _, err := m.d.DB.ListChat(a.ID)
	if err != nil {
		return "", err
	}
	type line struct {
		At        string `json:"at"`
		Author    string `json:"author"` // user, the agent's name, or HobStack for a short event row
		Text      string `json:"text"`
		Delivered bool   `json:"delivered"` // false = the agent has not read it yet
	}
	out := []line{}
	for _, x := range list {
		if x.Reply && (x.TaskID != nil || x.RequestID != nil) {
			continue // it belongs to a task's conversation, the chat does not show it either
		}
		author, max := x.Author, chatTextMax
		if x.Kind == store.KindEvent {
			author, max = "HobStack", textMax
		} else if x.Via != "" {
			author += " (via " + x.Via + ")"
		}
		out = append(out, line{localTime(x.CreatedAt), author, cut(x.Text, max), x.Delivered})
	}
	if n := len(out) - chatMessages; n > 0 {
		out = out[n:]
	}
	return asJSON(map[string]any{"project": p.Name, "agent": a.Name, "teamStopped": p.Paused, "messages": out})
}
