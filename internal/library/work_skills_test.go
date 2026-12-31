package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hobstack/internal/store"
)

func workLine(lines []string) string {
	for _, l := range lines {
		if strings.HasPrefix(l, "Working skills:") {
			return l
		}
	}
	return ""
}

func TestBuildWorkSkills(t *testing.T) {
	st, lib, src := newEnv(t)
	p := project(t, st)
	add := func(name, by string) (store.LibraryItem, int64) {
		dir := filepath.Join(src, name)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: d\n---\nx\n"), 0o644)
		it := store.LibraryItem{Kind: store.KindSkill, Name: name, Description: "d", Status: store.ItemProposed, MadeBy: by}
		if err := st.AddLibraryItem(&it); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := lib.CopyProposal(it.ID, dir, []string{"SKILL.md"}); err != nil {
			t.Fatal(err)
		}
		v, err := lib.Publish(it.ID, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetLibraryDefault(it.ID, true); err != nil {
			t.Fatal(err)
		}
		return it, v.ID
	}
	add("planning", "You") // the user's own skill of that name: its description decides
	b, _ := lib.Build(p.ID)
	if l := workLine(b.TurnLines); l != "" {
		t.Fatalf("own skill: %q", l)
	}
	verify, _ := add("verify", WorkSkillsBy)
	debugging, version := add("debugging", WorkSkillsBy)
	b, _ = lib.Build(p.ID)
	l := workLine(b.TurnLines)
	i, j := strings.Index(l, "hobstack-library:debugging (a bug"), strings.Index(l, "hobstack-library:verify (before report_done")
	if i < 0 || j < i || strings.Contains(l, "planning") {
		t.Fatalf("%q", l)
	}
	// loaded at every start, or off in the project: not in the line
	if err := st.SetItemAlwaysLoad(verify.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := st.DisableInstall(p.ID, debugging.ID, version); err != nil {
		t.Fatal(err)
	}
	b, _ = lib.Build(p.ID)
	if l := workLine(b.TurnLines); l != "" {
		t.Fatalf("%q", l)
	}
}
