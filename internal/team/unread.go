package team

import (
	"log"
	"regexp"
	"strings"
	"time"

	"hobstack/internal/store"
)

// unread.go: a root lead wrote in its chat and the user has not read it. It is kept as a notice (store.Notice.Message), so
// opening the chat clears it like notify_user's. The lead's tab knows at once; the desktop icon and the system are told only
// when the whole team rests: "I made T-5 for Eddie" is not worth calling the user, its result is.

// messageSettle: between two runs of a team there is a short gap; this long with nobody at work = it rests
const messageSettle = 4 * time.Second

// unreadMessage: the final text of the lead's run, put in its chat
func (t *Team) unreadMessage(a store.Agent, text string) {
	if a.ParentID != nil || t.noticeViewing != nil && t.noticeViewing(a.ID) {
		return
	}
	if text = firstWords(text, maxNotice); text == "" {
		return
	}
	if err := t.st.SetMessageNotice(a.ID, text); err != nil {
		log.Printf("unread message: %v", err)
		return
	}
	t.emit(a.ProjectID, "notice", map[string]int64{"projectId": a.ProjectID})
}

// tellMessages: a run of the project ended; once nobody works there any more, what its leads wrote is told.
func (t *Team) tellMessages(projectID int64) {
	list, err := t.st.ListNotices(projectID)
	if err != nil {
		log.Printf("unread message: %v", err)
		return
	}
	for _, n := range list {
		if n.Message {
			time.AfterFunc(messageSettle, func() { t.tellNow(projectID) })
			return
		}
	}
}

func (t *Team) tellNow(projectID int64) {
	if t.ProjectActive(projectID) {
		return // the end of that run comes here again
	}
	list, err := t.st.ListNotices(projectID)
	if err != nil {
		log.Printf("unread message: %v", err)
		return
	}
	var fresh []store.Notice
	t.mu.Lock()
	if t.toldMessages == nil {
		t.toldMessages = map[int64]int64{}
	}
	for _, n := range list {
		if n.Message && t.toldMessages[n.AgentID] != n.ID {
			t.toldMessages[n.AgentID] = n.ID
			fresh = append(fresh, n)
		}
	}
	t.mu.Unlock()
	if len(fresh) == 0 {
		return
	}
	t.noticesChanged(projectID)
	for _, n := range fresh {
		if t.noticeSent != nil {
			t.noticeSent(n)
		}
	}
}

var mdLink = regexp.MustCompile(`!?\[([^\]\n]*)\]\([^)\n]*\)`)

// firstWords: the first line of a markdown text that says something, without its marks, at most max characters
func firstWords(text string, max int) string {
	for _, line := range strings.Split(text, "\n") {
		line = mdLink.ReplaceAllString(line, "$1")
		line = strings.NewReplacer("**", "", "__", "", "`", "").Replace(line)
		line = strings.Join(strings.Fields(strings.TrimLeft(strings.TrimSpace(line), "#>-*+| ")), " ")
		if line == "" {
			continue
		}
		if r := []rune(line); len(r) > max {
			cut := string(r[:max-1])
			if i := strings.LastIndex(cut, " "); i > len(cut)/2 {
				cut = cut[:i]
			}
			line = strings.TrimRight(cut, " ,;:.") + "…"
		}
		return line
	}
	return ""
}
