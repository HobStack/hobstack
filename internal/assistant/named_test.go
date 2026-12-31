package assistant

import (
	"strings"
	"testing"

	"hobstack/internal/store"
)

func TestNamedProjects(t *testing.T) {
	list := []store.Project{{ID: 1, Name: "Shop"}, {ID: 2, Name: "Shop Admin"}, {ID: 3, Name: "Știri"}}
	for text, want := range map[string]string{
		"how is @Shop Admin doing?": "Shop Admin",
		"@shop, then @Shop Admin":   "Shop,Shop Admin",
		"(@știri)":                  "Știri",
		"how is Shop doing?":        "",
		"@Shopping":                 "",
		"write to me@shop.example":  "",
		"@":                         "",
	} {
		var got []string
		for _, p := range namedProjects([]string{text}, list) {
			got = append(got, p.Name)
		}
		if strings.Join(got, ",") != want {
			t.Errorf("%q: %v, want %s", text, got, want)
		}
	}
}

func TestTurnSaysTheNamedProject(t *testing.T) {
	e := newEnv(t)
	p := store.Project{Name: "Shop Admin", Workdir: t.TempDir(), MaxParallel: 1}
	if _, err := e.st.CreateProject(&p); err != nil {
		t.Fatal(err)
	}
	if _, err := e.m.Send("how is @Shop Admin doing?", Page{}); err != nil {
		t.Fatal(err)
	}
	if got := e.f.specs[0].Prompt; !strings.Contains(got, "Named with @ by the user: Shop Admin (project id 1).") {
		t.Fatalf("turn: %s", got)
	}
}
