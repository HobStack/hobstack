package store

import "testing"

// One unseen notice per agent: a new one replaces it, and seeing it removes it.
func TestNotices(t *testing.T) {
	s := newStore(t)
	p := Project{Name: "Shop"}
	lead, err := s.CreateProject(&p)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"Building", "The image is ready"} {
		if err := s.SetNotice(lead.ID, text); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.ListNotices(0)
	if err != nil || len(list) != 1 || list[0].Text != "The image is ready" || list[0].AgentName != lead.Name || list[0].Project != "Shop" || list[0].CreatedAt.IsZero() {
		t.Fatalf("%v %+v", err, list)
	}
	if other, _ := s.ListNotices(p.ID + 1); len(other) != 0 {
		t.Fatalf("another project's: %+v", other)
	}
	if seen, err := s.SeeNotice(lead.ID); err != nil || !seen {
		t.Fatalf("%v %v", seen, err)
	}
	if seen, _ := s.SeeNotice(lead.ID); seen {
		t.Fatal("seen twice")
	}
}
