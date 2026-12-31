package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"hobstack/internal/mcp"
	"hobstack/internal/store"
)

// A lead's notify_user: on its card, in Needs you, as a system notification only when no page is in front, gone once its chat is read.
func TestNoticeUntilTheChatIsRead(t *testing.T) {
	e := setup(t)
	p := e.createProject(t, t.TempDir())
	agents, _ := e.st.ListAgents(p.ID)
	lead := agents[0]
	c := mcp.Caller{ProjectID: p.ID, AgentID: lead.ID, IsRoot: true}
	sent := make(chan string, 5)
	e.srv.SetNoticeSender(func(title, body, route string) { sent <- title + "|" + body + "|" + route })
	route := fmt.Sprintf("#/p/%d/chat/%d", p.ID, lead.ID)

	if _, err := e.tm.NotifyUser(c, "The image is ready"); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-sent:
		if got != lead.Name+" · "+p.Name+"|The image is ready|"+route {
			t.Fatal(got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no notification")
	}
	if list, err := e.srv.toldNotices(); err != nil || len(list) == 0 || noticeRoute(list[0]) != route {
		t.Fatalf("told %+v %v, route %q", list, err, route)
	}
	if _, raw := e.do(t, "GET", "/api/projects", nil); !strings.Contains(string(raw), `"notice":"The image is ready"`) {
		t.Fatalf("not on the lead: %s", raw)
	}
	if _, raw := e.do(t, "GET", "/api/needs", nil); !strings.Contains(string(raw), "The image is ready") {
		t.Fatalf("not in needs: %s", raw)
	}

	look := func(agent int64, focused bool) {
		t.Helper()
		if code, raw := e.do(t, "POST", "/api/app/viewing", map[string]any{"client": "c", "project": p.ID, "agent": agent, "focused": focused}); code >= 300 {
			t.Fatalf("%d %s", code, raw)
		}
	}
	count := func() int {
		_, raw := e.do(t, "GET", "/api/notices", nil)
		var list []store.Notice
		if err := json.Unmarshal(raw, &list); err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	look(lead.ID, false)
	look(0, true)
	if count() != 1 {
		t.Fatal("read without its chat in front")
	}
	// a page is in front: its toast and sidebar show it, the system stays quiet
	if _, err := e.tm.NotifyUser(c, "And the tests pass"); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-sent:
		t.Fatalf("notified: %s", got)
	case <-time.After(100 * time.Millisecond):
	}
	look(lead.ID, true)
	if told, err := e.srv.toldNotices(); count() != 0 || err != nil || len(told) != 0 {
		t.Fatal("still unseen after its chat was read")
	}
	if code, _ := e.do(t, "GET", "/api/notices", nil); code != http.StatusOK {
		t.Fatal(code)
	}
}
