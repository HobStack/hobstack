package web

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"hobstack/internal/store"
)

func TestCommandSettingsAPI(t *testing.T) {
	e := setup(t)
	code, raw := e.do(t, "GET", "/api/settings/commands", nil)
	var global []store.CommandRule
	json.Unmarshal(raw, &global)
	if code != http.StatusOK || len(global) != 0 {
		t.Fatalf("%d %s", code, raw)
	}
	for _, bad := range []any{
		[]map[string]string{{"prefix": "git push; rm", "mode": "ask"}},
		[]map[string]string{{"prefix": "", "mode": "ask"}},
		[]map[string]string{{"prefix": strings.Repeat("a", 81), "mode": "ask"}},
		[]map[string]string{{"prefix": "docker", "mode": "maybe"}},
	} {
		if code, _ := e.do(t, "PUT", "/api/settings/commands", bad); code != http.StatusBadRequest {
			t.Fatalf("accepted %v: %d", bad, code)
		}
	}
	if _, raw := e.do(t, "GET", "/api/settings/commands", nil); strings.TrimSpace(string(raw)) != "[]" {
		t.Fatal("an invalid request changed the list")
	}
	if code, _ := e.do(t, "PUT", "/api/settings/commands", []map[string]string{{"prefix": " docker ", "mode": "block"}}); code != http.StatusNoContent {
		t.Fatalf("%d", code)
	}
	e.do(t, "POST", "/api/settings/commands/reset", nil)

	p := e.createProject(t, t.TempDir())
	path := "/api/projects/" + strconv.FormatInt(p.ID, 10) + "/commands"
	e.do(t, "PUT", path, []map[string]string{{"prefix": "git", "mode": "block"}, {"prefix": "git status", "mode": "allow"}})
	_, raw = e.do(t, "GET", path, nil)
	var d struct {
		Effective []store.CommandRule `json:"effective"`
		Warnings  []string            `json:"warnings"`
	}
	json.Unmarshal(raw, &d)
	if len(d.Effective) != len(store.DefaultCommandRules)+2 || len(d.Warnings) != 1 {
		t.Fatalf("%s", raw)
	}
	// empty list and null clear the level; unknown project = 404
	if code, _ := e.do(t, "PUT", path, []map[string]string{}); code != http.StatusNoContent {
		t.Fatalf("empty list: %d", code)
	}
	if code, _ := e.do(t, "GET", "/api/projects/99999/commands", nil); code != http.StatusNotFound {
		t.Fatalf("unknown project: %d", code)
	}
	if code, _ := e.do(t, "POST", "/api/access/99999/allow-task", nil); code != http.StatusNotFound {
		t.Fatalf("unknown request: %d", code)
	}
}

func TestAccessCommandActionsAPI(t *testing.T) {
	e := setup(t)
	p := e.createProject(t, t.TempDir())
	w := e.addWorker(t, p.ID, "Rook")
	w.Tools = []string{"shell"}
	e.st.UpdateAgent(w)
	e.st.SetCommandRules(0, []store.CommandRule{{Prefix: "git push", Mode: store.CmdAsk}, {Prefix: "sudo", Mode: store.CmdBlock}})
	e.st.RecordAccessDenial(p.ID, w.ID, nil, "Bash", "git push origin main", "git push")
	e.st.RecordAccessDenial(p.ID, w.ID, nil, "Bash", "ls", "")
	reqs, _ := e.st.ListOpenAccessRequests(p.ID)
	cmdID, toolID := strconv.FormatInt(reqs[0].ID, 10), strconv.FormatInt(reqs[1].ID, 10)
	if code, _ := e.do(t, "POST", "/api/access/"+toolID+"/allow-task", nil); code != http.StatusConflict {
		t.Fatalf("tool request: %d", code)
	}
	if code, raw := e.do(t, "POST", "/api/access/"+cmdID+"/allow-project", nil); code != http.StatusNoContent {
		t.Fatalf("%d %s", code, raw)
	}
	if code, _ := e.do(t, "POST", "/api/access/"+cmdID+"/allow-project", nil); code != http.StatusConflict {
		t.Fatalf("closed request: %d", code)
	}
	_, raw := e.do(t, "GET", "/api/projects/"+strconv.FormatInt(p.ID, 10), nil)
	if strings.Contains(string(raw), `"prefix":"git push"`) {
		t.Fatal("the request stayed in Needs you")
	}
	// agent without Shell refused at sudo (Block): "Enable Shell" is no longer offered
	v := e.addWorker(t, p.ID, "Vera")
	e.st.RecordAccessDenial(p.ID, v.ID, nil, "Bash", "sudo ls", "")
	_, raw = e.do(t, "GET", "/api/projects/"+strconv.FormatInt(p.ID, 10), nil)
	if strings.Contains(string(raw), `"canEnableShell":true`) {
		t.Fatalf("Enable Shell offered for a blocked command: %s", raw)
	}
}

func TestDangersAPI(t *testing.T) {
	e := setup(t)
	var list []store.Danger
	get := func() {
		_, raw := e.do(t, "GET", "/api/settings/dangers", nil)
		list = nil
		if err := json.Unmarshal(raw, &list); err != nil {
			t.Fatal(err)
		}
	}
	get()
	if len(list) != len(store.Dangers) || len(list[0].Commands) == 0 {
		t.Fatalf("%+v", list)
	}
	if code, raw := e.do(t, "PUT", "/api/settings/dangers", append(list, store.Danger{Text: "Sends emails to customers", Mode: "ask"})); code != http.StatusNoContent {
		t.Fatalf("%d %s", code, raw)
	}
	get()
	own := list[len(list)-1]
	if !own.Own || own.Key == "" {
		t.Fatalf("%+v", own)
	}
	if code, _ := e.do(t, "PUT", "/api/settings/dangers", []store.Danger{{Text: "x", Mode: "ask"}}); code != http.StatusBadRequest {
		t.Fatal(code)
	}
	p := e.createProject(t, t.TempDir())
	path := "/api/projects/" + strconv.FormatInt(p.ID, 10)
	if code, raw := e.do(t, "PUT", path+"/dangers", []store.Danger{{Key: own.Key, Mode: "block"}}); code != http.StatusNoContent {
		t.Fatalf("%d %s", code, raw)
	}
	_, raw := e.do(t, "GET", path+"/commands", nil)
	if !strings.Contains(string(raw), `"projectDangers":[{"key":"`+own.Key) {
		t.Fatalf("%s", raw)
	}
	if code, _ := e.do(t, "PUT", "/api/projects/99999/dangers", []store.Danger{}); code != http.StatusNotFound {
		t.Fatal(code)
	}
	// the card: words first, then the exact command; Don't allow answers the agent
	w := e.addWorker(t, p.ID, "Rook")
	e.st.RecordDanger(p.ID, w.ID, nil, "npx prisma migrate reset", "data", "Empties the shop database", "the schema changed")
	_, raw = e.do(t, "GET", path, nil)
	if !strings.Contains(string(raw), `"danger":"Deletes, empties or resets a database or its data"`) || !strings.Contains(string(raw), `"effect":"Empties the shop database"`) {
		t.Fatalf("%s", raw)
	}
	reqs, _ := e.st.ListOpenAccessRequests(p.ID)
	if code, _ := e.do(t, "POST", "/api/access/"+strconv.FormatInt(reqs[0].ID, 10)+"/dismiss", nil); code != http.StatusNoContent {
		t.Fatal(code)
	}
	if notes, _ := e.st.Undelivered(w.ID); len(notes) != 1 || !strings.Contains(notes[0].Text, "did not allow") {
		t.Fatalf("%+v", notes)
	}
}
