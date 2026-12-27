package web

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"hobstack/internal/runner/opencode"
)

// opencodeSetup: OpenCode on the machine. The UI installs it from Settings, the start page and the runner picker.
type opencodeSetup struct {
	home    string
	ctx     context.Context
	install *opencode.Installer
	find    func(home string) string

	mu      sync.Mutex
	version map[string]string
	models  *opencode.ModelCache
}

// SetOpenCode activates the OpenCode install routes. ctx lives as long as the app.
func (s *Server) SetOpenCode(ctx context.Context, home string) {
	s.opencode = &opencodeSetup{home: home, ctx: ctx, install: opencode.NewInstaller(), find: opencode.Find,
		version: map[string]string{}, models: opencode.NewModelCache()}
}

// refindOpenCode searches for opencode again; if it exists now, the runner receives it and runs can start.
func (s *Server) refindOpenCode() string {
	o := s.opencode
	if o == nil {
		return ""
	}
	path := o.find(o.home)
	if path == "" {
		return ""
	}
	if s.runs != nil && s.runs.OpenCode() != path {
		s.runs.SetOpenCode(path)
		log.Printf("opencode: %s", path)
	}
	prependPath(filepath.Dir(path))
	s.releaseHoldIfCLI()
	return path
}

func prependPath(dir string) {
	if dir == "" {
		return
	}
	cur := os.Getenv("PATH")
	sep := string(os.PathListSeparator)
	for _, p := range filepath.SplitList(cur) {
		if p == dir {
			return
		}
	}
	if cur == "" {
		os.Setenv("PATH", dir)
		return
	}
	os.Setenv("PATH", dir+sep+cur)
}

func (s *Server) releaseHoldIfCLI() {
	if s.claude == nil || s.team == nil {
		return
	}
	s.claude.mu.Lock()
	held := s.claude.held
	if held && s.runs != nil && s.runs.AnyCLI() {
		s.claude.held = false
	} else {
		held = false
	}
	s.claude.mu.Unlock()
	if held {
		s.team.Hold(false)
	}
}

type opencodeStatus struct {
	Found          bool                  `json:"found"`
	Path           string                `json:"path,omitempty"`
	Version        string                `json:"version,omitempty"`
	OS             string                `json:"os"`
	InstallCommand []string              `json:"installCommand"`
	InstallHint    string                `json:"installHint"`
	Install        opencode.InstallState `json:"install"`
}

func (s *Server) opencodeState(ctx context.Context) opencodeStatus {
	o := s.opencode
	st := opencodeStatus{OS: runtime.GOOS, InstallCommand: opencode.InstallCommand(), InstallHint: opencode.InstallHint(),
		Install: o.install.State()}
	path := ""
	if s.runs != nil {
		path = s.runs.OpenCode()
	}
	if path == "" && !st.Install.Running {
		path = s.refindOpenCode()
	}
	if path == "" {
		return st
	}
	st.Found, st.Path = true, path
	o.mu.Lock()
	v, ok := o.version[path]
	o.mu.Unlock()
	if !ok {
		if v, _ = opencode.Version(ctx, path); v != "" {
			o.mu.Lock()
			o.version[path] = v
			o.mu.Unlock()
		}
	}
	st.Version = v
	return st
}

func (s *Server) opencodeAvailable(w http.ResponseWriter) bool {
	if s.opencode == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "OpenCode setup is not available"})
		return false
	}
	return true
}

func (s *Server) getOpenCode(w http.ResponseWriter, r *http.Request) {
	if !s.opencodeAvailable(w) {
		return
	}
	writeJSON(w, http.StatusOK, s.opencodeState(r.Context()))
}

// installOpenCode runs the official installer (only on a click in the UI); at the end it searches for opencode again.
func (s *Server) installOpenCode(w http.ResponseWriter, r *http.Request) {
	if !s.opencodeAvailable(w) {
		return
	}
	err := s.opencode.install.Start(s.opencode.ctx, func(err error) {
		if path := s.refindOpenCode(); path == "" && err == nil {
			log.Printf("opencode installer finished, but opencode was not found")
		}
	})
	if errors.Is(err, opencode.ErrRunning) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, s.opencodeState(r.Context()))
}

func (s *Server) checkOpenCode(w http.ResponseWriter, r *http.Request) {
	if !s.opencodeAvailable(w) {
		return
	}
	s.opencode.mu.Lock()
	s.opencode.version = map[string]string{}
	s.opencode.mu.Unlock()
	s.refindOpenCode()
	writeJSON(w, http.StatusOK, s.opencodeState(r.Context()))
}

type opencodeModelsView struct {
	Models []opencode.Model      `json:"models"`
	Groups []opencode.ModelGroup `json:"groups"`
	Cached bool                  `json:"cached"`
	Error  string                `json:"error,omitempty"`
}

// getOpenCodeModels lists the models OpenCode currently offers on this machine.
// refresh=1 skips the short cache. A slow or failed CLI returns the last good list
// (or an empty one) so the custom model field stays usable.
func (s *Server) getOpenCodeModels(w http.ResponseWriter, r *http.Request) {
	if !s.opencodeAvailable(w) {
		return
	}
	refresh := r.URL.Query().Get("refresh") == "1"
	writeJSON(w, http.StatusOK, s.opencodeModels(r.Context(), refresh))
}

func (s *Server) opencodeModels(ctx context.Context, refresh bool) opencodeModelsView {
	view := opencodeModelsView{Models: []opencode.Model{}, Groups: []opencode.ModelGroup{}}
	bin := ""
	if s.runs != nil {
		bin = s.runs.OpenCode()
	}
	if bin == "" {
		bin = s.refindOpenCode()
	}
	if bin == "" {
		return view
	}
	models, cached, err := s.opencode.models.Get(ctx, bin, refresh)
	if models == nil {
		models = []opencode.Model{}
	}
	view.Models, view.Groups, view.Cached = models, opencode.GroupModels(models), cached
	if err != nil {
		view.Error = err.Error()
	}
	return view
}
