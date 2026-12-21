package web

import (
	"errors"
	"net/http"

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
	mux.HandleFunc("POST /api/machines", s.addMachine)
	mux.HandleFunc("PUT /api/machines/{id}", s.updateMachine)
	mux.HandleFunc("DELETE /api/machines/{id}", s.removeMachine)
	mux.HandleFunc("POST /api/machines/{id}/{action}", s.machineAction)
}

func (s *Server) machinesView() map[string]any {
	return map[string]any{"machines": s.machines.List(), "sshFound": s.machines.SSHFound()}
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

// machineProjects: every machine with the project list of its HobStack (GET /api/projects there, through the tunnel).
// The Projects page shows them next to this computer's, marked with the machine.
func (s *Server) machineProjects(w http.ResponseWriter, r *http.Request) {
	if !s.machinesOK(w) {
		return
	}
	writeJSON(w, http.StatusOK, s.machines.FetchAll(r.Context(), "/api/projects"))
}
