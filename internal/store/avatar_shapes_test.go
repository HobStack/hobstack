package store

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"hobstack/internal/avatars"
)

func TestNewLeadsHaveAnAvatar(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p := Project{Name: "A", Goal: "g", Workdir: t.TempDir()}
	lead, err := st.CreateProject(&p)
	if err != nil {
		t.Fatal(err)
	}
	q := Project{Name: "B", Goal: "g", Workdir: t.TempDir()}
	team, err := st.CreateProjectWithTeam(&q, []NewMember{{Agent: Agent{Name: "Mara", Model: "sonnet"}, Parent: -1, Reviewer: -1},
		{Agent: Agent{Name: "Otto", Model: "sonnet"}, Parent: 0, Reviewer: -1}})
	if err != nil {
		t.Fatal(err)
	}
	one, two := avatars.ShapeOf(lead.Avatar), avatars.ShapeOf(team[0].Avatar)
	if one == "" || two == "" || one == two {
		t.Fatalf("leads: %q %q", lead.Avatar, team[0].Avatar)
	}
	saved, _ := st.ListAgents(q.ID)
	for _, a := range saved {
		if (a.Name == "Mara" && a.Avatar != team[0].Avatar) || (a.Name == "Otto" && a.Avatar != "") {
			t.Fatalf("saved: %s %q", a.Name, a.Avatar)
		}
	}
}

func TestAvatarShapes(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sh := avatars.Shape{Name: "Blob", Parts: []avatars.Part{{Role: "body", D: "M1 1h9v9z", Fill: "#ffffff"}}}
	if err := avatars.Clean(&sh); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Blob", "Blob two"} { // the same drawing: one row, the last name
		sh.Name = name
		if err := st.AddAvatarShape(sh); err != nil {
			t.Fatal(err)
		}
	}
	list, err := st.ListAvatarShapes()
	if err != nil || len(list) != 1 || list[0].Name != "Blob two" || list[0].Parts[0].D != "M1 1h9v9z" {
		t.Fatalf("%v %+v", err, list)
	}
	p := Project{Name: "A", Goal: "g", Workdir: t.TempDir()}
	lead, err := st.CreateProject(&p)
	if err != nil {
		t.Fatal(err)
	}
	st.SetAgentAvatar(lead.ID, "bot:"+sh.ID+":#ffffff:#000000")
	var inUse ShapeError
	if err := st.DeleteAvatarShape(sh.ID); !errors.As(err, &inUse) || !strings.Contains(err.Error(), "Lead") {
		t.Fatalf("in use: %v", err)
	}
	st.SetAgentAvatar(lead.ID, "")
	if err := st.DeleteAvatarShape(sh.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteAvatarShape(sh.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("again: %v", err)
	}
}
