package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hobstack/internal/store"
)

func TestUserOnlyFrontMatter(t *testing.T) {
	for in, want := range map[string]string{
		"---\nname: a\ndisable-model-invocation: true\nlicense: MIT\n---\nx\n": "---\nname: a\nlicense: MIT\n---\nx\n",
		"---\r\ndisable-model-invocation: \"True\" # me\r\nname: a\r\n---\r\n": "---\r\nname: a\r\n---\r\n",
		"---\nname: a\ndisable-model-invocation: false\n---\nx\n":              "",
		"---\nname: a\n---\ndisable-model-invocation: true\n":                  "",
		"---\nmetadata:\n  disable-model-invocation: true\n---\n":              "",
		"disable-model-invocation: true\n":                                     "",
		"":                                                                     "",
	} {
		out, ok := userOnly(in)
		if ok != (want != "") || ok && out != want || !ok && out != in {
			t.Errorf("%q -> %q %v", in, out, ok)
		}
	}
}

// a skill only the user may start still loads when they ask for it, or chose Always load
func TestBuildUserOnlySkill(t *testing.T) {
	st, lib, src := newEnv(t)
	p := project(t, st)
	dir := filepath.Join(src, "focus")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: focus\ndescription: d\ndisable-model-invocation: true\n---\nx\n"), 0o644)
	it := store.LibraryItem{Kind: store.KindSkill, Name: "focus", Description: "d", Status: store.ItemProposed}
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
	st.SetLibraryDefault(it.ID, true)
	only := func(b Build) bool {
		return strings.Contains(strings.Join(b.TurnLines, "\n"), "only when the user asks")
	}
	for range 2 { // built, then reused
		b, err := lib.Build(p.ID)
		if err != nil {
			t.Fatal(err)
		}
		text, _ := os.ReadFile(filepath.Join(b.PluginDir, "skills", "focus", "SKILL.md"))
		if len(text) == 0 || strings.Contains(string(text), userOnlyKey) || !only(b) {
			t.Fatalf("%s\n%v", text, b.TurnLines)
		}
	}
	st.SetItemAlwaysLoad(it.ID, true)
	if b, _ := lib.Build(p.ID); only(b) || alwaysLine(b.TurnLines) == "" {
		t.Fatalf("%v", b.TurnLines)
	}
	if text, _ := os.ReadFile(filepath.Join(v.Dir, "SKILL.md")); !strings.Contains(string(text), userOnlyKey) {
		t.Fatal("the Library's own file changed")
	}
}
