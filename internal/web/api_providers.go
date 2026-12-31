package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"hobstack/internal/appprefs"
	"hobstack/internal/claudecli"
	"hobstack/internal/models"
)

// The AI providers: which ones agents may run on, and whether they are installed and signed in. For the start page
// (claude-setup.js), which asks for the main one, and Settings → AI providers (providers.js).

// providerUse: what the user chose about a provider.
type providerUse struct {
	On     bool `json:"on"`
	Agents int  `json:"agents"` // how many agents, in all projects, have one of its models
}

type claudeProvider struct {
	providerUse
	claudeStatus
}

type toolProvider struct {
	providerUse
	Available      bool                   `json:"available"` // agents can run on it on this system
	Found          bool                   `json:"found"`
	Path           string                 `json:"path,omitempty"`
	LoggedIn       bool                   `json:"loggedIn"`
	InstallCommand []string               `json:"installCommand"` // null = no installer HobStack can run here
	Install        claudecli.InstallState `json:"install"`
}

type providersStatus struct {
	Main   string         `json:"main"`
	Choose bool           `json:"choose"` // the start page asks for the main one now
	Claude claudeProvider `json:"claude"`
	Grok   toolProvider   `json:"grok"`
	Codex  toolProvider   `json:"codex"`
}

// prefs: app.json (the defaults in tests without an app).
func (s *Server) prefs() appprefs.Prefs {
	if s.app == nil {
		return appprefs.Prefs{}
	}
	return appprefs.Load(s.app.root)
}

func (s *Server) providersState(ctx context.Context) (providersStatus, error) {
	p := s.prefs()
	st := providersStatus{Main: p.Main()}
	st.Claude.On = p.On(appprefs.Claude)
	var err error
	if st.Claude.Agents, err = s.st.AgentsOn(appprefs.Claude); err != nil {
		return st, err
	}
	// asking the tools takes a second or two: all at once, and only the ones that are on
	var wg sync.WaitGroup
	if st.Claude.On {
		wg.Go(func() { st.Claude.claudeStatus = s.claudeState(ctx) })
	} else {
		st.Claude.Found = s.claude.find(s.claude.home) != ""
	}
	for id, tp := range map[string]*toolProvider{appprefs.Grok: &st.Grok, appprefs.Codex: &st.Codex} {
		t := s.tools[id]
		tp.On, tp.Available, tp.Path, tp.InstallCommand = p.On(id), t.available, t.find(t.home), t.installCmd
		tp.Found = tp.Path != ""
		tp.Install.Log = []string{}
		if t.install != nil {
			tp.Install = t.install.State()
		}
		if tp.Agents, err = s.st.AgentsOn(id); err != nil {
			break // after the ones already started
		}
		if tp.Found && tp.On {
			wg.Go(func() { tp.LoggedIn = t.isSignedIn(ctx) })
		}
	}
	wg.Wait()
	if err != nil {
		return st, err
	}
	if p.Provider == "" {
		// a new user chooses; somebody who already works with Claude Code is not asked
		projects, err := s.st.ListProjects()
		if err != nil {
			return st, err
		}
		st.Choose = len(projects) == 0 || !st.Claude.Found || !st.Claude.LoggedIn
	}
	s.syncHold() // a tool may have been installed since
	return st, nil
}

// syncHold stops new runs while no provider that is on is installed, and lets them start once one is.
func (s *Server) syncHold() {
	hold := !s.prefs().ProviderReady(func(id string) bool {
		if id == appprefs.Claude {
			return s.runs.Claude() != ""
		}
		t := s.tools[id]
		return t != nil && t.find(t.home) != ""
	})
	s.claude.mu.Lock()
	defer s.claude.mu.Unlock()
	if hold != s.claude.held {
		s.claude.held = hold
		s.team.Hold(hold)
	}
}

func (s *Server) providersAvailable(w http.ResponseWriter) bool {
	if s.claude == nil || s.tools == nil || s.app == nil {
		writeErr(w, http.StatusServiceUnavailable, "the setup is not available")
		return false
	}
	return true
}

func (s *Server) writeProviders(w http.ResponseWriter, r *http.Request) {
	st, err := s.providersState(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) getProviders(w http.ResponseWriter, r *http.Request) {
	if s.providersAvailable(w) {
		s.writeProviders(w, r)
	}
}

// putProviders chooses the main provider ({main}) or turns another one on or off ({provider, on}). Agents keep the
// model they have, so the old main provider stays on; only the start page's choice ({main, only}) leaves it off,
// unless agents use it.
func (s *Server) putProviders(w http.ResponseWriter, r *http.Request) {
	if !s.providersAvailable(w) {
		return
	}
	var in struct {
		Main     string `json:"main"`
		Only     bool   `json:"only"`
		Provider string `json:"provider"`
		On       bool   `json:"on"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	id := in.Main + in.Provider // exactly one of them
	if t := s.tools[id]; id != appprefs.Claude && t == nil {
		fail(w, badRequest("unknown provider"))
		return
	} else if t != nil && !t.available && (in.Main != "" || in.On) {
		fail(w, badRequest(t.name+" is not available on this system yet"))
		return
	}
	p := s.prefs()
	if in.Main != "" {
		for _, other := range append([]string{appprefs.Claude}, models.Tools...) {
			if other == in.Main || !p.On(other) {
				continue
			}
			keep := !in.Only
			if n, err := s.st.AgentsOn(other); err != nil {
				fail(w, err)
				return
			} else if n > 0 {
				keep = true
			}
			p.Provider = in.Main
			p.Turn(other, keep)
		}
		p.Provider = in.Main
		p.Turn(in.Main, false) // the main one is not in the list of the others
	} else {
		if !in.On {
			if p.Main() == in.Provider {
				fail(w, badRequest(models.ProviderName(id)+" is the main provider; make another one main first"))
				return
			}
			n, err := s.st.AgentsOn(in.Provider)
			if err != nil {
				fail(w, err)
				return
			}
			if n > 0 {
				writeErr(w, http.StatusConflict, fmt.Sprintf("%d of your agents run on %s; choose another model for them first", n, models.ProviderName(id)))
				return
			}
		}
		p.Provider = p.Main() // changing the others confirms it: the start page does not ask any more
		p.Turn(in.Provider, in.On)
	}
	if err := appprefs.Update(s.app.root, func(saved *appprefs.Prefs) { saved.Provider, saved.Providers = p.Provider, p.Providers }); err != nil {
		fail(w, err)
		return
	}
	models.SetProviders(p.Main(), p.Providers...)
	s.writeProviders(w, r)
}

// installTool runs the tool's official installer (only on a click in the UI).
func (s *Server) installTool(w http.ResponseWriter, r *http.Request) {
	t := s.tool(w, r, false)
	if t == nil {
		return
	}
	if t.install == nil {
		fail(w, badRequest("HobStack cannot install "+t.name+" on this system"))
		return
	}
	err := t.install.Start(t.ctx, func(error) { s.syncHold() })
	if errors.Is(err, claudecli.ErrRunning) {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	s.writeProviders(w, r)
}

// loginTool opens a terminal with the tool's login.
func (s *Server) loginTool(w http.ResponseWriter, r *http.Request) {
	t := s.tool(w, r, true)
	if t == nil {
		return
	}
	if err := t.login(t.find(t.home), "", "login"); err != nil {
		fail(w, badRequest(err.Error()))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
