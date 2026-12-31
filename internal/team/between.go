package team

import (
	"log"

	"hobstack/internal/store"
)

// between.go: what a linked project asked (a question, a piece of work) stays between the two projects: the root lead
// answers with reply_to_project / report_done, and the final text of such a run is kept with the request, not put in the
// chat with the user nor counted as unread.

// betweenProjects: whom a run works for, when it works only for a linked project; the zero value = for the user, as usual.
type betweenProjects struct {
	project   string // the project that asked
	projectID int64
	taskID    int64 // its work request's task here, or
	requestID int64 // its question
}

// line goes at the end of such a run's turn.
func (b betweenProjects) line() string {
	return "This is for the project " + b.project + " and stays between the two projects: the user does not see your final text. " +
		"If you found something the user must decide or do, ask with mcp__team__ask_user or tell them with mcp__team__notify_user; otherwise do not report to the user. After notify_user your final text is shown in the chat with the user: write there what they need to know and do."
}

// stays: the run's final text is not for the user. Once the lead has called them (notify_user), it is: the sign they see
// opens this chat, which must say what it was about.
func (ar activeRun) stays() bool { return ar.between.project != "" && ar.told == "" }

// askedToStop: the linked project the agent's run works for, when the task is work which that same project asked for ("" = no).
func (t *Team) askedToStop(agentID int64, runID string, task store.Task) string {
	t.mu.Lock()
	ar, ok := t.active[agentID]
	t.mu.Unlock()
	if !ok || ar.runID != runID || ar.between.project == "" || t.requestedBy(task).projectID != ar.between.projectID {
		return ""
	}
	return ar.between.project
}

// betweenOf: only for root leads (the others do not talk to the user). task is the run's task (nil = a run with no task), notes what it delivers. A message the user wrote in chat
// makes the run the user's too.
func (t *Team) betweenOf(a store.Agent, task *store.Task, notes []store.Message) betweenProjects {
	if a.ParentID != nil {
		return betweenProjects{}
	}
	for _, n := range notes {
		if n.Author == store.AuthorUser && !n.Reply {
			return betweenProjects{}
		}
	}
	if task != nil {
		return t.requestedBy(*task)
	}
	var out betweenProjects
	for _, n := range notes {
		var b betweenProjects
		switch {
		case n.RequestID != nil:
			r, err := t.st.GetProjectRequest(*n.RequestID)
			if err != nil {
				return betweenProjects{} // shown rather than lost
			}
			b = betweenProjects{project: t.projectName(r.FromProject), projectID: r.FromProject, requestID: r.ID}
		case n.TaskID != nil:
			about, err := t.st.GetTask(*n.TaskID)
			if err != nil {
				return betweenProjects{}
			}
			b = t.requestedBy(about)
		}
		if b.project == "" {
			return betweenProjects{} // news of the project's own work
		}
		if out.project == "" || out.taskID == 0 && b.taskID != 0 {
			out = b
		}
	}
	return out
}

// requestedBy: the linked project that asked for the task, or for the one it is a part of.
func (t *Team) requestedBy(task store.Task) betweenProjects {
	for range 20 { // deep enough for any split; never a loop
		if task.RequestID != nil {
			r, err := t.st.GetProjectRequest(*task.RequestID)
			if err != nil {
				log.Printf("%s: its request: %v", task.Ref(), err)
				return betweenProjects{}
			}
			return betweenProjects{project: t.projectName(r.FromProject), projectID: r.FromProject, taskID: task.ID}
		}
		if task.ParentTaskID == nil {
			break
		}
		parent, err := t.st.GetTask(*task.ParentTaskID)
		if err != nil {
			break
		}
		task = parent
	}
	return betweenProjects{}
}

// ActiveBetween: the linked project the agent's active run with no task works for ("" = none): the chat shows only a
// short line for it, not the run's live text.
func (t *Team) ActiveBetween(agentID int64) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if ar, ok := t.active[agentID]; ok && ar.taskID == 0 && ar.stays() {
		return ar.between.project
	}
	return ""
}
