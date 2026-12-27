package store

import "testing"

func TestRunnerIDMigrationAndDefaults(t *testing.T) {
	s := newStore(t)
	p := Project{Name: "Api", Goal: "g", Workdir: t.TempDir()}
	lead, err := s.CreateProject(&p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetProject(p.ID)
	if err != nil || got.RunnerID != "claude" {
		t.Fatalf("project runner = %q %v", got.RunnerID, err)
	}
	if lead.RunnerID != "" {
		t.Fatalf("lead should inherit, got %q", lead.RunnerID)
	}
	if EffectiveRunner(got, lead) != "claude" {
		t.Fatal("inherit")
	}
	got.RunnerID = "opencode"
	if err := s.UpdateProject(got); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetProject(p.ID)
	if got.RunnerID != "opencode" {
		t.Fatalf("after update: %q", got.RunnerID)
	}
	lead.RunnerID = "claude"
	lead.Model = "sonnet"
	if err := s.UpdateAgent(lead); err != nil {
		t.Fatal(err)
	}
	a, _ := s.GetAgent(lead.ID)
	if a.RunnerID != "claude" || EffectiveRunner(got, a) != "claude" {
		t.Fatalf("agent override: %+v effective=%s", a, EffectiveRunner(got, a))
	}
}

func TestClearSessionsOnRunnerSwitch(t *testing.T) {
	s := newStore(t)
	p := Project{Name: "Api", Goal: "g", Workdir: t.TempDir()}
	lead, err := s.CreateProject(&p)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSessionRunner(lead.ID, "sess-1", "hash", "claude"); err != nil {
		t.Fatal(err)
	}
	task := Task{ProjectID: p.ID, Title: "T", AssigneeID: lead.ID}
	if err := s.CreateTask(&task); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTaskSessionRunner(task.ID, lead.ID, "sess-t", "h", "claude"); err != nil {
		t.Fatal(err)
	}
	if err := s.ClearProjectSessions(p.ID); err != nil {
		t.Fatal(err)
	}
	a, _ := s.GetAgent(lead.ID)
	if a.SessionID != "" || a.SessionRunner != "" {
		t.Fatalf("chat session left: %+v", a)
	}
	sid, _, err := s.TaskSession(task.ID, lead.ID)
	if err != nil || sid != "" {
		t.Fatalf("task session left: %q %v", sid, err)
	}
}

func TestCreateRunStoresRunner(t *testing.T) {
	s := newStore(t)
	p := Project{Name: "Api", Goal: "g", Workdir: t.TempDir()}
	lead, _ := s.CreateProject(&p)
	r := Run{ID: "run-oc", AgentID: lead.ID, RunnerID: "opencode"}
	if err := s.CreateRun(&r); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetRun("run-oc")
	if err != nil || got.RunnerID != "opencode" {
		t.Fatalf("%+v %v", got, err)
	}
}
