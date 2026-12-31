package web

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"hobstack/internal/store"
	"hobstack/internal/team"
)

func TestWorkGroup(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	stage := int64(4)
	for _, c := range []struct {
		name string
		task store.Task
		want string
	}{
		{"queued", store.Task{Status: store.StatusQueued}, "queued"},
		{"working", store.Task{Status: store.StatusInProgress}, "in_progress"},
		{"blocked", store.Task{Status: store.StatusBlocked}, "in_progress"},
		{"review", store.Task{Status: store.StatusReview}, "review"},
		{"own column", store.Task{Status: store.StatusInProgress, StageID: &stage}, "in_progress"},
		{"waits in own column", store.Task{Status: store.StatusQueued, StageID: &stage}, "in_progress"},
		{"review that kept its column", store.Task{Status: store.StatusReview, StageID: &stage}, "review"}, // as on the board
		{"done now", store.Task{Status: store.StatusDone, UpdatedAt: now.Add(-6 * 24 * time.Hour)}, "done"},
		{"done long ago", store.Task{Status: store.StatusDone, UpdatedAt: now.Add(-8 * 24 * time.Hour)}, ""},
		{"archived", store.Task{Status: store.StatusArchived}, ""},
	} {
		if got := workGroup(c.task, now); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestWorkChats(t *testing.T) {
	agents := []store.Agent{{ID: 1, Name: "Atlas"}, {ID: 2, Name: "Nico"}, {ID: 3, Name: "Mara"}}
	got := workChats(7, []team.RunInfo{
		{AgentID: 1, Via: "Kai", Request: "Read only:\n  how does it work? " + strings.Repeat("ș", 200)},
		{AgentID: 2, TaskID: 5, Request: "x"}, {AgentID: 3, CardID: 4}, {AgentID: 9},
		{AgentID: 2, Request: "what the user writes in the chat is not listed"},
	}, agents)
	if len(got) != 1 || got[0].AgentName != "Atlas" || got[0].ProjectID != 7 || !strings.HasPrefix(got[0].Text, "Read only: how does it work? ș") || len([]rune(got[0].Text)) != 161 {
		t.Errorf("%+v", got)
	}
}

func TestWorkAPI(t *testing.T) {
	e := setup(t)
	if code, raw := e.do(t, "GET", "/api/work", nil); code != http.StatusOK || !strings.Contains(string(raw), `"projects":[]`) || !strings.Contains(string(raw), `"tasks":[]`) {
		t.Fatalf("empty: %d %s", code, raw)
	}
	a := e.createProject(t, t.TempDir())
	_, raw := e.do(t, "POST", "/api/projects", map[string]any{"name": "Backend", "goal": "API", "workdir": t.TempDir()})
	var b struct{ ID int64 }
	json.Unmarshal(raw, &b)
	add := func(pid int64, title string) {
		lead := e.root(t, pid)
		if err := e.st.CreateTask(&store.Task{ProjectID: pid, Title: title, Description: "long secret text", AssigneeID: lead.ID, Status: store.StatusQueued}); err != nil {
			t.Fatal(err)
		}
	}
	add(a.ID, "First")
	time.Sleep(5 * time.Millisecond) // the order is by the time of the change
	add(b.ID, "Second")
	code, raw := e.do(t, "GET", "/api/work", nil)
	var got struct {
		Projects []struct {
			ID   int64
			Name string
		}
		Tasks []struct {
			ID, ProjectID                        int64
			Ref, Title, Status, Group, AgentName string
		}
	}
	if err := json.Unmarshal(raw, &got); err != nil || code != http.StatusOK {
		t.Fatalf("%d %v %s", code, err, raw)
	}
	if len(got.Projects) != 2 || len(got.Tasks) != 2 {
		t.Fatalf("%s", raw)
	}
	first := got.Tasks[0]
	if first.Title != "Second" || first.ProjectID != b.ID || first.Ref != "T-1" || first.Group != "queued" || first.AgentName != "Lead" {
		t.Errorf("first row: %+v", first)
	}
	if strings.Contains(string(raw), "long secret text") {
		t.Error("the description is sent")
	}
}

// yours: only the reviews the user decides, not the ones at a lead.
func TestWorkYours(t *testing.T) {
	e := setup(t)
	p := e.createProject(t, t.TempDir())
	lead := e.root(t, p.ID)
	for title, creator := range map[string]*int64{"Mine": nil, "The lead's": &lead.ID} {
		task := store.Task{ProjectID: p.ID, Title: title, AssigneeID: lead.ID, CreatorID: creator, ByUser: creator == nil, Status: store.StatusReview, ReviewStage: store.StageLead}
		if err := e.st.CreateTask(&task); err != nil {
			t.Fatal(err)
		}
		task.Status, task.ReviewStage = store.StatusReview, store.StageLead
		if err := e.st.SaveTask(&task); err != nil {
			t.Fatal(err)
		}
	}
	_, raw := e.do(t, "GET", "/api/work", nil)
	var got struct {
		Tasks []struct {
			Title string
			Yours bool
		}
	}
	if err := json.Unmarshal(raw, &got); err != nil || len(got.Tasks) != 2 {
		t.Fatal(err, string(raw))
	}
	for _, x := range got.Tasks {
		if x.Yours != (x.Title == "Mine") {
			t.Errorf("%+v", x)
		}
	}
}
