package team

import (
	"strings"
	"testing"
	"time"

	"hobstack/internal/runner"
	"hobstack/internal/store"
)

const offlineMsg = "API Error: Can't reach the API server — check your internet or DNS (ENOTFOUND)"

// a run that failed because the computer was offline is no news about the work: the task waits and goes on by itself
func TestOfflineTaskGoesOnByItself(t *testing.T) {
	f := setup(t)
	now := time.Date(2026, 12, 21, 14, 0, 0, 0, time.Local)
	f.tm.now = func() time.Time { return now }
	f.task(t, "A", f.rook, store.StatusQueued)
	mustReconcile(t, f)
	fail := func() {
		f.fs.finish(f.fs.last(t, f.rook).ID, runner.Outcome{Status: store.RunFailed, Error: offlineMsg})
	}
	fail()
	f.wantStatus(t, 1, store.StatusQueued)
	if p, _ := f.st.GetProject(f.p.ID); p.Paused {
		t.Fatal("the project paused")
	}
	n := f.fs.count()
	mustReconcile(t, f)
	if f.fs.count() != n {
		t.Fatal("started again at once")
	}
	now = now.Add(offlineWaits[0])
	mustReconcile(t, f)
	if f.fs.count() != n+1 {
		t.Fatal("did not start again after the wait")
	}
	fail() // still offline: the next wait is longer, and nothing is said twice
	now = now.Add(offlineWaits[0])
	mustReconcile(t, f)
	if f.fs.count() != n+1 {
		t.Fatal("the second wait is not longer")
	}
	msgs, _ := f.st.ListMessages(f.rook.ID)
	told := 0
	for _, m := range msgs {
		if strings.Contains(m.Text, "can't be reached") {
			told++
		}
		if strings.Contains(m.Text, "Run failed") {
			t.Errorf("a failure in the chat: %s", m.Text)
		}
	}
	if told != 1 {
		t.Fatalf("told %d times", told)
	}
}

// the user's message a run could not even start on is given to the next run; a new message tries at once
func TestOfflineChatMessageIsNotLost(t *testing.T) {
	f := setup(t)
	if _, err := f.tm.UserReply(f.lead.ID, "How is it going?", nil, 0); err != nil {
		t.Fatal(err)
	}
	mustReconcile(t, f)
	f.fs.finish(f.fs.last(t, f.lead).ID, runner.Outcome{Status: store.RunFailed, Error: offlineMsg})
	n := f.fs.count()
	mustReconcile(t, f)
	if f.fs.count() != n {
		t.Fatal("started again at once")
	}
	if _, err := f.tm.UserReply(f.lead.ID, "Hello?", nil, 0); err != nil {
		t.Fatal(err)
	}
	mustReconcile(t, f)
	if f.fs.count() != n+1 {
		t.Fatal("the new message did not try again")
	}
	if turn := f.fs.last(t, f.lead).Prompt; !strings.Contains(turn, "How is it going?") || !strings.Contains(turn, "Hello?") {
		t.Fatalf("turn: %s", turn)
	}
	// a run that already did something is not given the message again
	f.fs.finish(f.fs.last(t, f.lead).ID, runner.Outcome{Status: store.RunFailed, Error: offlineMsg, ToolUses: []string{"Bash"}})
	if waits, _ := f.st.HasUndelivered(f.lead.ID); waits {
		t.Fatal("the message would be done twice")
	}
	if !f.hasMessage(f.lead.ID, "Run failed") {
		t.Fatal("the user does not know it stopped halfway")
	}
}
