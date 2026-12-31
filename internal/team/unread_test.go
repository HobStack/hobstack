package team

import (
	"strings"
	"testing"

	"hobstack/internal/runner"
	"hobstack/internal/store"
)

func TestUnreadMessage(t *testing.T) {
	f := setup(t)
	reading := false
	var sent []string
	f.tm.SetNoticeHooks(func(int64) bool { return reading }, func(n store.Notice) { sent = append(sent, n.Text) })
	list := func() []store.Notice { l, _ := f.st.ListNotices(0); return l }

	f.tm.unreadMessage(f.rook, "from a member")
	if len(list()) != 0 {
		t.Fatal("a member's text is for its lead, not the user")
	}
	f.tm.unreadMessage(f.lead, "**Both images** are ready.\n\nMore")
	if l := list(); len(l) != 1 || !l[0].Message || l[0].Text != "Both images are ready." {
		t.Fatalf("%+v", l)
	}
	// told once, only when nobody works
	f.tm.mu.Lock()
	f.tm.active[f.rook.ID] = activeRun{runID: "x", projectID: f.lead.ProjectID}
	f.tm.mu.Unlock()
	if f.tm.tellNow(f.lead.ProjectID); len(sent) != 0 {
		t.Fatal("told while the team works")
	}
	f.tm.mu.Lock()
	delete(f.tm.active, f.rook.ID)
	f.tm.mu.Unlock()
	f.tm.tellNow(f.lead.ProjectID)
	if f.tm.tellNow(f.lead.ProjectID); len(sent) != 1 {
		t.Fatalf("told %v", sent)
	}
	// what it was asked to tell stays over a later message
	if err := f.tm.sendNotice(f.lead.ProjectID, f.lead.ID, "The build is ready"); err != nil {
		t.Fatal(err)
	}
	f.tm.unreadMessage(f.lead, "something else")
	if l := list(); len(l) != 1 || l[0].Message || l[0].Text != "The build is ready" {
		t.Fatalf("%+v", l)
	}
	f.tm.SeeNotice(f.lead.ID)
	reading = true
	if f.tm.unreadMessage(f.lead, "read as it came"); len(list()) != 0 {
		t.Fatal("unread in the chat being read")
	}
}

// the end of a lead's chat run leaves its message unread
func TestLeadRunLeavesUnread(t *testing.T) {
	f := setup(t)
	f.tm.SetNoticeHooks(func(int64) bool { return false }, func(store.Notice) {})
	ar := activeRun{runID: "r1", projectID: f.lead.ProjectID}
	if err := f.st.CreateRun(&store.Run{ID: "r1", AgentID: f.lead.ID, Status: "running"}); err != nil {
		t.Fatal(err)
	}
	if err := f.tm.recordOutcome(ar, f.lead.ID, "", runner.Outcome{RunID: "r1", Status: store.RunDone, Result: "All done"}); err != nil {
		t.Fatal(err)
	}
	if l, _ := f.st.ListNotices(0); len(l) != 1 || l[0].Text != "All done" {
		t.Fatalf("%+v", l)
	}
}

func TestFirstWords(t *testing.T) {
	for in, want := range map[string]string{
		"\n## Gata: `T-5` e [aici](file:///x)\nrest": "Gata: T-5 e aici",
		"---\n- one": "one",
		"  ":         "",
	} {
		if got := firstWords(in, 140); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	if got := firstWords(strings.Repeat("cuvânt ", 40), 140); len([]rune(got)) > 140 || !strings.HasSuffix(got, "cuvânt…") {
		t.Error(got)
	}
}
