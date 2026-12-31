package web

import (
	"errors"
	"net/http"

	"hobstack/internal/team"
)

// stopAgent: Stop in the agent's chat, without Stop team (stops its active run).
func (s *Server) stopAgent(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		fail(w, err)
		return
	}
	stopReply(w, s.team.StopAgent(id))
}

// stopTask: Stop on the card / in the modal; the task waits in Queued until Resume.
func (s *Server) stopTask(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		fail(w, err)
		return
	}
	stopReply(w, s.team.StopTaskVia(id, viaOf(r)))
}

func (s *Server) resumeTask(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		fail(w, err)
		return
	}
	stopReply(w, s.team.ResumeTaskVia(id, viaOf(r)))
}

// leaveCommand: a long command that runs for hours may go on.
func (s *Server) leaveCommand(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		fail(w, err)
		return
	}
	stopReply(w, s.team.LeaveLong(id))
}

func stopReply(w http.ResponseWriter, err error) {
	var se team.StopError
	switch {
	case errors.As(err, &se):
		writeErr(w, http.StatusConflict, se.Error())
	case err != nil:
		fail(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
