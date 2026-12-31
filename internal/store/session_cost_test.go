package store

import (
	"math"
	"path/filepath"
	"testing"
)

func sameUSD(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestSessionCost(t *testing.T) {
	s := newStore(t)
	for _, c := range []struct {
		session     string
		total, want float64
	}{
		{"a", 2, 2},     // a new conversation
		{"a", 2.5, 0.5}, // resumed: claude reports all of it again
		{"b", 1, 1},     // another one in between
		{"a", 2.5, 0},   // nothing new
		{"a", 0, 0},     // failed before it cost anything: the total known stays
		{"a", 3, 0.5},   //
		{"a", 2.9, 0},   // resumed from a little before its end: what it added is not known
		{"a", 0.4, 0.4}, // counted from zero again
		{"a", 0.6, 0.2}, //
		{"", 5, 5},      // no conversation known
		{"", 6, 6},
	} {
		got, err := s.SessionCost(c.session, c.total)
		if err != nil || !sameUSD(got, c.want) {
			t.Errorf("%q %v: %v %v, want %v", c.session, c.total, got, err, c.want)
		}
	}
}

// The runs saved before 071 carry the conversation's total; the migration leaves on each what it added.
func TestMigrationRunCosts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	p, a := newProject(t, s)
	b := Agent{ProjectID: p.ID, Name: "Second"}
	if err := s.CreateAgent(&b); err != nil {
		t.Fatal(err)
	}
	costs := []struct {
		id    string
		agent int64
		cost  any
	}{{"r1", a.ID, 1.0}, {"r2", b.ID, 10.0}, {"r3", a.ID, 1.5}, {"r4", a.ID, 0.0}, {"r5", a.ID, nil}, {"r6", a.ID, 4.0}, {"r7", a.ID, 0.5}, {"r8", b.ID, 10.25},
		// a short conversation in between, then back to the first; resumed from a little before its end; a new one
		{"r9", b.ID, 0.5}, {"r10", b.ID, 60.0}, {"r11", b.ID, 0.25}, {"r12", b.ID, 60.5}, {"r13", b.ID, 60.25}, {"r14", b.ID, 1.0}, {"r15", b.ID, 1.25}}
	for _, c := range costs {
		if err := s.CreateRun(&Run{ID: c.id, AgentID: c.agent}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(`UPDATE runs SET status = 'done', cost_usd = ? WHERE id = ?`, c.cost, c.id); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{`UPDATE agents SET session_id = 'sess-b' WHERE id = ` + itoa(b.ID), `DROP TABLE session_costs`, `DROP TABLE skill_problems`, `DROP TABLE skill_checks`, `PRAGMA user_version = 70`} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for id, want := range map[string]float64{"r1": 1, "r2": 10, "r3": 0.5, "r4": 0, "r5": 0, "r6": 2.5, "r7": 0.5, "r8": 0.25,
		"r9": 0.5, "r10": 49.75, "r11": 0.25, "r12": 0.5, "r13": 0.25, "r14": 1, "r15": 0.25} {
		if r, err := s.GetRun(id); err != nil || !sameUSD(r.CostUSD, want) {
			t.Errorf("%s: %v %v, want %v", id, r.CostUSD, err, want)
		}
	}
	if total, _, err := s.ProjectUsage(p.ID); err != nil || !sameUSD(total, 67.25) {
		t.Errorf("total %v %v", total, err)
	}
	// the conversation that goes on is not counted from the start again
	if got, err := s.SessionCost("sess-b", 2); err != nil || !sameUSD(got, 0.75) {
		t.Errorf("going on: %v %v", got, err)
	}
}
