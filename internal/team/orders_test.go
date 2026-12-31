package team

import (
	"strings"
	"testing"

	"hobstack/internal/mcp"
	"hobstack/internal/runner"
	"hobstack/internal/store"
)

// "dai push" after an offer to merge: the lead, its task and the task it splits off may push, not merge
func TestShortOrderGoesWithTheWork(t *testing.T) {
	f := setup(t)
	f.tm.UserMessage(f.lead.ID, "dai push", nil)
	mustReconcile(t, f)
	chat := f.fs.last(t, f.lead)
	const line = `The user's order here, word for word: "dai push". It does not name, so do not do and do not hand on: merge, tag, release.`
	if !strings.Contains(chat.Prompt, line) {
		t.Fatalf("chat: %s", chat.Prompt)
	}
	if _, err := f.tm.StartTask(f.caller(t, chat), "Merge and push", "Merge into main, then push.", "", mcp.TaskBrief{}); err != nil {
		t.Fatal(err)
	}
	f.fs.finish(chat.ID, runner.Outcome{Status: store.RunDone, Result: "Started."})
	mustReconcile(t, f)
	run := f.fs.last(t, f.lead)
	if run.ID == chat.ID || !strings.Contains(run.Prompt, line) {
		t.Fatalf("its task: %s", run.Prompt)
	}
	parent := f.wantStatus(t, 1, store.StatusInProgress)
	sub := store.Task{ProjectID: f.p.ID, Title: "Push it", AssigneeID: f.rook.ID, CreatorID: &f.lead.ID, Status: store.StatusQueued, ParentTaskID: &parent.ID}
	if err := f.st.CreateTask(&sub); err != nil {
		t.Fatal(err)
	}
	if o := f.tm.orderOf(sub.ID, nil); o.Extra("git merge x") != "merge" || o.Extra("git push") != "" {
		t.Fatalf("the subtask: %+v", o)
	}
	// what the user writes on the task counts too
	if o := f.tm.orderOf(parent.ID, []string{"si fa merge"}); o.Extra("git merge x") != "" {
		t.Fatalf("asked meanwhile: %+v", o)
	}
	// refused as more than was asked: in the task's history, nothing in Needs you, the task goes on as usual
	f.fs.finish(run.ID, runner.Outcome{Status: store.RunDone, Denials: []runner.Denial{{Tool: "Bash", Command: "git checkout main && git merge x && git push", Detail: "x"}}})
	if reqs, err := f.st.ListOpenAccessRequests(f.p.ID); err != nil || len(reqs) != 0 {
		t.Fatalf("%+v %v", reqs, err)
	}
	// a task from the board says itself what to do
	board := f.task(t, "Release", f.rook, store.StatusQueued)
	if o := f.tm.orderOf(board.ID, nil); o.Unsaid != nil {
		t.Fatalf("board: %+v", o)
	}
}
