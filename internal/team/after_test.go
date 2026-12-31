package team

import (
	"strings"
	"testing"

	"hobstack/internal/mcp"
	"hobstack/internal/store"
)

func brief(after ...string) mcp.TaskBrief {
	return mcp.TaskBrief{Goal: "g", DoneWhen: []string{"d"}, After: after}
}

// createAfter: the lead gives rook and vera a task each, vera's after rook's
func createAfter(t *testing.T, f *fixture) (first, second store.Task) {
	t.Helper()
	if _, err := f.tm.CreateTask(f.leadCaller(), "API", "", "Rook", "", "", brief()); err != nil {
		t.Fatal(err)
	}
	reply, err := f.tm.CreateTask(f.leadCaller(), "Checks", "", "Vera", "", "", brief("T-1"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reply, "after T-1") {
		t.Errorf("reply = %q", reply)
	}
	first, _ = f.st.GetTaskByNumber(f.p.ID, 1)
	second, _ = f.st.GetTaskByNumber(f.p.ID, 2)
	return first, second
}

// setStatus saves a task's status directly, as if its work got there
func (f *fixture) setStatus(t *testing.T, id int64, status, outcome string) {
	t.Helper()
	x, err := f.st.GetTask(id)
	if err != nil {
		t.Fatal(err)
	}
	x.Status, x.Outcome = status, outcome
	if err := f.st.SaveTask(&x); err != nil {
		t.Fatal(err)
	}
}

func TestTaskStartsAfterAnother(t *testing.T) {
	f := setup(t)
	first, second := createAfter(t, f)
	if err := f.tm.Reconcile(f.p.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.status(first.ID); got != store.StatusInProgress {
		t.Fatalf("first = %s", got)
	}
	if got := f.status(second.ID); got != store.StatusQueued {
		t.Fatalf("second started before the first was done: %s", got)
	}
	line, err := f.tm.TaskStatus(second, nil)
	if err != nil || line.Text != "Starts after T-1" || line.Tone != "waiting" {
		t.Errorf("status line = %+v, %v", line, err)
	}
	// in review is not done yet
	f.setStatus(t, first.ID, store.StatusReview, "")
	f.tm.Reconcile(f.p.ID)
	if got := f.status(second.ID); got != store.StatusQueued {
		t.Fatalf("second started while the first was in review: %s", got)
	}
	f.setStatus(t, first.ID, store.StatusDone, "The API answers")
	f.tm.Reconcile(f.p.ID)
	if got := f.status(second.ID); got != store.StatusInProgress {
		t.Fatalf("second = %s after the first was done", got)
	}
	// it hears what the first one delivered
	if turn := f.fs.last(t, f.vera).Prompt; !strings.Contains(turn, "T-1 API: The API answers") {
		t.Errorf("turn = %q", turn)
	}
}

func TestDeletedTaskHoldsNothing(t *testing.T) {
	f := setup(t)
	first, second := createAfter(t, f)
	if err := f.st.ArchiveTasks([]int64{first.ID}, first.ID); err != nil {
		t.Fatal(err)
	}
	f.tm.Reconcile(f.p.ID)
	if got := f.status(second.ID); got != store.StatusInProgress {
		t.Fatalf("second = %s", got)
	}
}

func TestStartWithoutWaiting(t *testing.T) {
	f := setup(t)
	_, second := createAfter(t, f)
	if err := f.tm.ResumeTask(second.ID); err != nil {
		t.Fatal(err)
	}
	f.tm.Reconcile(f.p.ID)
	if got := f.status(second.ID); got != store.StatusInProgress {
		t.Fatalf("second = %s", got)
	}
}

func TestAfterRefused(t *testing.T) {
	f := setup(t)
	if _, err := f.tm.CreateTask(f.leadCaller(), "X", "", "Rook", "", "", brief("T-9")); err == nil || !strings.Contains(err.Error(), "T-9") {
		t.Errorf("missing task: %v", err)
	}
	// the lead's own task waits for its subtasks: a subtask that waits for it would never start
	own := store.Task{ProjectID: f.p.ID, Title: "Big", AssigneeID: f.lead.ID}
	if err := f.st.CreateTask(&own); err != nil {
		t.Fatal(err)
	}
	f.setStatus(t, own.ID, store.StatusInProgress, "")
	c := f.leadCaller()
	c.TaskID = own.ID
	if _, err := f.tm.CreateTask(c, "Part", "", "Rook", "", "", brief(own.Ref())); err == nil || !strings.Contains(err.Error(), "never") {
		t.Errorf("own parent: %v", err)
	}
	// the same through a task that waits for the lead's
	mid := store.Task{ProjectID: f.p.ID, Title: "Later", AssigneeID: f.vera.ID, After: []int64{own.ID}}
	if err := f.st.CreateTask(&mid); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tm.CreateTask(c, "Part", "", "Rook", "", "", brief(mid.Ref())); err == nil || !strings.Contains(err.Error(), "never") {
		t.Errorf("through another task: %v", err)
	}
}
