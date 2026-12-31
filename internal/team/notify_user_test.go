package team

import (
	"strings"
	"testing"

	"hobstack/internal/store"
)

func TestNotifyUser(t *testing.T) {
	f := setup(t)
	reading := false
	var sent []store.Notice
	f.tm.SetNoticeHooks(func(int64) bool { return reading }, func(n store.Notice) { sent = append(sent, n) })
	c := f.leadCaller()
	c.IsRoot = true

	if _, err := f.tm.NotifyUser(f.workerCaller(f.rook, 0), "done"); err == nil {
		t.Fatal("an agent with a lead notified the user")
	}
	if _, err := f.tm.NotifyUser(c, "  "); err == nil {
		t.Fatal("empty text accepted")
	}
	if _, err := f.tm.NotifyUser(c, strings.Repeat("a", maxNotice+1)); err == nil {
		t.Fatal("long text accepted")
	}
	if _, err := f.tm.NotifyUser(c, "The image\n is ready"); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0].AgentID != f.lead.ID || sent[0].Text != "The image is ready" {
		t.Fatalf("%+v", sent)
	}
	f.tm.SeeNotice(f.lead.ID)
	if list, _ := f.st.ListNotices(0); len(list) != 0 {
		t.Fatalf("still unseen: %+v", list)
	}
	// the user is reading the chat: nothing pops up
	reading = true
	if txt, err := f.tm.NotifyUser(c, "Again"); err != nil || !strings.Contains(txt, "reading this chat") {
		t.Fatalf("%q %v", txt, err)
	}
	if list, _ := f.st.ListNotices(0); len(list) != 0 || len(sent) != 1 {
		t.Fatalf("%+v %d", list, len(sent))
	}
}
