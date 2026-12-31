package team

import (
	"errors"
	"fmt"
	"strings"

	"hobstack/internal/mcp"
	"hobstack/internal/store"
)

// The tools stop_task, resume_task and delete_task of a root lead: what the user can do from a task's menu, done for them
// when they ask in chat. They work on any task of the project, only in a run started by the user's message.

// viaText: who did it for the user, in a history line
func viaText(name string) string {
	if name == "" {
		return ""
	}
	return " (via " + name + ")"
}

// leadTask: the lead and the task it was asked about
func (t *Team) leadTask(c mcp.Caller, ref string) (store.Agent, store.Task, error) {
	if _, fromChat := t.requestOf(c.AgentID, c.RunID); !fromChat {
		return store.Agent{}, store.Task{}, errors.New("this works only when the user asks you for it in chat")
	}
	if strings.TrimSpace(ref) == "" {
		return store.Agent{}, store.Task{}, errors.New("say which task, e.g. T-9 (list_tasks shows them)")
	}
	a, err := t.st.GetAgent(c.AgentID)
	if err != nil {
		return a, store.Task{}, errors.New("your agent no longer exists")
	}
	task, err := t.findTask(c.ProjectID, ref)
	return a, task, err
}

// LeadStopTask is the stop_task tool.
func (t *Team) LeadStopTask(c mcp.Caller, ref string) (string, error) {
	a, task, err := t.leadTask(c, ref)
	via := a.Name
	if err != nil {
		// work a linked project asked for, and now asks to stop: between the two projects, no need of the user
		own, found := t.findTask(c.ProjectID, ref)
		if found != nil {
			return "", err
		}
		project := t.askedToStop(c.AgentID, c.RunID, own)
		if project == "" {
			return "", err
		}
		if a, err = t.st.GetAgent(c.AgentID); err != nil {
			return "", err
		}
		task, via = own, a.Name+viaAsked+project
	}
	if err := t.StopTaskVia(task.ID, via); err != nil {
		var refused StopError
		if errors.As(err, &refused) {
			return "", errors.New(refused.Error() + t.openSubtasks(task))
		}
		return "", err
	}
	return fmt.Sprintf("Stopped %s. It waits in Queued and nobody works on it until the user resumes it, or asks you to (resume_task).", task.Ref()), nil
}

// openSubtasks: the work under a task that can be stopped instead of it
func (t *Team) openSubtasks(task store.Task) string {
	tree, err := t.st.TaskTree(task.ID)
	if err != nil {
		return ""
	}
	var open []string
	for _, x := range tree {
		if x.ID != task.ID && (x.Status == store.StatusInProgress || x.Status == store.StatusQueued && !x.Stopped) {
			open = append(open, x.Ref())
		}
	}
	if len(open) == 0 {
		return ""
	}
	return " Its open subtasks: " + strings.Join(open, ", ") + ". Stop those instead."
}

// LeadResumeTask is the resume_task tool.
func (t *Team) LeadResumeTask(c mcp.Caller, ref string) (string, error) {
	a, task, err := t.leadTask(c, ref)
	if err != nil {
		return "", err
	}
	// held for the user's OK: only a message that names it is one (as in TakeTask)
	if task.Held && !namesTask(t.requestText(c.AgentID), task.Number) {
		return "", fmt.Errorf("%s waits for the user's OK before anyone starts it: they press Approve on it, or tell you to start %s", task.Ref(), task.Ref())
	}
	if err := t.ResumeTaskVia(task.ID, a.Name); err != nil {
		return "", err
	}
	if p, err := t.st.GetProject(c.ProjectID); err == nil && p.Paused {
		return fmt.Sprintf("%s goes on once the user clicks Start team: the team is stopped. Tell the user.", task.Ref()), nil
	}
	return fmt.Sprintf("%s is back in the queue; its agent goes on with it.", task.Ref()), nil
}

// LeadDeleteTask is the delete_task tool. A task the lead made itself it may also delete with no word from the user: a
// plan that changed leaves tasks nobody will accept nor send back.
func (t *Team) LeadDeleteTask(c mcp.Caller, ref string) (string, error) {
	a, task, err := t.leadTask(c, ref)
	alone := false
	if err != nil {
		own, found := t.findTask(c.ProjectID, ref)
		if found != nil || own.CreatorID == nil || *own.CreatorID != c.AgentID || own.ByUser || own.Held {
			return "", err
		}
		if a, err = t.st.GetAgent(c.AgentID); err != nil {
			return "", err
		}
		task, alone = own, true
	}
	t.work.Lock()
	defer t.work.Unlock()
	n, err := t.archiveTaskLocked(task.ID, a, alone)
	if err != nil {
		return "", err
	}
	with := ""
	if n > 1 {
		with = fmt.Sprintf(" with its %d %s", n-1, plural(n-1, "subtask", "subtasks"))
	}
	return fmt.Sprintf("Deleted %s%s. Work on it stopped; files already changed stay as they are. The user can restore it from Deleted, on the board.", task.Ref(), with), nil
}
