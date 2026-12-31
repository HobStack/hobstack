package web

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"hobstack/internal/remote"
)

// SetMachines enables /api/machines (other machines' HobStack through an SSH tunnel).
// Every state change publishes the app event "machines" with the whole list.
func (s *Server) SetMachines(m *remote.Manager) {
	s.machines = m
	m.OnChange = func() { s.hub.PublishApp("machines", s.machinesView()) }
}

func (s *Server) machineRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/machines", s.listMachines)
	mux.HandleFunc("GET /api/machines/projects", s.machineProjects)
	mux.HandleFunc("GET /api/machines/needs", s.machineNeeds)
	// the other machine's own API, through its tunnel (the bell's one-click actions on remote projects, ...)
	for _, m := range []string{"GET", "POST", "PUT", "DELETE"} {
		mux.HandleFunc(m+" /api/machines/{id}/api/{path...}", s.machineProxy)
	}
	mux.HandleFunc("POST /api/machines/here/ssh", s.enableHereSSH)
	mux.HandleFunc("DELETE /api/machines/here/ssh", s.stopHereSSH)
	mux.HandleFunc("POST /api/machines/here/ssh/off", s.disableHereSSH)
	mux.HandleFunc("POST /api/machines", s.addMachine)
	mux.HandleFunc("PUT /api/machines/{id}", s.updateMachine)
	mux.HandleFunc("DELETE /api/machines/{id}", s.removeMachine)
	mux.HandleFunc("POST /api/machines/{id}/{action}", s.machineAction)
}

func (s *Server) machinesView() map[string]any {
	return map[string]any{"machines": s.machines.List(), "sshFound": s.machines.SSHFound(), "here": s.machines.Here()}
}

func (s *Server) machinesOK(w http.ResponseWriter) bool {
	if s.machines == nil {
		writeErr(w, http.StatusServiceUnavailable, "machines are not available")
		return false
	}
	return true
}

// machineErr: validation = 400, unknown id = 404, the rest (ssh missing, ssh failed) = 409 with the message.
func machineErr(w http.ResponseWriter, err error) {
	var ie remote.InputError
	switch {
	case errors.As(err, &ie):
		writeErr(w, http.StatusBadRequest, ie.Error())
	case errors.Is(err, remote.ErrNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	default:
		writeErr(w, http.StatusConflict, err.Error())
	}
}

func (s *Server) listMachines(w http.ResponseWriter, r *http.Request) {
	if !s.machinesOK(w) {
		return
	}
	s.machines.Wake() // a page opened: a computer that was off may be on now
	writeJSON(w, http.StatusOK, s.machinesView())
}

func (s *Server) addMachine(w http.ResponseWriter, r *http.Request) {
	if !s.machinesOK(w) {
		return
	}
	var in remote.Input
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	st, err := s.machines.Add(in)
	if err != nil {
		machineErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, st)
}

func (s *Server) updateMachine(w http.ResponseWriter, r *http.Request) {
	if !s.machinesOK(w) {
		return
	}
	var in remote.Input
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	st, err := s.machines.Update(r.PathValue("id"), in)
	if err != nil {
		machineErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) removeMachine(w http.ResponseWriter, r *http.Request) {
	if !s.machinesOK(w) {
		return
	}
	if err := s.machines.Remove(r.PathValue("id")); err != nil {
		machineErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// machineAction: connect | disconnect | start-remote.
func (s *Server) machineAction(w http.ResponseWriter, r *http.Request) {
	if !s.machinesOK(w) {
		return
	}
	id := r.PathValue("id")
	var err error
	switch r.PathValue("action") {
	case "connect":
		err = s.machines.Connect(id)
	case "disconnect":
		if _, err = s.machines.Get(id); err == nil {
			s.machines.Disconnect(id)
		}
	case "start-remote":
		err = s.machines.StartThere(id)
	case "pair":
		// the password is used for this sign-in only: never saved, never logged
		var in struct {
			Password string `json:"password"`
		}
		if r.ContentLength != 0 {
			if err := decode(r, &in); err != nil {
				fail(w, err)
				return
			}
		}
		err = s.machines.Pair(id, in.Password)
	default:
		writeErr(w, http.StatusNotFound, "unknown action")
		return
	}
	if err != nil {
		machineErr(w, err)
		return
	}
	st, _ := s.machines.Get(id)
	writeJSON(w, http.StatusOK, st)
}

// enableHereSSH turns on this computer's SSH server (202; the result comes with the "machines" event).
func (s *Server) enableHereSSH(w http.ResponseWriter, r *http.Request) {
	if !s.machinesOK(w) {
		return
	}
	if err := s.machines.EnableSSH(); err != nil {
		machineErr(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// disableHereSSH turns this computer's SSH server off (202; the result comes with the "machines" event).
func (s *Server) disableHereSSH(w http.ResponseWriter, r *http.Request) {
	if !s.machinesOK(w) {
		return
	}
	if err := s.machines.DisableSSH(); err != nil {
		machineErr(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// stopHereSSH stops waiting for Turn on SSH (204; the end comes with the "machines" event).
func (s *Server) stopHereSSH(w http.ResponseWriter, r *http.Request) {
	if !s.machinesOK(w) {
		return
	}
	s.machines.StopEnableSSH()
	w.WriteHeader(http.StatusNoContent)
}

// machineProjects: every machine with the project list of its HobStack (GET /api/projects there, through the tunnel).
// The Projects page shows them next to this computer's, marked with the machine.
func (s *Server) machineProjects(w http.ResponseWriter, r *http.Request) {
	if !s.machinesOK(w) {
		return
	}
	writeJSON(w, http.StatusOK, s.machines.FetchAll(r.Context(), "/api/projects"))
}

// machineNeeds: every machine with what waits for the user there (GET /api/needs on it), for the Needs you bell.
func (s *Server) machineNeeds(w http.ResponseWriter, r *http.Request) {
	if !s.machinesOK(w) {
		return
	}
	writeJSON(w, http.StatusOK, s.machines.FetchAll(r.Context(), "/api/needs"))
}

// machineProxy forwards /api/machines/{id}/api/<path>?<query> to /api/<path>?<query> on that machine and answers with
// its status and body. This server's guard has already checked the request (Host, JSON on changes).
func (s *Server) machineProxy(w http.ResponseWriter, r *http.Request) {
	if !s.machinesOK(w) {
		return
	}
	// the escaped form, so a %2F or a space in a name reaches the other machine as it was sent
	path := "/api/" + strings.TrimPrefix(r.URL.EscapedPath(), "/api/machines/"+r.PathValue("id")+"/api/")
	if r.URL.RawQuery != "" {
		path += "?" + r.URL.RawQuery
	}
	var body []byte
	if r.Method != http.MethodGet && r.Body != nil {
		b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20+1))
		if err != nil || len(b) > 1<<20 {
			writeErr(w, http.StatusRequestEntityTooLarge, "request too large")
			return
		}
		body = b
	}
	status, out, err := s.machines.Proxy(r.Context(), r.PathValue("id"), r.Method, path, body)
	if err != nil {
		if errors.Is(err, remote.ErrPath) {
			writeErr(w, http.StatusForbidden, err.Error())
			return
		}
		machineErr(w, err)
		return
	}
	if len(out) > 0 {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(status)
	w.Write(out)
}
