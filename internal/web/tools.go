package web

import (
	"context"
	"errors"
	"log"
	"slices"
	"sync"
	"time"

	"hobstack/internal/appprefs"
	"hobstack/internal/claudecli"
	"hobstack/internal/models"
	"hobstack/internal/runner"
)

// toolModelsFor: how long a list of models is used before asking the command again.
const toolModelsFor = time.Hour

// cliTool: a provider other than Claude Code (Grok, Codex): its command, sign-in and models. Asking the command takes a
// second or two, so the models are asked in the background and /api/info answers with what is known.
type cliTool struct {
	id         string
	name       string
	home       string
	ctx        context.Context // lives as long as the app
	installCmd []string        // nil = no installer HobStack can run here
	loginEnv   string          // the variable with the folder of a login
	available  bool            // agents can run on it on this system

	find func(home string) string
	// list asks which models an account has. dir = the folder of an account added in HobStack; "" = the machine's.
	list    func(ctx context.Context, bin, home, dir string) ([]runner.ToolModel, error)
	install *claudecli.Installer
	login   func(bin, env string, args ...string) error // opens a terminal; tests give another

	mu       sync.Mutex
	models   []runner.ToolModel
	asked    time.Time
	signedIn bool
}

// SetTools offers the providers other than Claude Code. ctx lives as long as the app.
func (s *Server) SetTools(ctx context.Context, home string) {
	s.tools = map[string]*cliTool{
		models.EngineGrok: {find: runner.FindGrok, installCmd: claudecli.GrokInstallCommand(), loginEnv: "GROK_HOME", available: true,
			list: func(ctx context.Context, bin, _, dir string) ([]runner.ToolModel, error) {
				return runner.GrokModels(ctx, bin, dir)
			}},
		models.EngineCodex: {find: runner.FindCodex, installCmd: claudecli.CodexInstallCommand(), loginEnv: "CODEX_HOME",
			available: runner.CodexAvailable(), list: runner.CodexModels},
	}
	for id, t := range s.tools {
		t.id, t.name, t.home, t.ctx = id, models.ProviderName(id), home, ctx
		t.login = claudecli.OpenLogin
		if t.installCmd != nil {
			t.install = claudecli.NewInstaller(t.installCmd)
		}
		t.refresh()
	}
}

// refresh asks again in the background when the list is old.
func (t *cliTool) refresh() {
	t.mu.Lock()
	old := t.asked.IsZero() || time.Since(t.asked) >= toolModelsFor
	if old {
		t.asked = time.Now()
	}
	t.mu.Unlock()
	if old {
		go t.ask(t.ctx)
	}
}

// ask lists the models now; it also says whether the user is signed in.
func (t *cliTool) ask(ctx context.Context) (signedIn bool) {
	bin := t.find(t.home)
	var list []runner.ToolModel
	var err error
	if bin != "" {
		list, err = t.list(ctx, bin, t.home, "")
	}
	gone := bin == "" || errors.Is(err, runner.ErrGrokSignedOut) || errors.Is(err, runner.ErrCodexSignedOut)
	if err != nil && !gone {
		log.Printf("%s models: %v", t.id, err) // the last known list stays
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if err == nil || gone {
		t.models, t.signedIn, t.asked = list, !gone, time.Now()
	}
	return t.signedIn
}

// isSignedIn: a yes is kept for a minute, a no is asked again (the start page waits for the login).
func (t *cliTool) isSignedIn(ctx context.Context) bool {
	t.mu.Lock()
	known := t.signedIn && time.Since(t.asked) < time.Minute
	t.mu.Unlock()
	return known || t.ask(ctx)
}

func (t *cliTool) modelList() []models.Model {
	t.refresh()
	t.mu.Lock()
	defer t.mu.Unlock()
	out := []models.Model{{ID: models.DefaultOf(t.id), Label: t.name + " (default)", Group: t.id}}
	for _, m := range t.models {
		out = append(out, models.Model{ID: t.id + "/" + m.Name, Label: m.Label + " (" + t.name + ")", Group: t.id})
	}
	return out
}

// models: the ones of the providers that are on, the main one's first.
func (s *Server) models() []models.Model {
	var out []models.Model
	for _, id := range s.providersOn() {
		if id == appprefs.Claude {
			out = append(out, models.All...)
		} else if t := s.tools[id]; t != nil {
			out = append(out, t.modelList()...)
		}
	}
	return out
}

// providersOn: the ids of the providers that are on, the main one first.
func (s *Server) providersOn() []string {
	p := s.prefs()
	return slices.Concat([]string{p.Main()}, p.Providers)
}
