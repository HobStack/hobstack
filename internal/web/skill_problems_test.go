package web

import (
	"encoding/json"
	"testing"

	"hobstack/internal/mcp"
	"hobstack/internal/store"
)

// report_skill_problem -> Needs you (the project, its count, GET /api/needs) -> Stop / Keep
func TestSkillProblemsAPI(t *testing.T) {
	e, p, _, lead := modProjectEnv(t)
	ids := map[string]int64{}
	for _, name := range []string{"caveman", "ponytail", "laravel-rules"} {
		it := store.LibraryItem{Kind: store.KindSkill, Name: name, Status: store.ItemPublished}
		if err := e.st.AddLibraryItem(&it); err != nil {
			t.Fatal(err)
		}
		if err := e.st.AddLibraryVersion(&store.LibraryVersion{ItemID: it.ID, Dir: t.TempDir()}); err != nil {
			t.Fatal(err)
		}
		if err := e.st.SetLibraryDefault(it.ID, true); err != nil {
			t.Fatal(err)
		}
		if err := e.st.SetItemAlwaysLoad(it.ID, true); err != nil {
			t.Fatal(err)
		}
		ids[name] = it.ID
	}
	c := mcp.Caller{ProjectID: p.ID, AgentID: lead.ID, IsRoot: true}
	if _, err := e.tm.ReportSkillProblem(c, "conflict", []string{"caveman", "ponytail"}, "one drops the closing line"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.tm.ReportSkillProblem(c, "not_useful", []string{"laravel-rules"}, "no PHP here"); err != nil {
		t.Fatal(err)
	}
	open := func() []skillProblemView {
		t.Helper()
		var d struct {
			SkillProblems []skillProblemView `json:"skillProblems"`
		}
		code, raw := e.do(t, "GET", "/api/projects/"+itoa(p.ID), nil)
		if err := json.Unmarshal(raw, &d); code != 200 || err != nil {
			t.Fatalf("%d %s", code, raw)
		}
		return d.SkillProblems
	}
	list := open()
	if len(list) != 2 || list[0].Title != "caveman and ponytail contradict each other" || list[0].AgentName != lead.Name ||
		len(list[0].Skills) != 2 || list[1].Title != "laravel-rules is of no use in this project" {
		t.Fatalf("%+v", list)
	}
	path := "/api/skill-problems/" + itoa(list[0].ID)
	if code, raw := e.do(t, "POST", path+"/stop", map[string]any{"itemId": ids["laravel-rules"]}); code != 404 {
		t.Errorf("a skill of another card: %d %s", code, raw)
	}
	if code, raw := e.do(t, "POST", path+"/stop", map[string]any{"itemId": ids["caveman"]}); code != 204 {
		t.Fatalf("%d %s", code, raw)
	}
	if code, _ := e.do(t, "POST", path+"/keep", nil); code != 409 {
		t.Errorf("decided twice: %d", code)
	}
	if code, raw := e.do(t, "POST", "/api/skill-problems/"+itoa(list[1].ID)+"/keep", nil); code != 204 {
		t.Fatalf("%d %s", code, raw)
	}
	if left := open(); len(left) != 0 {
		t.Errorf("%+v", left)
	}
}
