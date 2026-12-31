//go:build !windows

package web

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"hobstack/internal/appprefs"
	"hobstack/internal/models"
	"hobstack/internal/runner"
	"hobstack/internal/store"
)

// Only Grok on the machine: the start page asks, and choosing Grok is enough for the runs to start.
func TestWorkWithGrokOnly(t *testing.T) {
	e := setup(t)
	home, root := t.TempDir(), t.TempDir()
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("GROK_HOME", "")
	defer models.SetProviders(models.EngineClaude)
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "grok"), []byte("#!/bin/sh\necho '  * grok-4.7 (default)'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	e.srv.SetApp("", home, root, "", func() {})
	e.srv.SetClaude(context.Background(), home, true)
	e.srv.claude.find = func(string) string { return "" }
	e.srv.SetTools(context.Background(), home)
	e.srv.runs.SetClaude("")

	st, err := e.srv.providersState(context.Background())
	if err != nil || !st.Choose || st.Claude.Found || !st.Grok.Found || !e.srv.claude.held {
		t.Fatalf("before the choice: %+v, held %v, %v", st, e.srv.claude.held, err)
	}
	if code, body := e.srv.InternalDo("PUT", "/api/providers", map[string]any{"main": "openrouter"}); code != 400 {
		t.Fatalf("unknown tool: %d %s", code, body)
	}
	if code, body := e.srv.InternalDo("PUT", "/api/providers", map[string]any{"main": "grok", "only": true}); code != 200 {
		t.Fatalf("choose grok: %d %s", code, body)
	}
	if e.srv.claude.held || appprefs.Load(root).Provider != "grok" || models.Default() != models.DefaultOf(models.EngineGrok) {
		t.Fatal("the choice does not apply")
	}
	if st, _ = e.srv.providersState(context.Background()); st.Choose || !st.Grok.LoggedIn || st.Claude.On || st.Main != "grok" {
		t.Fatalf("after the choice: %+v", st)
	}
	for _, m := range e.srv.models() {
		if m.Group != models.EngineGrok {
			t.Errorf("a Claude model is offered: %s", m.ID)
		}
	}
	// signed out: grok still exits with 0
	e.srv.tools["grok"].list = func(context.Context, string, string, string) ([]runner.ToolModel, error) {
		return nil, runner.ErrGrokSignedOut
	}
	if e.srv.tools["grok"].ask(context.Background()) {
		t.Error("signed out counts as signed in")
	}
}

func TestTurnProvidersOnAndOff(t *testing.T) {
	e := setup(t)
	root := t.TempDir()
	t.Setenv("GROK_HOME", "")
	defer models.SetProviders(models.EngineClaude)
	e.srv.SetApp("", root, root, "", func() {})
	e.srv.SetClaude(context.Background(), root, true)
	e.srv.SetTools(context.Background(), root)
	put := func(body map[string]any, want int) {
		t.Helper()
		if code, res := e.srv.InternalDo("PUT", "/api/providers", body); code != want {
			t.Fatalf("%v: %d %s", body, code, res)
		}
	}
	put(map[string]any{"provider": "claude", "on": false}, 400) // the main one
	put(map[string]any{"provider": "grok", "on": true}, 200)
	if p := appprefs.Load(root); !p.On("grok") || p.Main() != "claude" {
		t.Fatalf("%+v", p)
	}
	put(map[string]any{"main": "grok"}, 200) // Claude stays on
	if p := appprefs.Load(root); p.Main() != "grok" || !p.On("claude") {
		t.Fatalf("%+v", p)
	}
	p := store.Project{Name: "P", Workdir: root}
	if _, err := e.st.CreateProjectWithTeam(&p, []store.NewMember{{Agent: store.Agent{Name: "Ana", Role: "Dev", Model: "opus"}, Parent: -1, Reviewer: -1}}); err != nil {
		t.Fatal(err)
	}
	put(map[string]any{"provider": "claude", "on": false}, 409) // an agent runs on it
	put(map[string]any{"main": "grok", "only": true}, 200)
	if p := appprefs.Load(root); !p.On("claude") {
		t.Fatal("the choice turned off a provider that agents use")
	}
}

func TestGrokAccountsAPI(t *testing.T) {
	e := setup(t)
	home := t.TempDir()
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("GROK_HOME", "")
	e.st.Root = home
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	// signed in only where its login wrote auth.json
	fake := "#!/bin/sh\n[ -f \"$GROK_HOME/auth.json\" ] && echo '  * grok-4.7 (default)' || echo 'You are not authenticated.'\n"
	if err := os.WriteFile(filepath.Join(bin, "grok"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	e.srv.SetApp("", home, t.TempDir(), "", func() {})
	e.srv.SetClaude(context.Background(), home, true)
	e.srv.SetTools(context.Background(), home)
	var opened string
	e.srv.tools["grok"].login = func(_, env string, _ ...string) error { opened = env; return nil }

	if code, body := e.srv.InternalDo("POST", "/api/providers/grok/accounts", map[string]string{"name": "Work"}); code != 201 {
		t.Fatalf("add: %d %s", code, body)
	}
	a, err := e.st.ToolAccount("grok", 1)
	if err != nil || opened != "GROK_HOME="+a.Dir {
		t.Fatalf("the login opened for %q, account %+v, %v", opened, a, err)
	}
	if e.srv.tools["grok"].accountSignedIn(context.Background(), a) {
		t.Error("signed in before the login")
	}
	if err := os.WriteFile(filepath.Join(a.Dir, "auth.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !e.srv.tools["grok"].accountSignedIn(context.Background(), a) {
		t.Error("not signed in after the login")
	}
	if code, body := e.srv.InternalDo("DELETE", "/api/providers/grok/accounts/1", nil); code != 204 {
		t.Fatalf("delete: %d %s", code, body)
	}
	if _, err := os.Stat(a.Dir); !os.IsNotExist(err) {
		t.Error("the sign-in stays after Delete")
	}
}

// The same routes serve Codex; a provider that cannot run here, or does not exist, is refused.
func TestCodexProvider(t *testing.T) {
	e := setup(t)
	home := t.TempDir()
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("CODEX_HOME", "")
	e.st.Root = home
	defer models.SetProviders(models.EngineClaude)
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	e.srv.SetApp("", home, root, "", func() {})
	e.srv.SetClaude(context.Background(), home, true)
	e.srv.SetTools(context.Background(), home)
	codex := e.srv.tools["codex"]
	codex.login = func(string, string, ...string) error { return nil }
	do := func(method, path string, body any, want int) {
		t.Helper()
		if code, res := e.srv.InternalDo(method, path, body); code != want {
			t.Fatalf("%s %s: %d %s", method, path, code, res)
		}
	}
	do("POST", "/api/providers/openrouter/accounts", map[string]string{"name": "Work"}, 404)
	do("POST", "/api/providers/codex/accounts", map[string]string{"name": "Work"}, 201)
	do("POST", "/api/providers/codex/login", nil, 204)
	if _, err := e.srv.toolAccounts(store.ToolAccounts{"grok": 1}); err == nil {
		t.Error("a Codex account was taken as a Grok one")
	}
	if got, err := e.srv.toolAccounts(store.ToolAccounts{"grok": 0, "codex": 1}); err != nil || len(got) != 1 {
		t.Errorf("%v, %v", got, err)
	}
	codex.available = false
	do("PUT", "/api/providers", map[string]any{"main": "codex"}, 400)
	codex.available = true
	do("PUT", "/api/providers", map[string]any{"main": "codex", "only": true}, 200)
	if p := appprefs.Load(root); p.Main() != "codex" || models.Default() != "codex/default" {
		t.Fatalf("%+v, default %s", p, models.Default())
	}
}
