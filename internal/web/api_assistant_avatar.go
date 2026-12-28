package web

import (
	"net/http"
	"path/filepath"
	"strings"

	"hobstack/internal/appprefs"
)

// api_assistant_avatar.go: the assistant's picture (Settings → Assistant → Persona), with the same checks as a project's
// avatar (api_avatar.go). The file is in <data>/assistant-avatar, outside the folder its runs work in; its name is in
// app.json (assistant.avatar).

func (s *Server) assistantAvatarDir() string { return filepath.Join(s.app.root, "assistant-avatar") }

// saveAssistantAvatar writes the new value ("" = the default avatar, persona-logic.js DEFAULT_AVATAR), deletes the other files, tells the open pages and answers
// with the prefs. Called with assistantAvatarMu held.
func (s *Server) saveAssistantAvatar(w http.ResponseWriter, value string) {
	var out appprefs.Assistant
	err := appprefs.Update(s.app.root, func(p *appprefs.Prefs) {
		if p.Assistant != nil {
			out = *p.Assistant
		}
		out.Avatar = value
		a := out
		p.Assistant = &a
	})
	if err != nil {
		cleanAvatarDir(s.assistantAvatarDir(), strings.TrimPrefix(s.assistantPrefs().Avatar, "image:")) // the new file is not used
		fail(w, err)
		return
	}
	cleanAvatarDir(s.assistantAvatarDir(), strings.TrimPrefix(value, "image:"))
	s.assistant.SettingsChanged(out)
	writeJSON(w, http.StatusOK, out)
}

// assistantAvatarReady answers 503 and returns false without an assistant or a data folder.
func (s *Server) assistantAvatarReady(w http.ResponseWriter) bool {
	if !s.assistantReady(w) {
		return false
	}
	if s.app == nil {
		writeErr(w, http.StatusServiceUnavailable, "not available")
		return false
	}
	return true
}

// setAssistantAvatar: an uploaded picture (multipart), or one of the drawn shapes as JSON {avatar} (api_agent_avatar.go)
func (s *Server) setAssistantAvatar(w http.ResponseWriter, r *http.Request) {
	if !s.assistantAvatarReady(w) {
		return
	}
	s.assistantAvatarMu.Lock() // two quick uploads must not delete each other's file
	defer s.assistantAvatarMu.Unlock()
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		var in struct {
			Avatar string `json:"avatar"`
		}
		err := decode(r, &in)
		if err == nil {
			err = s.checkBotAvatar(in.Avatar)
		}
		if err != nil {
			fail(w, err)
			return
		}
		s.saveAssistantAvatar(w, in.Avatar)
		return
	}
	value, err := storeAvatarImage(w, r, s.assistantAvatarDir())
	if err != nil {
		fail(w, err)
		return
	}
	s.saveAssistantAvatar(w, value)
}

func (s *Server) deleteAssistantAvatar(w http.ResponseWriter, r *http.Request) {
	if !s.assistantAvatarReady(w) {
		return
	}
	s.assistantAvatarMu.Lock()
	defer s.assistantAvatarMu.Unlock()
	s.saveAssistantAvatar(w, "")
}

// getAssistantAvatar serves the current picture only: the name is checked against the saved one before anything is opened.
func (s *Server) getAssistantAvatar(w http.ResponseWriter, r *http.Request) {
	file := r.PathValue("file")
	if s.app == nil || !avatarFileRe.MatchString(file) || s.assistantPrefs().Avatar != "image:"+file {
		http.NotFound(w, r)
		return
	}
	serveAvatar(w, r, filepath.Join(s.assistantAvatarDir(), file))
}
