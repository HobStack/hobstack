package web

import (
	"encoding/json"
	"net/http"
	"testing"

	"hobstack/internal/store"
)

func TestHookBodyBranchFolder(t *testing.T) {
	e := setup(t)
	p := e.createProject(t, t.TempDir())
	base := "/api/projects/" + itoa(p.ID) + "/hooks"
	fid := p.Folders[0].ID
	code, raw := e.do(t, "POST", base, map[string]any{"name": "Tests", "event": "git_before_push", "action": "command",
		"text": "make test", "branch": "release/*", "folderId": fid})
	if code != http.StatusOK && code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, raw)
	}
	var h store.Hook
	json.Unmarshal(raw, &h)
	if h.Branch != "release/*" || h.FolderID == nil || *h.FolderID != fid {
		t.Fatalf("%s", raw)
	}
	// PUT is a full replace: no folderId = any folder
	code, raw = e.do(t, "PUT", "/api/hooks/"+itoa(h.ID), map[string]any{"name": "Tests", "event": "git_before_push", "action": "command",
		"text": "make test", "branch": "main"})
	json.Unmarshal(raw, &h)
	if code != http.StatusOK || h.Branch != "main" || h.FolderID != nil {
		t.Fatalf("update: %d %s", code, raw)
	}
	// another project's folder: 400
	q := e.createProject(t, t.TempDir())
	code, _ = e.do(t, "POST", base, map[string]any{"name": "X", "event": "git_after_push", "action": "command",
		"text": "x", "folderId": q.Folders[0].ID})
	if code != http.StatusBadRequest {
		t.Fatalf("foreign folder: %d", code)
	}
	// branch on a board event: 400
	code, _ = e.do(t, "POST", base, map[string]any{"name": "X", "event": "task_created", "action": "command", "text": "x", "branch": "main"})
	if code != http.StatusBadRequest {
		t.Fatalf("branch on a board event: %d", code)
	}
}

func TestHookRunsRoute(t *testing.T) {
	e := setup(t)
	p := e.createProject(t, t.TempDir())
	h := store.Hook{ProjectID: p.ID, Name: "Notify", Event: store.HookGitAfterPush, Action: store.HookActionCommand, Text: "true", Enabled: true}
	if err := e.st.CreateHook(&h); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 7; i++ {
		r := store.HookRun{HookID: h.ID, ProjectID: p.ID, HookName: h.Name, Event: h.Event, Status: store.HookStatusDone, Branch: "main"}
		if err := e.st.CreateHookRun(&r); err != nil {
			t.Fatal(err)
		}
	}
	code, raw := e.do(t, "GET", "/api/hooks/"+itoa(h.ID)+"/runs", nil)
	var out struct{ Runs []store.HookRun }
	json.Unmarshal(raw, &out)
	if code != http.StatusOK || len(out.Runs) != 5 || out.Runs[0].ID < out.Runs[4].ID || out.Runs[0].Branch != "main" {
		t.Fatalf("%d %s", code, raw)
	}
	if code, _ := e.do(t, "GET", "/api/hooks/999/runs", nil); code != http.StatusNotFound {
		t.Fatalf("unknown hook: %d", code)
	}
}
