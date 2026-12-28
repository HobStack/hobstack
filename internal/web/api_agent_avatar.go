package web

import (
	"bytes"
	"net/http"
	"regexp"
	"sync"
)

// api_agent_avatar.go: an agent's avatar: one of the drawn shapes with the user's colors for the body and the eyes. The value is
// "bot:<shape>:<body>:<eyes>", the colors as #rrggbb; the assistant's picture can be one too (api_assistant_avatar.go). The
// shapes are the symbols of static/agent-shapes.svg, built from assets/agents-icons by scripts/agent-icons.mjs.

var botAvatarRe = regexp.MustCompile(`^bot:([a-z-]{1,30}):#[0-9a-f]{6}:#[0-9a-f]{6}$`)

var botSprite = sync.OnceValue(func() []byte {
	b, _ := staticFS.ReadFile("static/agent-shapes.svg")
	return b
})

// checkBotAvatar: nil for "" (none) and for a known shape with two colors
func checkBotAvatar(v string) error {
	if v == "" {
		return nil
	}
	m := botAvatarRe.FindStringSubmatch(v)
	if m == nil || !bytes.Contains(botSprite(), []byte(`id="bot-`+m[1]+`"`)) {
		return badRequest("unknown avatar")
	}
	return nil
}

func (s *Server) setAgentAvatar(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Avatar string `json:"avatar"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	if err := checkBotAvatar(in.Avatar); err != nil {
		fail(w, err)
		return
	}
	a, err := s.st.GetAgent(id)
	if err != nil {
		fail(w, err)
		return
	}
	if err := s.st.SetAgentAvatar(id, in.Avatar); err != nil {
		fail(w, err)
		return
	}
	s.hub.Publish(a.ProjectID, "agent", map[string]int64{"id": id})
	writeJSON(w, http.StatusOK, map[string]string{"avatar": in.Avatar})
}
