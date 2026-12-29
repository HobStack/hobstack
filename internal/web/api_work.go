package web

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"hobstack/internal/store"
	"hobstack/internal/team"
)

// api_work.go: GET /api/work, the tasks of every project and the agents at work with no task, in one short list (the right column of Kai's page).

// workDoneFor: how long a finished task stays in the list.
const workDoneFor = 7 * 24 * time.Hour

type workProject struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
}

// workTask is a task's row: no description or result, the list can hold hundreds.
type workTask struct {
	ID        int64     `json:"id"`
	ProjectID int64     `json:"projectId"`
	Ref       string    `json:"ref"`
	Title     string    `json:"title"`
	Status    string    `json:"status"`
	Group     string    `json:"group"`          // the section: queued, in_progress, review, done
	Stage     string    `json:"stage"`          // the project's own column; "" = none
	Held      bool      `json:"held,omitempty"` // waits for the user's OK
	After     []string  `json:"after,omitempty"` // queued: starts after these tasks (T-N)
	Yours     bool      `json:"yours,omitempty"` // in review and the user decides, not a lead
	AgentName string    `json:"agentName"`
	Avatar    string    `json:"agentAvatar,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// workChat: an agent at work with no task: it answers a message the assistant
// sent for the user, or reads its team's notes. What the user writes in its chat is not listed: they see it there.
type workChat struct {
	AgentID   int64     `json:"agentId"`
	ProjectID int64     `json:"projectId"`
	AgentName string    `json:"agentName"`
	Avatar    string    `json:"agentAvatar,omitempty"`
	Text      string    `json:"text"` // the start of the message; "" = none
	Since     time.Time `json:"since"`
}

// workChats: the project's runs with no task, brainstorming left out
func workChats(pid int64, runs []team.RunInfo, agents []store.Agent) []workChat {
	var out []workChat
	for _, r := range runs {
		a, ok := store.FindAgent(agents, r.AgentID)
		if r.TaskID != 0 || r.CardID != 0 || !ok || r.Request != "" && r.Via == "" {
			continue
		}
		text := []rune(strings.Join(strings.Fields(r.Request), " "))
		if len(text) > 160 {
			text = append(text[:160], '…')
		}
		out = append(out, workChat{AgentID: a.ID, ProjectID: pid, AgentName: a.Name, Avatar: a.Avatar, Text: string(text), Since: r.Since})
	}
	return out
}

// workGroup: the section a task is shown in, "" = not shown. A task in one of the project's own columns counts as
// in progress, and so does a blocked one; in review it can still carry its column, and Review wins, as on the board
// (store.BoardColumn).
func workGroup(t store.Task, now time.Time) string {
	switch {
	case t.Status == store.StatusArchived:
		return ""
	case t.Status == store.StatusDone:
		if now.Sub(t.UpdatedAt) > workDoneFor {
			return ""
		}
		return "done"
	case t.Status == store.StatusReview:
		return "review"
	case t.StageID != nil || t.Status == store.StatusBlocked:
		return "in_progress"
	}
	return t.Status
}

func (s *Server) getWork(w http.ResponseWriter, r *http.Request) {
	projects, err := s.st.ListProjects()
	if err != nil {
		fail(w, err)
		return
	}
	now := time.Now()
	outP, outT, outC := []workProject{}, []workTask{}, []workChat{}
	for _, p := range projects {
		outP = append(outP, workProject{ID: p.ID, Name: p.Name, Avatar: p.Avatar})
		tasks, err := s.st.ListTasks(p.ID)
		if err != nil {
			fail(w, err)
			return
		}
		autonomy := p.Autonomy
		runs := s.team.ActiveRuns(p.ID)
		if len(tasks) == 0 && len(runs) == 0 {
			continue
		}
		agents, err := s.st.ListAgents(p.ID)
		if err != nil {
			fail(w, err)
			return
		}
		outC = append(outC, workChats(p.ID, runs, agents)...)
		stages, err := s.st.ListStages(p.ID)
		if err != nil {
			fail(w, err)
			return
		}
		agentName, avatar, stageName := map[int64]string{}, map[int64]string{}, map[int64]string{}
		for _, a := range agents {
			agentName[a.ID], avatar[a.ID] = a.Name, a.Avatar
		}
		for _, st := range stages {
			stageName[st.ID] = st.Name
		}
		for _, t := range tasks {
			group := workGroup(t, now)
			if group == "" {
				continue
			}
			row := workTask{ID: t.ID, ProjectID: p.ID, Ref: t.Ref(), Title: t.Title, Status: t.Status, Group: group, Held: t.Held,
				Yours: s.team.UserDecides(t, agents, autonomy),
				AgentName: agentName[t.AssigneeID], Avatar: avatar[t.AssigneeID], UpdatedAt: t.UpdatedAt}
			if len(t.After) > 0 {
				if row.After, err = s.team.StartsAfter(t); err != nil {
					fail(w, err)
					return
				}
			}
			if t.StageID != nil {
				row.Stage = stageName[*t.StageID]
			}
			outT = append(outT, row)
		}
	}
	sort.SliceStable(outT, func(i, j int) bool { return outT[i].UpdatedAt.After(outT[j].UpdatedAt) })
	writeJSON(w, http.StatusOK, map[string]any{"projects": outP, "tasks": outT, "chats": outC})
}
