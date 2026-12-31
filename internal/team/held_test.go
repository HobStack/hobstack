package team

import (
	"fmt"
	"strings"
	"testing"

	"hobstack/internal/store"
)

// A held task waits in Queued, also through the user's moves, and nobody hears of it until the user approves it.
func TestHeldTaskWaitsForTheOK(t *testing.T) {
	f := setup(t)
	task, err := f.tm.UserCreateTaskFull(f.p.ID, UserTaskInput{Title: "Later", AgentID: f.rook.ID, Hold: true})
	if err != nil {
		t.Fatal(err)
	}
	waits := func(where string) {
		t.Helper()
		mustReconcile(t, f)
		got, _ := f.st.GetTask(task.ID)
		if got.Status != store.StatusQueued || !got.Held || !got.Stopped || f.fs.count() != 0 {
			t.Fatalf("%s: %s held=%v stopped=%v, %d runs", where, got.Status, got.Held, got.Stopped, f.fs.count())
		}
	}
	waits("created")
	if f.hasMessage(f.rook.ID, "Later") {
		t.Fatal("the agent already knows")
	}
	if l, _ := f.tm.TaskStatus(task, nil); !strings.Contains(l.Text, "your OK") {
		t.Fatalf("status line: %q", l.Text)
	}
	if err := f.tm.AssignTask(task.ID, f.vera.ID); err != nil {
		t.Fatal(err)
	}
	waits("given to another agent")
	stages, err := f.st.SaveStages(f.p.ID, []store.Stage{{Name: "Build", Kind: "work", AgentIDs: []int64{f.rook.ID}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.tm.MoveTask(task.ID, fmt.Sprintf("stage:%d", stages[0].ID), ""); err != nil {
		t.Fatal(err)
	}
	waits("moved to a column")
	if err := f.tm.MoveTask(task.ID, "queued", ""); err != nil {
		t.Fatal(err)
	}
	waits("moved back")

	if err := f.tm.ResumeTaskVia(task.ID, "Kai"); err != nil {
		t.Fatal(err)
	}
	mustReconcile(t, f)
	got, _ := f.st.GetTask(task.ID)
	if got.Held || got.Stopped || f.fs.count() != 1 {
		t.Fatalf("approved: held=%v stopped=%v, %d runs", got.Held, got.Stopped, f.fs.count())
	}
	events, _ := f.st.ListTaskEvents(task.ID)
	found := false
	for _, e := range events {
		found = found || e.Text == "You approved it (via Kai)"
	}
	if !found {
		t.Fatalf("history: %+v", events)
	}
}

// An agent takes a held task only when the user's message names it.
func TestTakeHeldTask(t *testing.T) {
	f := setup(t)
	task, err := f.tm.UserCreateTaskFull(f.p.ID, UserTaskInput{Title: "Later", AgentID: f.lead.ID, Hold: true})
	if err != nil {
		t.Fatal(err)
	}
	c := f.caller(t, chatRun(t, f, f.lead, "what is left to do?"))
	if _, err := f.tm.TakeTask(c, task.Ref()); err == nil || !strings.Contains(err.Error(), "the user's OK") {
		t.Fatalf("taken without the OK: %v", err)
	}
	if !namesTask("ok, start "+strings.ToLower(task.Ref())+" now", task.Number) || namesTask("start T-99", task.Number) {
		t.Fatal("namesTask")
	}
	f.tm.setRequest(f.lead.ID, store.Message{Text: "start " + task.Ref()})
	if _, err := f.tm.TakeTask(c, task.Ref()); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.st.GetTask(task.ID); got.Held || got.Stopped {
		t.Fatalf("still held: %+v", got)
	}
}
