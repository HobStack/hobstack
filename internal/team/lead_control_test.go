package team

import (
	"strings"
	"testing"

	"hobstack/internal/mcp"
	"hobstack/internal/store"
)

// In chat, when the user asks, a root lead stops, starts again and deletes any task of the project.
func TestLeadStopsAndDeletesTasks(t *testing.T) {
	f := setup(t)
	busy := f.task(t, "Build the image", f.rook, store.StatusQueued)
	mustReconcile(t, f)
	later := f.task(t, "Later", f.vera, store.StatusQueued)
	later.Stopped = true
	if err := f.st.SaveTask(&later); err != nil {
		t.Fatal(err)
	}
	asked := f.task(t, "Asked by the user", f.vera, store.StatusBlocked)
	asked.ByUser = true
	if err := f.st.SaveTask(&asked); err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func(mcp.Caller, string) (string, error){"stop": f.tm.LeadStopTask, "resume": f.tm.LeadResumeTask, "delete": f.tm.LeadDeleteTask} {
		if _, err := call(mcp.Caller{ProjectID: f.p.ID, AgentID: f.lead.ID}, asked.Ref()); err == nil || !strings.Contains(err.Error(), "only when the user asks") {
			t.Fatalf("%s with no message of the user: %v", name, err)
		}
	}
	c := f.caller(t, chatRun(t, f, f.lead, "stop the task in progress"))
	out, err := f.tm.LeadStopTask(c, busy.Ref())
	if err != nil || !strings.Contains(out, "Stopped "+busy.Ref()) {
		t.Fatalf("%q %v", out, err)
	}
	f.tm.mu.Lock()
	ar := f.tm.active[f.rook.ID]
	f.tm.mu.Unlock()
	if ar.taskID != busy.ID || !ar.userStop || ar.stopVia != "Lead" {
		t.Fatalf("the run was not stopped: %+v", ar)
	}
	if _, err := f.tm.LeadStopTask(c, "T-99"); err == nil {
		t.Fatal("stopped a task that does not exist")
	}

	if _, err := f.tm.LeadResumeTask(c, later.Ref()); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.st.GetTask(later.ID); got.Stopped {
		t.Fatal("still stopped")
	}
	wantEvent(t, f, later.ID, "resumed", actorUser, "You resumed it (via Lead)")

	before, _ := f.st.ListMessages(f.lead.ID)
	if out, err = f.tm.LeadDeleteTask(c, busy.Ref()); err != nil || !strings.Contains(out, "Deleted "+busy.Ref()) {
		t.Fatalf("%q %v", out, err)
	}
	if got, _ := f.st.GetTask(busy.ID); got.Status != store.StatusArchived {
		t.Fatalf("status %s", got.Status)
	}
	wantEvent(t, f, busy.ID, "deleted", actorUser, "You deleted it (1 task) (via Lead)")
	after, _ := f.st.ListMessages(f.lead.ID)
	for _, m := range after[len(before):] {
		if !m.Delivered {
			t.Fatalf("the lead is woken for its own delete: %q", m.Text)
		}
	}
}

// A task that waits for the user's OK is started only by a message that names it.
func TestLeadResumesHeldTask(t *testing.T) {
	f := setup(t)
	task, err := f.tm.UserCreateTaskFull(f.p.ID, UserTaskInput{Title: "Later", AgentID: f.rook.ID, Hold: true})
	if err != nil {
		t.Fatal(err)
	}
	c := f.caller(t, chatRun(t, f, f.lead, "go on"))
	if _, err := f.tm.LeadResumeTask(c, task.Ref()); err == nil || !strings.Contains(err.Error(), "the user's OK") {
		t.Fatalf("started without the OK: %v", err)
	}
	f.tm.setRequest(f.lead.ID, store.Message{Text: "start " + task.Ref()})
	if _, err := f.tm.LeadResumeTask(c, task.Ref()); err != nil {
		t.Fatal(err)
	}
}

// Stop on a task that only waits for its subtasks names the ones at work.
func TestLeadStopNamesSubtasks(t *testing.T) {
	f := setup(t)
	parent := f.task(t, "Parent", f.lead, store.StatusInProgress)
	sub := store.Task{ProjectID: f.p.ID, Title: "Sub", AssigneeID: f.rook.ID, CreatorID: &f.lead.ID, ParentTaskID: &parent.ID, Status: store.StatusQueued}
	if err := f.st.CreateTask(&sub); err != nil {
		t.Fatal(err)
	}
	c := f.caller(t, chatRun(t, f, f.lead, "stop it"))
	if _, err := f.tm.LeadStopTask(c, parent.Ref()); err == nil || !strings.Contains(err.Error(), sub.Ref()) {
		t.Fatalf("%v", err)
	}
}

// A task the lead made itself and no longer needs is deleted by the lead alone; the user's and the others' are not.
func TestLeadDeletesItsOwnTask(t *testing.T) {
	f := setup(t)
	parent := f.task(t, "Video", f.lead, store.StatusInProgress)
	own := store.Task{ProjectID: f.p.ID, Title: "Old story", AssigneeID: f.rook.ID, CreatorID: &f.lead.ID, ParentTaskID: &parent.ID, Status: store.StatusReview}
	users := store.Task{ProjectID: f.p.ID, Title: "Asked", AssigneeID: f.rook.ID, CreatorID: &f.lead.ID, ByUser: true, Status: store.StatusReview}
	other := store.Task{ProjectID: f.p.ID, Title: "Vera's", AssigneeID: f.rook.ID, CreatorID: &f.vera.ID, Status: store.StatusReview}
	for _, x := range []*store.Task{&own, &users, &other} {
		if err := f.st.CreateTask(x); err != nil {
			t.Fatal(err)
		}
	}
	c := mcp.Caller{ProjectID: f.p.ID, AgentID: f.lead.ID, IsRoot: true}
	for _, x := range []store.Task{users, other} {
		if _, err := f.tm.LeadDeleteTask(c, x.Ref()); err == nil {
			t.Fatalf("deleted %s", x.Title)
		}
	}
	if _, err := f.tm.LeadDeleteTask(c, own.Ref()); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.st.GetTask(own.ID); got.Status != store.StatusArchived {
		t.Fatalf("status %s", got.Status)
	}
	wantEvent(t, f, own.ID, "deleted", "Lead", "Lead deleted it, no longer needed (1 task)")
	notes := undelivered(t, f, f.lead)
	if len(notes) != 1 || strings.Contains(notes[0].Text, "The user deleted") {
		t.Fatalf("its parent waits for it, the lead must hear: %+v", notes)
	}
}
