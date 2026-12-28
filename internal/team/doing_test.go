package team

import (
	"encoding/json"
	"testing"
	"time"

	"hobstack/internal/events"
	"hobstack/internal/runner"
)

// Every open page learns at once that an agent started or stopped working, and how the run ended.
func TestDoingEvents(t *testing.T) {
	f := setup(t)
	ch, stop := f.tm.hub.Subscribe(events.AppStream)
	defer stop()
	next := func() (doing, last string) {
		t.Helper()
		for {
			select {
			case raw := <-ch:
				var ev struct {
					Type string
					Data struct{ Doing, LastRun string }
				}
				if err := json.Unmarshal(raw, &ev); err != nil {
					t.Fatal(err)
				}
				if ev.Type == "doing" {
					return ev.Data.Doing, ev.Data.LastRun
				}
			case <-time.After(3 * time.Second):
				t.Fatal("no doing event")
			}
		}
	}
	for _, end := range []string{"done", "failed"} {
		f.tm.UserMessage(f.lead.ID, "hello", nil)
		if err := f.tm.Reconcile(f.p.ID); err != nil {
			t.Fatal(err)
		}
		if doing, _ := next(); doing != "chat" {
			t.Fatalf("started: %q", doing)
		}
		f.fs.finish(f.fs.last(t, f.lead).ID, runner.Outcome{Status: end, Error: "x"})
		if doing, last := next(); doing != "" || last != end {
			t.Fatalf("ended: %q %q, want %q", doing, last, end)
		}
	}
}
