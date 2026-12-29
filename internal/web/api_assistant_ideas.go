package web

import (
	"net/http"

	"hobstack/internal/assistant"
	"hobstack/internal/store"
)

// api_assistant_ideas.go: what the assistant suggests by itself and what it knows about the user (assistant/ideas.go).

// assistantAnswer: POST /api/assistant/batches/{id}/answer {text, page}: the user's answer to its question.
func (s *Server) assistantAnswer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string         `json:"text"`
		Page assistant.Page `json:"page"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	s.assistantBatch(func(m *assistant.Manager, id int64) (assistant.BatchView, error) {
		return m.Answer(id, in.Text, in.Page)
	})(w, r)
}

// assistantLook: POST /api/assistant/ideas/look: it looks for something to suggest now. 409 with the reason when it cannot.
func (s *Server) assistantLook(w http.ResponseWriter, r *http.Request) {
	if !s.assistantReady(w) {
		return
	}
	if err := s.assistant.Look(true); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, s.assistant.Status())
}

func (s *Server) assistantFacts(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.Facts()
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// saveAssistantFact: POST /api/assistant/facts {text, projectId?} adds one, PUT .../{id} {text} changes one.
func (s *Server) saveAssistantFact(w http.ResponseWriter, r *http.Request) {
	if !s.assistantReady(w) {
		return
	}
	var f store.Fact
	if err := decode(r, &f); err != nil {
		fail(w, err)
		return
	}
	f.ID, f.Question = 0, ""
	if r.PathValue("id") != "" {
		id, err := pathID(r)
		if err != nil {
			fail(w, err)
			return
		}
		f.ID = id
	} else if f.ProjectID != 0 {
		if _, err := s.st.GetProject(f.ProjectID); err != nil {
			fail(w, err)
			return
		}
	}
	out, err := s.assistant.SaveFact(f)
	if err == store.ErrNotFound {
		fail(w, err)
		return
	} else if err != nil {
		fail(w, badRequest(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteAssistantFact(w http.ResponseWriter, r *http.Request) {
	if !s.assistantReady(w) {
		return
	}
	id, err := pathID(r)
	if err == nil {
		err = s.assistant.ForgetFact(id)
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
