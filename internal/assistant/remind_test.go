package assistant

import (
	"strings"
	"testing"
	"time"

	"hobstack/internal/remind"
	"hobstack/internal/runner"
	"hobstack/internal/store"
)

func TestRemindUser(t *testing.T) {
	e := newEnv(t)
	clock := remind.New(e.st, func(r store.Reminder) { e.m.Remind(r.Text) })
	defer clock.Close()
	e.m.SetClock(clock)
	if _, err := e.m.Send("remind me", Page{}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.call(t, "remind_user", map[string]any{"text": "Call Ana", "in_seconds": float64(600)}); err != nil {
		t.Fatal(err)
	}
	if out, err := e.call(t, "get_overview", nil); err != nil || !strings.Contains(out, "Call Ana") {
		t.Fatal(out, err)
	}
	list, _ := clock.Waiting(0)
	if _, err := e.call(t, "cancel_reminder", map[string]any{"reminder": float64(list[0].ID)}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.call(t, "cancel_reminder", map[string]any{"reminder": float64(list[0].ID)}); err == nil {
		t.Fatal("cancelled twice")
	}
	if _, err := e.call(t, "remind_user", map[string]any{"text": "Ten seconds went by", "in_seconds": 0.05}); err != nil {
		t.Fatal(err)
	}
	e.f.finish(0, runner.Outcome{Status: "done", Result: "Set."})
	for i := 0; ; i++ {
		if msgs := e.messages(t); msgs[len(msgs)-1].Text == "Ten seconds went by" || func() bool { return len(msgs) > 1 && msgs[len(msgs)-2].Text == "Ten seconds went by" }() {
			break
		}
		if i > 200 {
			t.Fatal("not told")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n := e.m.Status().Nudge; n == nil || n.Say != "Ten seconds went by" {
		t.Fatalf("the bubble would say %+v", n)
	}
}
