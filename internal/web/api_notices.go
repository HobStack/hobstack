package web

import (
	"fmt"
	"log"
	"net/http"
	"slices"

	"hobstack/internal/appprefs"
	"hobstack/internal/store"
)

// GET /api/notices: what the leads told the user (notify_user) or wrote in their chats and the user has not seen, the newest first.
func (s *Server) getNotices(w http.ResponseWriter, r *http.Request) {
	list, err := s.toldNotices()
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// toldNotices: every project's notices, without the messages of a team still at work (team/unread.go).
func (s *Server) toldNotices() ([]store.Notice, error) {
	list, err := s.st.ListNotices(0)
	return slices.DeleteFunc(list, func(n store.Notice) bool { return n.Message && s.team != nil && s.team.ProjectActive(n.ProjectID) }), err
}

// NoticeRoute: the chat of the newest unseen notice, "" = none (a click on the desktop icon).
func (s *Server) NoticeRoute() string {
	list, err := s.toldNotices()
	if err != nil || len(list) == 0 {
		return ""
	}
	return noticeRoute(list[0])
}

func noticeRoute(n store.Notice) string { return fmt.Sprintf("#/p/%d/chat/%d", n.ProjectID, n.AgentID) }

// SetNoticeSender: how a notice reaches the system's notifications; route = where a click leads.
func (s *Server) SetNoticeSender(send func(title, body, route string)) { s.noticeSender = send }

// viewingChat: a page with focus shows the agent's chat.
func (s *Server) viewingChat(agentID int64) bool {
	return s.looking(func(v viewer) bool { return v.agent == agentID })
}

// noticeSent: a system notification only when nothing of ours would show it: a page in front has the toast and the
// sidebar, the desktop icon has its bubble.
func (s *Server) noticeSent(n store.Notice) {
	s.popUp(n.AgentName+" · "+n.Project, n.Text, noticeRoute(n))
}

// ReminderTold: the assistant's reminder came due (the pages show it themselves).
func (s *Server) ReminderTold(name, text string) { s.popUp(name, text, "#/kai") }

func (s *Server) popUp(title, body, route string) {
	if s.noticeSender == nil || s.looking(func(viewer) bool { return true }) || s.bubbleShown() {
		return
	}
	log.Printf("notification: %s: %s", title, body)
	go s.noticeSender(title, body, route)
}

// bubbleShown: the desktop icon is on and it may speak.
func (s *Server) bubbleShown() bool {
	if s.app == nil {
		return false
	}
	if s.floating == nil || !s.floating.Supported || s.floating.Closed != nil && s.floating.Closed() {
		return false
	}
	p := appprefs.Load(s.app.root)
	return p.FloatingOn() && (p.Assistant == nil || p.Assistant.Bubble != appprefs.BubbleOff)
}
