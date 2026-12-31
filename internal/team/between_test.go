package team

import (
	"strings"
	"testing"

	"hobstack/internal/runner"
	"hobstack/internal/store"
)

// shown: what the user sees written by the agent in its chat, and whether something waits to be read there
func shown(t *testing.T, f *fixture, a store.Agent) (texts []string, unread int) {
	t.Helper()
	page, err := f.st.ChatPage(a.ID, false, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range page.Messages {
		if m.Kind == store.KindMsg && m.Author != store.AuthorUser {
			texts = append(texts, m.Text)
		}
	}
	l, err := f.st.ListNotices(a.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	return texts, len(l)
}

func quiet(t *testing.T, f *fixture, a store.Agent) {
	t.Helper()
	if texts, unread := shown(t, f, a); len(texts) != 0 || unread != 0 {
		t.Fatalf("the user is told: %q, unread %d", texts, unread)
	}
}

// a question from a linked project is answered there; the chat with the user stays as it was
func TestQuestionStaysBetweenProjects(t *testing.T) {
	f := setup(t)
	_, broot, run, r := questionRun(t, f)
	if !strings.Contains(run.Prompt, "stays between the two projects") {
		t.Fatalf("the turn does not say it: %s", run.Prompt)
	}
	if got := f.tm.ActiveBetween(broot.ID); got != "ApiUnit" {
		t.Fatalf("working for %q", got)
	}
	if _, err := f.tm.ReplyToProject(f.caller(t, run), r.Ref(), "JSON"); err != nil {
		t.Fatal(err)
	}
	f.fs.finish(run.ID, runner.Outcome{Status: store.RunDone, Result: "I told them JSON"})
	quiet(t, f, broot)
	if f.tm.ActiveBetween(broot.ID) != "" {
		t.Fatal("still working for them")
	}
}

// the user wrote too: the run answers the user as well
func TestQuestionWithUserMessageIsShown(t *testing.T) {
	f := setup(t)
	bp, broot := linked(t, f)
	if _, err := f.tm.AskProject(f.workerCaller(f.rook, 0), "Backend", "Which format?"); err != nil {
		t.Fatal(err)
	}
	m := store.Message{ProjectID: bp.ID, AgentID: broot.ID, Kind: store.KindMsg, Author: store.AuthorUser, Text: "hello"}
	if err := f.st.AddMessage(&m); err != nil {
		t.Fatal(err)
	}
	if err := f.tm.Reconcile(bp.ID); err != nil {
		t.Fatal(err)
	}
	f.fs.finish(f.fs.last(t, broot).ID, runner.Outcome{Status: store.RunDone, Result: "Hello to you"})
	if texts, unread := shown(t, f, broot); len(texts) != 1 || unread != 1 {
		t.Fatalf("%q, unread %d", texts, unread)
	}
}

// work asked by a linked project: its run, and the runs about its subtasks, end on the task and not in the chat
func TestRequestedWorkStaysBetweenProjects(t *testing.T) {
	f := setup(t)
	bp, broot, task, _ := approvedTask(t, f, f.leadCaller())
	w := store.Agent{ProjectID: bp.ID, Name: "Ivo", Role: "Dev", Model: "haiku", ParentID: &broot.ID}
	if err := f.st.CreateAgent(&w); err != nil {
		t.Fatal(err)
	}
	task.Status = store.StatusQueued
	if err := f.st.SaveTask(&task); err != nil {
		t.Fatal(err)
	}
	if err := f.tm.Reconcile(bp.ID); err != nil {
		t.Fatal(err)
	}
	run := f.fs.last(t, broot)
	if !strings.Contains(run.Prompt, "stays between the two projects") {
		t.Fatalf("the turn does not say it: %s", run.Prompt)
	}
	sub := store.Task{ProjectID: bp.ID, Title: "part", AssigneeID: w.ID, CreatorID: &broot.ID, ParentTaskID: &task.ID, Status: store.StatusInProgress}
	if err := f.st.CreateTask(&sub); err != nil {
		t.Fatal(err)
	}
	f.fs.finish(run.ID, runner.Outcome{Status: store.RunDone, Result: "Split it for Ivo"})
	quiet(t, f, broot)

	if err := f.tm.noteOnTask(sub, broot.ID, "Ivo has a problem on "+sub.Ref()); err != nil {
		t.Fatal(err)
	}
	sub.Status, sub.ReviewStage = store.StatusReview, store.StageLead
	if err := f.st.SaveTask(&sub); err != nil {
		t.Fatal(err)
	}
	if err := f.tm.Reconcile(bp.ID); err != nil {
		t.Fatal(err)
	}
	next := f.fs.last(t, broot)
	if next.ID == run.ID {
		t.Fatal("no run about the subtask")
	}
	f.fs.finish(next.ID, runner.Outcome{Status: store.RunDone, Result: "Ivo goes on"})
	quiet(t, f, broot)
	// nothing is lost: both are in the task's conversation
	msgs, _ := f.st.ListMessages(broot.ID)
	n := 0
	for _, m := range msgs {
		if m.Kind == store.KindMsg && m.TaskID != nil && *m.TaskID == task.ID {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("%d texts kept on the task", n)
	}
}

// a project's own work is told as before
func TestOwnWorkIsShown(t *testing.T) {
	f := setup(t)
	task := f.task(t, "Own", f.lead, store.StatusQueued)
	if err := f.tm.Reconcile(f.p.ID); err != nil {
		t.Fatal(err)
	}
	run := f.fs.last(t, f.lead)
	if strings.Contains(run.Prompt, "between the two projects") {
		t.Fatal("told for its own task ", task.Ref())
	}
	f.fs.finish(run.ID, runner.Outcome{Status: store.RunDone, Result: "Done it"})
	if texts, unread := shown(t, f, f.lead); len(texts) != 1 || unread != 1 {
		t.Fatalf("%q, unread %d", texts, unread)
	}
}

// the lead called the user from such a run: what it wrote is in the chat the notice opens
func TestNoticeFromBetweenRunIsExplained(t *testing.T) {
	for name, c := range map[string]struct{ result, want string }{
		"its text":               {"**Please press Stop on T-84.** The old story is still recorded.", "**Please press Stop on T-84.** The old story is still recorded."},
		"nothing but the notice": {"", "Please stop T-84"},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			_, broot, run, _ := questionRun(t, f)
			if _, err := f.tm.NotifyUser(f.caller(t, run), "Please stop T-84"); err != nil {
				t.Fatal(err)
			}
			if got := f.tm.ActiveBetween(broot.ID); got != "" {
				t.Fatalf("the chat still hides the run: %q", got)
			}
			f.fs.finish(run.ID, runner.Outcome{Status: store.RunDone, Result: c.result})
			if texts, unread := shown(t, f, broot); len(texts) != 1 || texts[0] != c.want || unread != 1 {
				t.Fatalf("%q, unread %d", texts, unread)
			}
		})
	}
}

// the project that asked for the work asks to stop it: its lead there does it, without the user
func TestRequesterStopsItsWork(t *testing.T) {
	f := setup(t)
	bp, broot, task, _ := approvedTask(t, f, f.leadCaller())
	w := store.Agent{ProjectID: bp.ID, Name: "Ivo", Role: "Dev", Model: "haiku", ParentID: &broot.ID}
	if err := f.st.CreateAgent(&w); err != nil {
		t.Fatal(err)
	}
	add := func(title string, parent *int64) store.Task {
		x := store.Task{ProjectID: bp.ID, Title: title, AssigneeID: w.ID, CreatorID: &broot.ID, ParentTaskID: parent, Status: store.StatusQueued}
		if err := f.st.CreateTask(&x); err != nil {
			t.Fatal(err)
		}
		return x
	}
	part, own := add("part", &task.ID), add("own", nil)
	if _, err := f.tm.AskProject(f.leadCaller(), "Backend", "Please stop, the text changed"); err != nil {
		t.Fatal(err)
	}
	if err := f.tm.Reconcile(bp.ID); err != nil {
		t.Fatal(err)
	}
	c := f.caller(t, f.fs.last(t, broot))
	if _, err := f.tm.LeadStopTask(c, own.Ref()); err == nil {
		t.Fatal("stopped the project's own work")
	}
	if _, err := f.tm.LeadDeleteTask(c, part.Ref()); err == nil {
		t.Fatal("deleted without the user")
	}
	if _, err := f.tm.LeadStopTask(c, part.Ref()); err != nil {
		t.Fatal(err)
	}
	f.tm.mu.Lock()
	ar := f.tm.active[w.ID]
	f.tm.mu.Unlock()
	if ar.taskID != part.ID || !ar.userStop {
		t.Fatalf("not stopped: %+v", ar)
	}
	if got := stoppedByUser("Ivo", ar.stopVia); got != broot.Name+" stopped Ivo, asked by ApiUnit; it waits in Queued until you resume it" {
		t.Fatal(got)
	}
}
