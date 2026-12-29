package web

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"hobstack/internal/store"
)

func (e *libEnv) ownItems(t *testing.T) map[string]ownItemView {
	t.Helper()
	code, raw := e.do(t, "GET", "/api/assistant/library", nil)
	var list []ownItemView
	if err := json.Unmarshal(raw, &list); err != nil || code != http.StatusOK {
		t.Fatalf("%d %s", code, raw)
	}
	out := map[string]ownItemView{}
	for _, v := range list {
		out[v.Name] = v
	}
	return out
}

// toolsRead waits for the background reading of a server's tools.
func (e *libEnv) toolsRead(t *testing.T, name string) ownItemView {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if v := e.ownItems(t)[name]; v.Checked {
			return v
		}
	}
	t.Fatal("the tools were not read")
	return ownItemView{}
}

func ownPath(id int64) string { return "/api/assistant/library/" + itoa(id) }

func TestAssistantBorrowsFromLibrary(t *testing.T) {
	e := setupLib(t)
	if code, raw := e.do(t, "POST", "/api/library/install-mcp", installBody("vehicles", helperArgs())); code != http.StatusCreated {
		t.Fatalf("%d %s", code, raw)
	}
	v := e.ownItems(t)["vehicles"]
	if v.On || v.Own || len(v.Secrets) != 1 || v.Secrets[0].Set {
		t.Fatalf("off and not its own at first: %+v", v)
	}
	code, raw := e.do(t, "PUT", ownPath(v.ID), map[string]any{"on": true, "secrets": map[string]string{"VEH_TOKEN": "tok-SECRET"}})
	if code != http.StatusOK || strings.Contains(string(raw), "tok-SECRET") {
		t.Fatalf("%d %s", code, raw)
	}
	v = e.toolsRead(t, "vehicles")
	if !v.On || !v.Secrets[0].Set || v.ToolsError != "" || len(v.Tools) != 2 {
		t.Fatalf("%+v", v)
	}
	changing := ""
	for _, tool := range v.Tools {
		if tool.Allowed {
			t.Errorf("%s allowed by itself", tool.Name)
		}
		if !tool.Reads {
			changing = tool.Name
		}
	}
	if code, raw := e.do(t, "PUT", ownPath(v.ID), map[string]any{"allowed": []string{"nope"}}); code != http.StatusBadRequest {
		t.Errorf("an unknown tool: %d %s", code, raw)
	}
	if code, raw := e.do(t, "PUT", ownPath(v.ID), map[string]any{"allowed": []string{changing}}); code != http.StatusOK {
		t.Fatalf("%d %s", code, raw)
	}
	for _, tool := range e.ownItems(t)["vehicles"].Tools {
		if tool.Allowed != (tool.Name == changing) {
			t.Errorf("%+v", tool)
		}
	}
	if code, _ := e.do(t, "DELETE", ownPath(v.ID), nil); code != http.StatusConflict {
		t.Errorf("a borrowed item was removed: %d", code)
	}
	if code, _ := e.do(t, "PUT", ownPath(v.ID), map[string]any{"on": false}); code != http.StatusOK || e.ownItems(t)["vehicles"].On {
		t.Error("not turned off")
	}
}

func TestAssistantsOwnServer(t *testing.T) {
	e := setupLib(t)
	p := e.project(t)
	body := installBody("vehicles", helperArgs())
	body["assistant"] = true
	body["secretValues"] = map[string]string{"VEH_TOKEN": "tok-SECRET"}
	code, raw := e.do(t, "POST", "/api/library/install-mcp", body)
	if code != http.StatusCreated {
		t.Fatalf("%d %s", code, raw)
	}
	v := e.toolsRead(t, "vehicles")
	if !v.Own || !v.On || !v.Secrets[0].Set || len(v.Tools) != 2 {
		t.Fatalf("%+v", v)
	}
	// projects do not see it, nor can they get it
	if _, list := e.do(t, "GET", "/api/library", nil); strings.Contains(string(list), "vehicles") {
		t.Error("it is in the Library list")
	}
	if code, _ := e.do(t, "PUT", "/api/projects/"+itoa(p.ID)+"/library/"+itoa(v.ID), map[string]any{"installed": true}); code != http.StatusConflict {
		t.Errorf("installed in a project: %d", code)
	}
	if code, _ := e.do(t, "PUT", "/api/library/"+itoa(v.ID)+"/default", map[string]any{"default": true}); code != http.StatusConflict {
		t.Errorf("made a default: %d", code)
	}
	body["projectId"] = p.ID
	if code, _ := e.do(t, "POST", "/api/library/install-mcp", body); code != http.StatusBadRequest {
		t.Errorf("both a project and the assistant: %d", code)
	}
	dir := e.lib.Root + "/items/" + itoa(v.ID)
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
	if code, raw := e.do(t, "DELETE", ownPath(v.ID), nil); code != http.StatusNoContent {
		t.Fatalf("%d %s", code, raw)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) || len(e.ownItems(t)) != 0 {
		t.Error("something of it was left")
	}
}

func TestAssistantOnlyReadsJira(t *testing.T) {
	e := setupLib(t)
	it := addMCPItem(t, e.st, "jira", "https://jira.example.com/mcp")
	_ = e.st.SetAssistantItem(it.ID, true)
	_ = e.st.SetAssistantTools(it.ID, []store.AssistantTool{{Name: "getIssue", Reads: true}, {Name: "editIssue"}}, "")
	if !e.ownItems(t)["jira"].ReadOnly {
		t.Error("not marked as only read")
	}
	if code, raw := e.do(t, "PUT", ownPath(it.ID), map[string]any{"allowed": []string{"editIssue"}}); code != http.StatusBadRequest {
		t.Errorf("%d %s", code, raw)
	}
}

func TestAssistantsOwnSkill(t *testing.T) {
	e := setupSkills(t)
	it := e.install(t, map[string]any{"token": e.prepareGitHub(t).Token, "name": "pdf", "assistant": true})
	_, raw := e.do(t, "GET", "/api/assistant/library", nil)
	var list []ownItemView
	_ = json.Unmarshal(raw, &list)
	if len(list) != 1 || list[0].ID != it.ID || !list[0].Own || !list[0].On || list[0].Kind != store.KindSkill {
		t.Fatalf("%s", raw)
	}
	// written by hand
	code, raw := e.do(t, "POST", "/api/library", map[string]any{"kind": "skill", "name": "mine", "description": "d",
		"content": "---\nname: mine\ndescription: d\n---\nx", "assistant": true})
	if code != http.StatusCreated {
		t.Fatalf("%d %s", code, raw)
	}
	if mine, err := e.st.FindLibraryItem(store.KindSkill, "mine"); err != nil || !mine.AssistantOnly {
		t.Errorf("%+v %v", mine, err)
	}
}

func TestAssistantSignIn(t *testing.T) {
	e := setupOAuth(t)
	it := addMCPItem(t, e.st, "atl", "https://mcp.example.com/mcp")
	if err := e.st.SetLibraryItemAuth(it.ID, store.AuthOAuth); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	connect := func(scope string) {
		if err := e.st.SaveMCPOAuth(store.MCPOAuth{ItemID: it.ID, Scope: scope, ClientID: "c", AccessToken: "at-SECRET", RefreshToken: "rt-SECRET", ConnectedAt: &now}); err != nil {
			t.Fatal(err)
		}
	}
	if s := e.ownItems(t)["atl"].SignIn; s == nil || s.Connected {
		t.Fatalf("%+v", s)
	}
	connect(store.ScopeAccount)
	if s := e.ownItems(t)["atl"].SignIn; !s.Connected || s.Own {
		t.Fatalf("its account's sign-in: %+v", s)
	}
	connect(store.ScopeAssistant)
	if s := e.ownItems(t)["atl"].SignIn; !s.Connected || !s.Own {
		t.Fatalf("its own: %+v", s)
	}
	if code, raw := e.do(t, "DELETE", ownPath(it.ID)+"/oauth", nil); code != http.StatusOK || strings.Contains(string(raw), "SECRET") {
		t.Fatalf("%d %s", code, raw)
	}
	if s := e.ownItems(t)["atl"].SignIn; !s.Connected || s.Own {
		t.Fatalf("back to its account's: %+v", s)
	}
}
