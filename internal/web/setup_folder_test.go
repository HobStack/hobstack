package web

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupFolder(t *testing.T) {
	e := withSetup(t)
	empty, code, repo := t.TempDir(), t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(code, "main.go"), []byte("x"), 0o644)
	os.Mkdir(filepath.Join(repo, ".git"), 0o755) // a new repository has nothing to read either
	for path, want := range map[string][2]bool{empty: {true, true}, code: {true, false}, repo: {true, true},
		filepath.Join(code, "missing"): {}, filepath.Join(code, "main.go"): {}, "relative": {}, "": {}} {
		status, raw := e.do(t, "GET", "/api/setup/folder?path="+url.QueryEscape(path), nil)
		var got struct{ Exists, Empty bool }
		json.Unmarshal(raw, &got)
		if status != 200 || got.Exists != want[0] || got.Empty != want[1] {
			t.Errorf("%q: %d %s", path, status, raw)
		}
	}
}

func TestSetupCloneRefuses(t *testing.T) {
	e := withSetup(t)
	full := t.TempDir()
	os.WriteFile(filepath.Join(full, "keep.txt"), []byte("x"), 0o644)
	for _, in := range []map[string]any{{"url": ""}, {"url": "/etc"}, {"url": "ext::sh -c id"}, {"url": "o/r", "dir": "relative"}} {
		if code, raw := e.do(t, "POST", "/api/setup/clone", in); code != 400 {
			t.Errorf("%v: %d %s", in, code, raw)
		}
	}
	code, raw := e.do(t, "POST", "/api/setup/clone", map[string]any{"url": "o/r", "dir": full})
	if code != 200 || !strings.Contains(string(raw), "already has files") {
		t.Errorf("%d %s", code, raw)
	}
	if _, err := os.Stat(filepath.Join(full, "keep.txt")); err != nil {
		t.Error(err)
	}
}

func TestWizardProjectStartsWithTheLead(t *testing.T) {
	e := withSetup(t)
	code := t.TempDir()
	os.WriteFile(filepath.Join(code, "main.go"), []byte("x"), 0o644)
	proposal := func(name string) map[string]any {
		return map[string]any{"name": name, "goal": "g", "context": "c", "agents": []map[string]any{
			{"name": "Ben", "role": "Dev", "model": "sonnet", "reportsTo": "Ana"}, {"name": "Ana", "role": "Lead", "model": "sonnet", "reportsTo": ""}}}
	}
	hello := func(body map[string]any) []string {
		status, raw := e.do(t, "POST", "/api/projects/setup", body)
		var p struct{ ID int64 }
		json.Unmarshal(raw, &p)
		if status != 201 {
			t.Fatalf("%d %s", status, raw)
		}
		agents, _ := e.st.ListAgents(p.ID)
		var out []string
		for _, a := range agents {
			msgs, err := e.st.ChatPage(a.ID, true, 0, 20)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range msgs.Messages {
				out = append(out, a.Name+": "+m.Text)
			}
		}
		return out
	}
	if got := hello(map[string]any{"setupId": "gone", "workdir": code, "proposal": proposal("Code")}); len(got) != 1 || got[0] != "Ana: "+helloCode {
		t.Errorf("existing code: %q", got)
	}
	if got := hello(map[string]any{"setupId": "gone", "workdir": t.TempDir(), "proposal": proposal("New")}); len(got) != 1 || got[0] != "Ana: "+helloScratch {
		t.Errorf("from scratch: %q", got)
	}
	if got := hello(map[string]any{"workdir": t.TempDir(), "proposal": proposal("Kai's")}); len(got) != 0 { // made by the assistant: it gives the work itself
		t.Errorf("not from the page: %q", got)
	}
}
