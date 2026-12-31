package store

import (
	"testing"
	"time"
)

func newFollow(t *testing.T, s *Store, pid int64) Follow {
	t.Helper()
	f := Follow{ProjectID: pid, Kind: FollowMessage, AgentID: 7, About: "add a search box"}
	if err := s.AddFollow(&f); err != nil {
		t.Fatal(err)
	}
	return f
}

func waiting(t *testing.T, s *Store) []FollowEvent {
	t.Helper()
	evs, err := s.WaitingFollowEvents()
	if err != nil {
		t.Fatal(err)
	}
	return evs
}

func TestFollowRoundTrip(t *testing.T) {
	s := newStore(t)
	p, _ := newProject(t, s)
	f := newFollow(t, s, p.ID)
	for range 2 { // the same item twice is one item
		if err := s.AddFollowItem(f.ID, FollowTask, 12); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AddFollowItem(f.ID, FollowMessage, 3); err != nil {
		t.Fatal(err)
	}
	items, err := s.FollowItems(f.ID)
	if err != nil || len(items.Tasks) != 1 || items.Tasks[0] != 12 || len(items.Messages) != 1 || items.Messages[0] != 3 {
		t.Fatalf("%+v %v", items, err)
	}
	open, err := s.OpenFollows(0)
	if err != nil || len(open) != 1 || open[0].About != "add a search box" || open[0].AgentID != 7 || open[0].Status != FollowOpen {
		t.Fatalf("%+v %v", open, err)
	}
	f.Seen, f.Status = `{"x":1}`, FollowEnded
	if err := s.SaveFollow(f, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetFollow(f.ID)
	if err != nil || got.Seen != `{"x":1}` || got.Status != FollowEnded || got.EndedAt == nil {
		t.Fatalf("%+v %v", got, err)
	}
	if open, _ := s.OpenFollows(p.ID); len(open) != 0 {
		t.Fatalf("still open: %+v", open)
	}
}

// News of one thing that did not reach the assistant yet is replaced by the newer one; once it did, it is new again.
func TestFollowEventsOncePerKey(t *testing.T) {
	s := newStore(t)
	p, _ := newProject(t, s)
	f := newFollow(t, s, p.ID)
	save := func(text string) {
		t.Helper()
		if err := s.SaveFollow(f, []FollowEvent{{Key: "task:12", Text: text}}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	save("waits for review")
	save("done")
	evs := waiting(t, s)
	if len(evs) != 1 || evs[0].Text != "done" || evs[0].FollowID != f.ID {
		t.Fatalf("%+v", evs)
	}
	if err := s.MarkFollowEventsDelivered([]int64{evs[0].ID}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if evs := waiting(t, s); len(evs) != 0 {
		t.Fatalf("%+v", evs)
	}
	save("deleted")
	if evs := waiting(t, s); len(evs) != 1 || evs[0].Text != "deleted" {
		t.Fatalf("%+v", evs)
	}
}

func TestDeleteProjectDropsFollows(t *testing.T) {
	s := newStore(t)
	p, _ := newProject(t, s)
	f := newFollow(t, s, p.ID)
	if err := s.SaveFollow(f, []FollowEvent{{Key: "k", Text: "x"}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteProject(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetFollow(f.ID); err != ErrNotFound {
		t.Fatalf("follow kept: %v", err)
	}
	if evs := waiting(t, s); len(evs) != 0 {
		t.Fatalf("events kept: %+v", evs)
	}
}

func TestWakeCountResetsPerDay(t *testing.T) {
	s := newStore(t)
	day := time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)
	for range 3 {
		if err := s.CountWake(day); err != nil {
			t.Fatal(err)
		}
	}
	w, err := s.WakeState(day)
	if err != nil || w.Today != 3 || !w.Last.Equal(day) {
		t.Fatalf("%+v %v", w, err)
	}
	next := day.Add(24 * time.Hour)
	if w, _ := s.WakeState(next); w.Today != 0 || !w.Last.Equal(day) {
		t.Fatalf("%+v", w)
	}
	if err := s.CountWake(next); err != nil {
		t.Fatal(err)
	}
	if w, _ := s.WakeState(next); w.Today != 1 {
		t.Fatalf("%+v", w)
	}
	if err := s.TellWakeLimit(next); err != nil {
		t.Fatal(err)
	}
	if w, _ := s.WakeState(next); !w.Told {
		t.Fatal("not told")
	}
	if w, _ := s.WakeState(next.Add(24 * time.Hour)); w.Told {
		t.Fatal("told on another day")
	}
}

func TestFollowExchangesReset(t *testing.T) {
	s := newStore(t)
	p, _ := newProject(t, s)
	f := newFollow(t, s, p.ID)
	for range 2 {
		if ok, err := s.CountExchange(f.ID, 5); err != nil || !ok {
			t.Fatal(err)
		}
	}
	if got, _ := s.GetFollow(f.ID); got.Exchanges != 2 {
		t.Fatalf("%+v", got)
	}
	if err := s.ResetExchanges(); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetFollow(f.ID); got.Exchanges != 0 {
		t.Fatalf("%+v", got)
	}
}
