package team

import (
	"fmt"
	"slices"
	"strings"

	"hobstack/internal/store"
)

// maxAfter: how many tasks one task can wait for
const maxAfter = 5

// openAfter: the tasks this one still waits for before it starts (create_task's after). tasks = the project's list,
// without the deleted ones: a deleted task holds nothing back.
func openAfter(task store.Task, tasks []store.Task) []store.Task {
	var out []store.Task
	for _, x := range tasks {
		if x.Status != store.StatusDone && slices.Contains(task.After, x.ID) {
			out = append(out, x)
		}
	}
	return out
}

func taskRefs(tasks []store.Task) []string {
	out := make([]string, len(tasks))
	for i, x := range tasks {
		out[i] = x.Ref()
	}
	return out
}

// StartsAfter: the refs of the tasks a queued task still waits for; empty = it can start.
func (t *Team) StartsAfter(task store.Task) ([]string, error) {
	if task.Status != store.StatusQueued || len(task.After) == 0 {
		return []string{}, nil
	}
	tasks, err := t.st.ListTasks(task.ProjectID)
	if err != nil {
		return nil, err
	}
	return taskRefs(openAfter(task, tasks)), nil
}

// afterFor reads create_task's after. A task that (directly or through others) waits for the new task's own parent is
// refused: the parent waits for its subtasks, so none of them would ever start.
func (t *Team) afterFor(projectID int64, refs []string, parentID *int64) ([]int64, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	if len(refs) > maxAfter {
		return nil, fmt.Errorf("after takes at most %d tasks", maxAfter)
	}
	tasks, err := t.st.ListTasks(projectID)
	if err != nil {
		return nil, err
	}
	byID := map[int64]store.Task{}
	for _, x := range tasks {
		byID[x.ID] = x
	}
	above := map[int64]bool{} // the parent and its own parents: they wait for the new task
	for id := parentID; id != nil && !above[*id]; id = byID[*id].ParentTaskID {
		above[*id] = true
	}
	seen := map[int64]bool{}
	var stuck func(id int64) bool
	stuck = func(id int64) bool {
		x, ok := byID[id]
		if !ok || seen[id] || x.Status == store.StatusDone {
			return false
		}
		if above[id] {
			return true
		}
		seen[id] = true
		if slices.ContainsFunc(x.After, stuck) {
			return true
		}
		return slices.ContainsFunc(tasks, func(sub store.Task) bool {
			return sub.ParentTaskID != nil && *sub.ParentTaskID == id && stuck(sub.ID)
		})
	}
	var ids []int64
	for _, ref := range refs {
		x, err := t.findTask(projectID, ref)
		if err != nil {
			return nil, fmt.Errorf("after: %w", err)
		}
		if stuck(x.ID) {
			return nil, fmt.Errorf("after: %s waits for the task you are splitting, so this one would never start", x.Ref())
		}
		if !slices.Contains(ids, x.ID) {
			ids = append(ids, x.ID)
		}
	}
	return ids, nil
}

// afterLines: what the tasks this one waited for delivered, for its turn ("T-5 Title: the outcome").
func afterLines(task store.Task, tasks []store.Task) []string {
	var out []string
	for _, x := range tasks {
		if x.Status != store.StatusDone || !slices.Contains(task.After, x.ID) {
			continue
		}
		line := x.Ref() + " " + x.Title
		if o := strings.TrimSpace(x.Outcome); o != "" {
			line += ": " + o
		}
		out = append(out, line)
	}
	return out
}

// startNow: the user lets a task start without the ones it waits for. Called with t.work held.
func (t *Team) startNow(task store.Task, waits []string, via string) error {
	task.After = nil
	if err := t.saveTask(&task); err != nil {
		return err
	}
	t.taskEvent(task, "resumed", actorUser, "You let it start without waiting for "+strings.Join(waits, ", ")+viaText(via))
	t.emit(task.ProjectID, "task", task)
	t.Kick(task.ProjectID)
	return nil
}
