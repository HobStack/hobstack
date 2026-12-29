package web

import (
	"database/sql"
	"errors"
	"net/http"

	"hobstack/internal/prompt"
	"hobstack/internal/store"
	"hobstack/internal/team"
)

func (s *Server) getGlobalCommands(w http.ResponseWriter, r *http.Request) {
	rules, err := s.st.CommandRules(0)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rules)
}

func (s *Server) putGlobalCommands(w http.ResponseWriter, r *http.Request) {
	s.putCommands(w, r, 0)
}

func (s *Server) resetGlobalCommands(w http.ResponseWriter, r *http.Request) {
	if err := s.st.ResetGlobalCommandRules(); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// putCommands validates and replaces a level's list (0 = global).
// An empty (or null) list is allowed: it empties the level.
func (s *Server) putCommands(w http.ResponseWriter, r *http.Request, projectID int64) {
	var in []store.CommandRule
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	rules, err := prompt.ValidateRules(in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.st.SetCommandRules(projectID, rules); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// putDangers validates and replaces a level's descriptions (0 = all projects).
func (s *Server) putDangers(w http.ResponseWriter, r *http.Request, projectID int64, known []store.Danger) {
	var in []store.Danger
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	list, err := prompt.CheckDangers(in, known)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.st.SetDangers(projectID, list); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getGlobalDangers(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.GlobalDangers()
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) putGlobalDangers(w http.ResponseWriter, r *http.Request) {
	s.putDangers(w, r, 0, store.Dangers)
}

func (s *Server) putProjectDangers(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err == nil {
		err = s.projectExists(id)
	}
	if err != nil {
		fail(w, err)
		return
	}
	known, err := s.st.GlobalDangers()
	if err != nil {
		fail(w, err)
		return
	}
	s.putDangers(w, r, id, known)
}

// projectExists returns ErrNotFound for an unknown project.
func (s *Server) projectExists(id int64) error {
	if _, err := s.st.GetProject(id); errors.Is(err, sql.ErrNoRows) {
		return store.ErrNotFound
	} else {
		return err
	}
}

func (s *Server) getProjectCommands(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		fail(w, err)
		return
	}
	if err := s.projectExists(id); err != nil {
		fail(w, err)
		return
	}
	global, err := s.st.CommandRules(0)
	if err != nil {
		fail(w, err)
		return
	}
	project, err := s.st.CommandRules(id)
	if err != nil {
		fail(w, err)
		return
	}
	eff, err := s.team.EffectiveCommandRules(id)
	if err != nil {
		fail(w, err)
		return
	}
	dangers, err := s.st.GlobalDangers()
	if err != nil {
		fail(w, err)
		return
	}
	own, err := s.st.DangerRows(id) // the project's changed modes and its own descriptions
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"global": global, "project": project, "effective": eff, "warnings": prompt.RuleWarnings(eff),
		"dangers": dangers, "projectDangers": own})
}

func (s *Server) putProjectCommands(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		fail(w, err)
		return
	}
	if err := s.projectExists(id); err != nil {
		fail(w, err)
		return
	}
	s.putCommands(w, r, id)
}

// accessCommand applies a decision to a command request; team looks up the request
// (unknown = 404, closed or of another kind = 409).
func (s *Server) accessCommand(w http.ResponseWriter, r *http.Request, act func(int64) error) {
	id, err := pathID(r)
	if err != nil {
		fail(w, err)
		return
	}
	if err := act(id); err != nil {
		if errors.Is(err, team.ErrNotCommandRequest) || errors.Is(err, team.ErrRequestClosed) || errors.Is(err, team.ErrRuleChanged) || errors.Is(err, team.ErrNoProjectRule) {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) allowCommandTask(w http.ResponseWriter, r *http.Request) {
	s.accessCommand(w, r, s.team.AllowCommandForTask)
}

func (s *Server) allowCommandProject(w http.ResponseWriter, r *http.Request) {
	s.accessCommand(w, r, s.team.AllowCommandInProject)
}

func (s *Server) blockCommandProject(w http.ResponseWriter, r *http.Request) {
	s.accessCommand(w, r, s.team.BlockCommandInProject)
}
