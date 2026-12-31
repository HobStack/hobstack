package web

import (
	"errors"
	"fmt"
	"net/http"

	"hobstack/internal/avatardraw"
	"hobstack/internal/avatars"
	"hobstack/internal/store"
)

// api_avatar_shapes.go: the user's own avatar shapes. The page takes an SVG apart (static/js/svg-import.js) or Claude draws one
// (internal/avatardraw); only checked paths, numbers and colors are saved (avatars.Clean), never the file.

// SetAvatarDraw: nil = Claude cannot draw avatars
func (s *Server) SetAvatarDraw(m *avatardraw.Manager) { s.avatarDraw = m }

func (s *Server) listAvatarShapes(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.ListAvatarShapes()
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shapes": list, "canDraw": s.avatarDraw != nil})
}

func (s *Server) addAvatarShape(w http.ResponseWriter, r *http.Request) {
	var sh avatars.Shape
	if err := decode(r, &sh); err != nil {
		fail(w, err)
		return
	}
	err := avatars.Clean(&sh)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.st.AddAvatarShape(sh); err != nil {
		failShape(w, err)
		return
	}
	s.hub.PublishApp("avatar_shapes", nil)
	writeJSON(w, http.StatusCreated, sh)
}

func (s *Server) deleteAvatarShape(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if avatars.ShapeOf(s.assistantPrefs().Avatar) == id {
		writeErr(w, http.StatusConflict, "it is the assistant's avatar; give it another one first")
		return
	}
	if err := s.st.DeleteAvatarShape(id); err != nil {
		failShape(w, err)
		return
	}
	s.hub.PublishApp("avatar_shapes", nil)
	w.WriteHeader(http.StatusNoContent)
}

func failShape(w http.ResponseWriter, err error) {
	var why store.ShapeError
	if errors.As(err, &why) {
		writeErr(w, http.StatusConflict, why.Error())
		return
	}
	fail(w, err)
}

// startAvatarDraw: POST /api/avatar-drawings {ask, from?}: with the assistant's Claude account, since no project is involved
func (s *Server) startAvatarDraw(w http.ResponseWriter, r *http.Request) {
	if s.avatarDraw == nil {
		writeErr(w, http.StatusNotImplemented, "drawing is not available")
		return
	}
	var in struct {
		Ask  string         `json:"ask"`
		From *avatars.Shape `json:"from"`
	}
	err := decode(r, &in)
	if err == nil && in.From != nil {
		if e := avatars.Clean(in.From); e != nil {
			err = badRequest(e.Error())
		}
	}
	if err != nil {
		fail(w, err)
		return
	}
	var env []string
	if id := s.assistantPrefs().AccountID; id != 0 {
		a, err := s.st.Account(id)
		if err != nil {
			fail(w, fmt.Errorf("Claude account: %w", err))
			return
		}
		env = a.Env()
	}
	d, err := s.avatarDraw.Start(in.Ask, in.From, env)
	switch {
	case errors.Is(err, avatardraw.ErrBusy):
		writeErr(w, http.StatusConflict, err.Error())
	case err != nil:
		writeErr(w, http.StatusBadRequest, err.Error())
	default:
		writeJSON(w, http.StatusCreated, d)
	}
}

func (s *Server) getAvatarDraw(w http.ResponseWriter, r *http.Request) {
	if s.avatarDraw != nil {
		if d, ok := s.avatarDraw.Get(r.PathValue("id")); ok {
			writeJSON(w, http.StatusOK, d)
			return
		}
	}
	writeErr(w, http.StatusNotFound, avatardraw.ErrNotFound.Error())
}

func (s *Server) stopAvatarDraw(w http.ResponseWriter, r *http.Request) {
	if s.avatarDraw == nil || s.avatarDraw.Stop(r.PathValue("id")) != nil {
		writeErr(w, http.StatusNotFound, avatardraw.ErrNotFound.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
