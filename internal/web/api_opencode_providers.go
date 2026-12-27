package web

import (
	"net/http"
	"strings"

	"hobstack/internal/runner/opencode"
)

type providersView struct {
	Installed bool                      `json:"installed"`
	Providers []opencode.ProviderStatus `json:"providers"`
	Error     string                    `json:"error,omitempty"`
}

func (s *Server) opencodeBin() string {
	bin := ""
	if s.runs != nil {
		bin = s.runs.OpenCode()
	}
	if bin == "" {
		bin = s.refindOpenCode()
	}
	return bin
}

func (s *Server) getOpenCodeProviders(w http.ResponseWriter, r *http.Request) {
	if !s.opencodeAvailable(w) {
		return
	}
	writeJSON(w, http.StatusOK, s.providersState(r))
}

func (s *Server) providersState(r *http.Request) providersView {
	view := providersView{Providers: []opencode.ProviderStatus{}}
	bin := s.opencodeBin()
	if bin == "" {
		view.Providers = opencode.Status(s.opencode.home, nil)
		return view
	}
	view.Installed = true
	list, err := opencode.ListAuth(r.Context(), bin)
	if err != nil {
		view.Error = err.Error()
		view.Providers = opencode.Status(s.opencode.home, nil)
		return view
	}
	view.Providers = opencode.Status(s.opencode.home, list)
	return view
}

func (s *Server) connectOpenCodeProvider(w http.ResponseWriter, r *http.Request) {
	if !s.opencodeAvailable(w) {
		return
	}
	bin := s.opencodeBin()
	if bin == "" {
		writeErr(w, http.StatusBadRequest, "Install OpenCode first")
		return
	}
	var in opencode.ConnectInput
	if err := decodeMax(r, &in, 16<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	id := r.PathValue("id")
	if err := opencode.Connect(r.Context(), bin, s.opencode.home, id, in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.refreshOpenCodeModels(r, bin)
	writeJSON(w, http.StatusOK, s.providersState(r))
}

func (s *Server) disconnectOpenCodeProvider(w http.ResponseWriter, r *http.Request) {
	if !s.opencodeAvailable(w) {
		return
	}
	bin := s.opencodeBin()
	if bin == "" {
		writeErr(w, http.StatusBadRequest, "Install OpenCode first")
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if err := opencode.Disconnect(r.Context(), bin, s.opencode.home, id); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.refreshOpenCodeModels(r, bin)
	writeJSON(w, http.StatusOK, s.providersState(r))
}

func (s *Server) refreshOpenCodeModels(r *http.Request, bin string) {
	if s.opencode == nil || s.opencode.models == nil || bin == "" {
		return
	}
	s.opencode.models.Invalidate()
	_, _, _ = s.opencode.models.Get(r.Context(), bin, true)
}
