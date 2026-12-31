package assistant

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"hobstack/internal/library"
	"hobstack/internal/runner"
	"hobstack/internal/store"
)

type ownRun struct {
	allow, deny  []string
	servers      map[string]any
	config, turn string
	plugin       string
}

func readRun(t *testing.T, s runner.Spec) ownRun {
	t.Helper()
	after := func(flag string) string {
		if i := slices.Index(s.Args, flag); i >= 0 {
			return s.Args[i+1]
		}
		return ""
	}
	var set struct {
		Permissions struct{ Allow, Deny []string } `json:"permissions"`
	}
	_ = json.Unmarshal([]byte(after("--settings")), &set)
	out := ownRun{allow: set.Permissions.Allow, deny: set.Permissions.Deny, config: after("--mcp-config"), plugin: after("--plugin-dir"), turn: s.Prompt}
	raw := []byte(out.config)
	if !strings.HasPrefix(out.config, "{") {
		raw, _ = os.ReadFile(out.config)
	}
	var cfg struct {
		Servers map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	out.servers = cfg.Servers
	return out
}

func ownEnv(t *testing.T) (*env, *library.Lib) {
	e := newEnv(t)
	lib := library.New(filepath.Join(t.TempDir(), "library"), e.st)
	e.m.d.Library, e.m.d.HookExe = lib, "/bin/hobstack"
	it := store.LibraryItem{Kind: store.KindMCP, Name: "gitea", Description: "d", Status: store.ItemProposed, Transport: "local", Command: "gitea-mcp", Secrets: []string{"TOKEN"}}
	if err := e.st.AddLibraryItem(&it); err != nil {
		t.Fatal(err)
	}
	dir, _ := lib.NewStaging()
	if _, err := lib.AdoptStaged(dir, it.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.PublishSkipTest(it.ID, ""); err != nil {
		t.Fatal(err)
	}
	_ = e.st.SetAssistantItem(it.ID, true)
	_ = e.st.SetAssistantSecret(it.ID, "TOKEN", "s3cret")
	_ = e.st.SetAssistantTools(it.ID, []store.AssistantTool{{Name: "list", Reads: true}, {Name: "create"}, {Name: "remove"}}, "")
	_ = e.st.SetAssistantAllowed(it.ID, []string{"create"})
	return e, lib
}

func TestRunHasItsOwnServers(t *testing.T) {
	e, lib := ownEnv(t)
	if _, err := e.m.Send("what is new in Gitea?", Page{}); err != nil {
		t.Fatal(err)
	}
	r := readRun(t, e.f.specs[0])
	if r.servers["gitea"] == nil || r.servers["team"] == nil {
		t.Fatalf("servers = %v", r.servers)
	}
	if strings.Contains(strings.Join(e.f.specs[0].Args, " ")+r.turn, "s3cret") {
		t.Error("the key is on the command line or in the turn")
	}
	for _, name := range []string{"mcp__gitea__list", "mcp__gitea__create"} {
		if !slices.Contains(r.allow, name) {
			t.Errorf("%s is not allowed", name)
		}
	}
	if !slices.Contains(r.deny, "mcp__gitea__remove") || slices.Contains(r.allow, "mcp__gitea") {
		t.Errorf("allow %v deny %v", r.allow, r.deny)
	}
	if !slices.Contains(r.deny, "Skill") || !strings.Contains(r.turn, "gitea") {
		t.Errorf("deny %v, turn %q", r.deny, r.turn)
	}
	e.f.finish(0, runner.Outcome{Status: "done", Result: "ok"})
	if left, _ := os.ReadDir(lib.RunDir()); len(left) != 0 {
		t.Error("the file with the keys was left behind")
	}
}

// Nobody wrote: it may read there, not change anything.
func TestWokenRunOnlyReadsOutside(t *testing.T) {
	e, _ := ownEnv(t)
	x := e.m.ownThings(&run{id: "a", woken: true}, e.prefs)
	if !slices.Equal(x.allow, []string{"mcp__gitea__list"}) || !slices.Contains(x.deny, "mcp__gitea__create") {
		t.Errorf("%+v", x)
	}
	if x := e.m.ownThings(&run{id: "b", look: true}, e.prefs); x.config != "" || len(x.allow) != 0 {
		t.Errorf("a look: %+v", x)
	}
}

func TestRunHasItsOwnSkills(t *testing.T) {
	e, lib := ownEnv(t)
	it := store.LibraryItem{Kind: store.KindSkill, Name: "notes", Description: "Takes notes", Status: store.ItemProposed}
	if err := e.st.AddLibraryItem(&it); err != nil {
		t.Fatal(err)
	}
	dir, _, _, err := lib.WriteStaged(store.KindSkill, []library.TextFile{{Path: "SKILL.md", Content: "---\nname: notes\ndescription: Takes notes\n---\nWrite."}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.AdoptStaged(dir, it.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.PublishSkipTest(it.ID, ""); err != nil {
		t.Fatal(err)
	}
	_ = e.st.SetAssistantItem(it.ID, true)
	_, _ = e.m.Send("/notes buy milk", Page{})
	r := readRun(t, e.f.specs[0])
	if !strings.HasSuffix(r.turn, library.RequestedLine([]string{"hobstack-library:notes"})) {
		t.Errorf("the skill called with / is not asked for: %s", r.turn)
	}
	if !strings.Contains(strings.Join(e.f.specs[0].Args, " "), "skill-check || exit 2") {
		t.Error("the user's own Claude Code skills are not kept out")
	}
	if r.plugin == "" || slices.Contains(r.deny, "Skill") || slices.Contains(r.allow, "Skill") || slices.Contains(r.deny, "Read") {
		t.Errorf("plugin %q allow %v deny %v", r.plugin, r.allow, r.deny)
	}
	if !slices.ContainsFunc(r.allow, func(a string) bool {
		return strings.HasPrefix(a, "Read(") && strings.Contains(a, filepath.ToSlash(filepath.Base(r.plugin)))
	}) {
		t.Errorf("it cannot read the skill's own files: %v", r.allow)
	}
	// "/" on something that is not a skill of its own is only text
	e.f.done[e.f.specs[0].ID](runner.Outcome{})
	_, _ = e.m.Send("/other hi", Page{})
	if r := readRun(t, e.f.specs[len(e.f.specs)-1]); strings.Contains(r.turn, "The user asked for these skills") {
		t.Errorf("%s", r.turn)
	}
}
