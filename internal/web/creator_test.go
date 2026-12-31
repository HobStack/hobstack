package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hobstack/internal/appprefs"
	"hobstack/internal/mcp"
	"hobstack/internal/store"
)

func creatorOf(t *testing.T, e *env) *store.Project {
	t.Helper()
	ps, err := e.st.ListProjects()
	if err != nil {
		t.Fatal(err)
	}
	for i := range ps {
		if ps[i].Name == creatorName {
			return &ps[i]
		}
	}
	return nil
}

func TestSeedCreator(t *testing.T) {
	e := setup(t)
	for range 2 {
		if err := e.srv.SeedCreator(); err != nil {
			t.Fatal(err)
		}
	}
	p := creatorOf(t, e)
	if p == nil {
		t.Fatal("no creator project")
	}
	agents, _ := e.st.ListAgents(p.ID)
	tasks, _ := e.st.ListTasks(p.ID)
	if len(agents) != 1 || agents[0].Avatar == "" || len(tasks) != 2 || !tasks[0].Held || !tasks[1].Held || tasks[0].AssigneeID != agents[0].ID {
		t.Fatalf("%+v %+v", agents, tasks)
	}
	if chat, _ := e.st.ListMessages(agents[0].ID); len(chat) != 1 || chat[0].Author != agents[0].Name || !chat[0].Delivered {
		t.Fatalf("%+v", chat)
	}
	for _, task := range tasks { // the user says what they want before anything is made
		if !strings.Contains(task.Description, "asked first") {
			t.Errorf("%s does not ask first", task.Title)
		}
	}
	if !strings.Contains(agents[0].Instructions, "each its own ask_user call") {
		t.Error("the lead is not told to ask")
	}
	ref := filepath.Join(p.Folders[0].Path, "reference")
	for _, f := range []string{"themes.md", "mods.md", "examples/mod-hello/mod.json", "examples/theme-neon-night/theme.json"} {
		if _, err := os.Stat(filepath.Join(ref, filepath.FromSlash(f))); err != nil {
			t.Error(err)
		}
	}
	// the documentation follows the version; a deleted project stays deleted
	os.WriteFile(filepath.Join(ref, "mods.md"), []byte("old"), 0o644)
	if err := e.srv.SeedCreator(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(ref, "mods.md")); !strings.Contains(string(b), "propose_mod") {
		t.Fatal("mods.md was not brought up to date")
	}
	if err := e.st.DeleteProject(p.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.srv.SeedCreator(); err != nil || creatorOf(t, e) != nil {
		t.Fatalf("came back: %v", err)
	}
}

// beside other projects it brings no waiting tasks
func TestSeedCreatorBesideOthers(t *testing.T) {
	e := setup(t)
	e.createProject(t, t.TempDir())
	if err := e.srv.SeedCreator(); err != nil {
		t.Fatal(err)
	}
	p := creatorOf(t, e)
	if p == nil {
		t.Fatal("no creator project")
	}
	if tasks, _ := e.st.ListTasks(p.ID); len(tasks) != 0 {
		t.Fatalf("%+v", tasks)
	}
}

func TestCreatorMatchesDocs(t *testing.T) {
	for seed, doc := range map[string]string{"themes.md": "themes.md", "hello/main.js": "examples/mods/hello/main.js", "hello/mod.json": "examples/mods/hello/mod.json", "hello/style.css": "examples/mods/hello/style.css"} {
		a, err := creatorFS.ReadFile("seed/creator/" + seed)
		b, err2 := os.ReadFile("../../docs/" + doc)
		if err != nil || err2 != nil || string(a) != string(b) {
			t.Errorf("internal/web/seed/creator/%s is not docs/%s: copy it (%v %v)", seed, doc, err, err2)
		}
	}
}

func TestInstallTheme(t *testing.T) {
	e := themeEnv(t)
	dir := t.TempDir()
	p := e.createProject(t, dir)
	agents, _ := e.st.ListAgents(p.ID)
	theme := func(text string) {
		writeModFolder(t, dir, "themes/forest", map[string]string{"theme.json": `{"schema":2,"name":"Forest","colorScheme":"dark","vars":{"--text":"` + text + `"}}`})
	}
	theme("#ffffff")
	root := e.srv.prefsRoot()
	task := store.Task{ProjectID: p.ID, Title: "x", AssigneeID: agents[0].ID, ByUser: true}
	if err := e.st.CreateTask(&task); err != nil {
		t.Fatal(err)
	}
	alone := mcp.Caller{ProjectID: p.ID, AgentID: agents[0].ID}
	asked := alone
	asked.TaskID = task.ID

	if text, err := e.tm.InstallTheme(alone, "themes/forest", true); err != nil || !strings.Contains(text, "did not change") || appprefs.Load(root).Theme != "" {
		t.Fatalf("not asked for: %q %v", text, err)
	}
	if text, err := e.tm.InstallTheme(asked, "themes/forest", true); err != nil || !strings.Contains(text, "Updated") || appprefs.Load(root).Theme != "forest" {
		t.Fatalf("%q %v", text, err)
	}
	theme("nonsense(")
	if _, err := e.tm.InstallTheme(asked, "themes/forest", true); err == nil {
		t.Fatal("a broken theme was installed")
	}
	theme("#eeeeee")
	for _, bad := range []string{"", "../x", "themes/none"} {
		if _, err := e.tm.InstallTheme(asked, bad, false); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	// the user's own theme of that name is never replaced
	if err := e.st.SetThemeMaker("forest", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := e.tm.InstallTheme(asked, "themes/forest", false); err == nil || !strings.Contains(err.Error(), "pick another name") {
		t.Fatalf("%v", err)
	}
}
