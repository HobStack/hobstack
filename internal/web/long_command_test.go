package web

import (
	"strings"
	"testing"

	"hobstack/internal/store"
)

// A long command is on the task's card and in its window; after hours it is in Needs you until the user leaves it.
func TestLongCommandInThePages(t *testing.T) {
	e := setup(t)
	p := e.createProject(t, t.TempDir())
	w := e.addWorker(t, p.ID, "Atlas")
	task := store.Task{ProjectID: p.ID, Title: "Build", AssigneeID: w.ID, Status: store.StatusInProgress}
	if err := e.st.CreateTask(&task); err != nil {
		t.Fatal(err)
	}
	c := store.LongCommand{ProjectID: p.ID, TaskID: task.ID, AgentID: w.ID, Command: "make image", Label: "docker build", Workdir: t.TempDir()}
	if err := e.st.AddLongCommand(&c); err != nil {
		t.Fatal(err)
	}
	get := func(url string) string { t.Helper(); _, raw := e.do(t, "GET", url, nil); return string(raw) }
	for _, url := range []string{"/api/projects/" + itoa(p.ID), "/api/tasks/" + itoa(task.ID)} {
		if raw := get(url); !strings.Contains(raw, `"label":"docker build"`) {
			t.Fatalf("%s: %s", url, raw)
		}
	}
	if strings.Contains(get("/api/needs"), "docker build") {
		t.Fatal("in Needs you before anyone asked")
	}
	if err := e.st.SetLongAsk(c.ID, store.LongAsked); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(get("/api/needs"), "docker build") {
		t.Fatal("not in Needs you")
	}
	if code, raw := e.do(t, "POST", "/api/tasks/"+itoa(task.ID)+"/command/leave", nil); code >= 300 {
		t.Fatalf("%d %s", code, raw)
	}
	if strings.Contains(get("/api/needs"), "docker build") {
		t.Fatal("still in Needs you")
	}
	if code, _ := e.do(t, "POST", "/api/tasks/"+itoa(task.ID)+"/stop", nil); code >= 300 {
		t.Fatal(code)
	}
	if got, _ := e.st.GetTask(task.ID); got.Status != store.StatusQueued || !got.Stopped {
		t.Fatalf("%s %v", got.Status, got.Stopped)
	}
}
