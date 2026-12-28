package team

import (
	"slices"
	"testing"

	"hobstack/internal/mcp"
	"hobstack/internal/runner"
	"hobstack/internal/store"
)

// A message knows the run that received it: a chat run, or the run of the task it was delivered in.
func TestMessageKnowsItsRun(t *testing.T) {
	f := setup(t)
	run := chatRun(t, f, f.lead, "add a search box")
	msgs, _ := f.st.ListMessages(f.lead.ID)
	if got, _ := f.st.MessageRun(msgs[0].ID); got != run.ID {
		t.Fatalf("taken by %q, want %q", got, run.ID)
	}

	m, err := f.tm.UserMessage(f.rook.ID, "use the new icon", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := f.st.MessageRun(m.ID); got != "" {
		t.Fatalf("not delivered yet, but taken by %q", got)
	}
	f.task(t, "Toolbar", f.rook, store.StatusQueued)
	mustReconcile(t, f)
	spec := f.fs.last(t, f.rook)
	if got, _ := f.st.MessageRun(m.ID); got != spec.ID {
		t.Fatalf("taken by %q, want %q", got, spec.ID)
	}
}

// The work that came from a run: what it created or took, and the task made from the answer to its question.
func TestTasksOfRun(t *testing.T) {
	f := setup(t)
	if _, err := f.st.SaveStages(f.p.ID, []store.Stage{{Name: "Ideas", Kind: "work"}}); err != nil {
		t.Fatal(err)
	}
	old := f.task(t, "Old one", f.lead, store.StatusQueued)
	old.Stopped = true // it does not start by itself
	if err := f.st.SaveTask(&old); err != nil {
		t.Fatal(err)
	}
	f.task(t, "Somebody else's", f.vera, store.StatusDone)
	run := chatRun(t, f, f.lead, "do it")
	c := f.caller(t, run)
	must := func(_ string, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	b := mcp.TaskBrief{Goal: "g", DoneWhen: []string{"d"}}
	must(f.tm.CreateTask(c, "For Rook", "", "Rook", "", "", b))
	must(f.tm.CreateTask(c, "An idea", "", "", "", "Ideas", b))
	must(f.tm.StartTask(c, "Mine", "", "", b))
	must(f.tm.TakeTask(c, old.Ref()))
	q := store.Question{ProjectID: f.p.ID, AgentID: f.lead.ID, RunID: run.ID, Text: "Which color?"}
	if err := f.st.AddQuestion(&q); err != nil {
		t.Fatal(err)
	}
	f.fs.finish(run.ID, runner.Outcome{Status: store.RunDone, Result: "on it"})
	if err := f.tm.AnswerQuestion(q.ID, "blue"); err != nil {
		t.Fatal(err)
	}
	ids, err := f.st.TasksOfRun(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, id := range ids {
		task, _ := f.st.GetTask(id)
		titles = append(titles, task.Title)
	}
	slices.Sort(titles)
	if !slices.Equal(titles, []string{"An idea", "For Rook", "Mine", "Old one", "Which color?"}) {
		t.Fatalf("%q", titles)
	}
	if ids, _ := f.st.TasksOfRun(""); len(ids) != 0 {
		t.Fatalf("no run: %v", ids)
	}
}
