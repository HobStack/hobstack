package team

import (
	"testing"
	"time"

	"hobstack/internal/remind"
	"hobstack/internal/store"
)

// A lead's message at a set time: in its chat and as a notice; only in the chat while the user reads it.
func TestNotifyLater(t *testing.T) {
	f := setup(t)
	told := make(chan store.Reminder, 5)
	clock := remind.New(f.st, func(r store.Reminder) { told <- r })
	defer clock.Close()
	f.tm.SetClock(clock)
	reading := false
	f.tm.SetNoticeHooks(func(int64) bool { return reading }, nil)
	c := f.leadCaller()
	c.IsRoot = true

	if _, err := f.tm.NotifyLater(f.workerCaller(f.rook, 0), "Tea", float64(1), "", false); err == nil {
		t.Fatal("an agent with a lead set one")
	}
	if _, err := f.tm.NotifyLater(c, "Later", float64(600), "", false); err != nil {
		t.Fatal(err)
	}
	if txt, err := f.tm.NotifyLater(c, "", nil, "", true); err != nil || txt != "1 waiting notices cancelled." {
		t.Fatal(txt, err)
	}
	if _, err := f.tm.NotifyLater(c, "Tea is ready", 0.05, "", false); err != nil {
		t.Fatal(err)
	}
	var r store.Reminder
	select {
	case r = <-told:
	case <-time.After(3 * time.Second):
		t.Fatal("not told")
	}
	f.tm.Remind(r)
	if list, _ := f.st.ListNotices(0); len(list) != 1 || list[0].Text != "Tea is ready" {
		t.Fatalf("%+v", list)
	}
	if !f.hasMessage(f.lead.ID, "Tea is ready") {
		t.Fatal("not in its chat")
	}
	f.tm.SeeNotice(f.lead.ID)
	reading = true
	f.tm.Remind(r)
	if list, _ := f.st.ListNotices(0); len(list) != 0 {
		t.Fatal("popped up over the chat being read")
	}
	f.tm.Remind(store.Reminder{AgentID: 9999, Text: "x"}) // deleted meanwhile
}
