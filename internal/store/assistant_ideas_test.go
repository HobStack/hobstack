package store

import (
	"errors"
	"testing"
	"time"
)

func TestHabitsAndFacts(t *testing.T) {
	st := newStore(t)
	p := Project{Name: "Shop", Workdir: t.TempDir()}
	lead, err := st.CreateProject(&p)
	if err != nil {
		t.Fatal(err)
	}
	since := time.Now().Add(-time.Hour)
	if list, err := st.ActiveProjects(since); err != nil || len(list) != 0 {
		t.Fatalf("active before anything: %v %v", list, err)
	}
	for _, m := range []Message{
		{ProjectID: p.ID, AgentID: lead.ID, Author: AuthorUser, Kind: KindMsg, Text: "commit please"},
		{ProjectID: p.ID, AgentID: lead.ID, Author: AuthorUser, Kind: KindMsg, Text: "from the assistant", Via: "Kai"},
		{ProjectID: p.ID, AgentID: lead.ID, Author: lead.Name, Kind: KindMsg, Text: "done"},
	} {
		if err := st.AddMessage(&m); err != nil {
			t.Fatal(err)
		}
	}
	if list, err := st.ActiveProjects(since); err != nil || len(list) != 1 || list[0] != p.ID {
		t.Fatalf("active: %v %v", list, err)
	}
	h, err := st.Habits(p.ID, since, 10)
	if err != nil || len(h.Messages) != 1 || h.Messages[0] != "commit please" {
		t.Fatalf("only the user's own words: %+v %v", h, err)
	}

	f := Fact{ProjectID: p.ID, Text: "Deploys with rsync"}
	general := Fact{Text: "Wants short answers"}
	for _, x := range []*Fact{&f, &general} {
		if err := st.SaveFact(x); err != nil {
			t.Fatal(err)
		}
	}
	list, err := st.Facts()
	if err != nil || len(list) != 2 || list[0].ID != general.ID || list[1].Project != "Shop" {
		t.Fatalf("facts: %+v %v", list, err)
	}
	f.ID = 999
	if err := st.SaveFact(&f); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a deleted fact changed: %v", err)
	}
	// a deleted project takes its facts and suggestions along
	if err := st.AddIdea(&Idea{ProjectID: p.ID, Kind: IdeaSuggestion, Topic: "a", Title: "A"}); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteProject(p.ID); err != nil {
		t.Fatal(err)
	}
	ideas, _ := st.Ideas()
	if list, _ = st.Facts(); len(list) != 1 || len(ideas) != 0 {
		t.Fatalf("left behind: %+v %+v", list, ideas)
	}
}
