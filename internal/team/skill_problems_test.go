package team

import (
	"strings"
	"testing"

	"hobstack/internal/library"
	"hobstack/internal/mcp"
	"hobstack/internal/runner"
	"hobstack/internal/store"
)

// addSkill puts a default, always-on (or not) skill in the Library.
func addSkill(t *testing.T, f *fixture, name string, always bool) store.LibraryItem {
	t.Helper()
	it := store.LibraryItem{Kind: store.KindSkill, Name: name, Description: "d", Status: store.ItemPublished}
	if err := f.st.AddLibraryItem(&it); err != nil {
		t.Fatal(err)
	}
	if err := f.st.AddLibraryVersion(&store.LibraryVersion{ItemID: it.ID, Dir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if err := f.st.SetLibraryDefault(it.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := f.st.SetItemAlwaysLoad(it.ID, always); err != nil {
		t.Fatal(err)
	}
	return it
}

func openSkillProblems(t *testing.T, f *fixture) []store.LiveSkillProblem {
	t.Helper()
	list, err := f.st.OpenSkillProblems(f.p.ID)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestSkillConflict(t *testing.T) {
	f := setup(t)
	a, b, d := addSkill(t, f, "caveman", true), addSkill(t, f, "ponytail", true), addSkill(t, f, "adhd", true)
	addSkill(t, f, "on-demand", false)
	c := mcp.Caller{ProjectID: f.p.ID, AgentID: f.lead.ID, IsRoot: true}
	for _, bad := range []struct {
		problem string
		skills  []string
		why     string
	}{{"conflict", []string{"caveman"}, "x"}, {"conflict", []string{"caveman", "caveman"}, "x"}, {"conflict", []string{"caveman", "on-demand"}, "x"},
		{"conflict", []string{"caveman", "nope"}, "x"}, {"conflict", []string{"caveman", "ponytail"}, " "}, {"other", []string{"caveman"}, "x"},
		{"not_useful", []string{"caveman", "ponytail"}, "x"}} {
		if _, err := f.tm.ReportSkillProblem(c, bad.problem, bad.skills, bad.why); err == nil {
			t.Errorf("accepted: %+v", bad)
		}
	}
	report := func(names ...string) string {
		t.Helper()
		text, err := f.tm.ReportSkillProblem(c, "conflict", names, "one drops the closing line,\n the other wants it")
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	report("hobstack-library:caveman", "ponytail", "adhd")
	list := openSkillProblems(t, f)
	if len(list) != 1 || len(list[0].Live) != 3 || !list[0].Live[0].Everywhere || strings.Contains(list[0].Why, "\n") {
		t.Fatalf("%+v", list)
	}
	if got := report("ponytail", "caveman"); !strings.Contains(got, "already told") || len(openSkillProblems(t, f)) != 1 {
		t.Errorf("told twice: %s", got)
	}
	// Stop: no longer always on, still installed; the other two stay on the card, then it closes
	id := list[0].ID
	if err := f.tm.StopProblemSkill(id, a.ID); err != nil {
		t.Fatal(err)
	}
	on, always, _ := f.st.ProjectSkills(f.p.ID)
	if _, ok := on[a.ID]; !ok || always[a.ID] || !always[b.ID] {
		t.Errorf("after Stop: %v %v", on, always)
	}
	if list = openSkillProblems(t, f); len(list) != 1 || len(list[0].Live) != 2 {
		t.Fatalf("%+v", list)
	}
	if err := f.tm.StopProblemSkill(id, d.ID); err != nil {
		t.Fatal(err)
	}
	if len(openSkillProblems(t, f)) != 0 {
		t.Error("still open")
	}
	if err := f.tm.KeepProblemSkills(id); err != store.ErrConflict {
		t.Errorf("decided twice: %v", err)
	}
	lines, _ := f.tm.skillTurn(f.p.ID, "", false)
	if len(lines) != 1 || !strings.Contains(lines[0], "caveman, adhd") {
		t.Errorf("the turn does not name the stopped skills: %q", lines)
	}
}

// Keep is the answer for every project; a report settled from Settings disappears.
func TestSkillProblemKeepAndSettings(t *testing.T) {
	f := setup(t)
	a := addSkill(t, f, "caveman", true)
	addSkill(t, f, "ponytail", true)
	laravel := addSkill(t, f, "laravel-rules", true)
	c := mcp.Caller{ProjectID: f.p.ID, AgentID: f.lead.ID, IsRoot: true}
	if _, err := f.tm.ReportSkillProblem(c, "conflict", []string{"caveman", "ponytail"}, "x"); err != nil {
		t.Fatal(err)
	}
	if err := f.tm.KeepProblemSkills(openSkillProblems(t, f)[0].ID); err != nil {
		t.Fatal(err)
	}
	other := store.Project{Name: "Other", Workdir: t.TempDir()}
	lead, err := f.st.CreateProject(&other)
	if err != nil {
		t.Fatal(err)
	}
	text, err := f.tm.ReportSkillProblem(mcp.Caller{ProjectID: other.ID, AgentID: lead.ID, IsRoot: true}, "conflict", []string{"ponytail", "caveman"}, "x")
	if err != nil || !strings.Contains(text, "keeps these skills") {
		t.Errorf("%s %v", text, err)
	}
	if _, err := f.tm.ReportSkillProblem(c, "not_useful", []string{"laravel-rules"}, "no PHP here"); err != nil {
		t.Fatal(err)
	}
	// of no use here: not also at odds with another one (Stop would stop it in the projects that need it)
	if _, err := f.tm.ReportSkillProblem(c, "conflict", []string{"ponytail", "laravel-rules"}, "x"); err != nil {
		t.Fatal(err)
	}
	if list := openSkillProblems(t, f); len(list) != 1 || list[0].Kind != store.SkillUnused {
		t.Errorf("%+v", list)
	}
	p := openSkillProblems(t, f)[0]
	if err := f.tm.StopProblemSkill(p.ID, a.ID); err != store.ErrNotFound {
		t.Errorf("a skill that is not on the card: %v", err)
	}
	if err := f.tm.StopProblemSkill(p.ID, laravel.ID); err != nil {
		t.Fatal(err)
	}
	if on, _, _ := f.st.ProjectSkills(f.p.ID); len(on) != 2 {
		t.Errorf("not turned off here: %v", on)
	}
	if on, always, _ := f.st.ProjectSkills(other.ID); len(on) != 3 || !always[laravel.ID] {
		t.Errorf("turned off in another project too: %v", on)
	}
	if _, err := f.tm.ReportSkillProblem(c, "not_useful", []string{"caveman"}, "x"); err != nil {
		t.Fatal(err)
	}
	if err := f.st.DisableInstall(f.p.ID, a.ID, 1); err != nil {
		t.Fatal(err)
	}
	if len(openSkillProblems(t, f)) != 0 {
		t.Error("settled in Settings, still shown")
	}
}

// The root agent is asked to check the skills once; again only after they change. The others never are.
func TestSkillCheckOnce(t *testing.T) {
	f := setup(t)
	f.tm.SetLibrary(library.New(t.TempDir(), f.st))
	addSkill(t, f, "caveman", true)
	run := func(status string) bool {
		t.Helper()
		f.tm.UserMessage(f.lead.ID, "hi", nil)
		mustReconcile(t, f)
		r := f.fs.last(t, f.lead)
		f.fs.finish(r.ID, runner.Outcome{Status: status, Result: "ok", SessionID: "s"})
		return strings.Contains(r.Prompt, "report_skill_problem")
	}
	if !run(store.RunFailed) {
		t.Error("not asked")
	}
	if !run(store.RunDone) {
		t.Error("a failed run did not check: ask again")
	}
	if run(store.RunDone) {
		t.Error("asked twice for the same skills")
	}
	addSkill(t, f, "ponytail", true)
	if !run(store.RunDone) {
		t.Error("new skill: not asked")
	}
	if lines, check := f.tm.skillTurn(f.p.ID, "new@1 ", false); len(lines) != 0 || check != "" {
		t.Error("an agent with a boss was asked")
	}
}
