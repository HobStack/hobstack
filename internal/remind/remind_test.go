package remind

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hobstack/internal/store"
)

func open(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestWhen(t *testing.T) {
	now := time.Date(2026, 12, 28, 16, 0, 30, 0, time.Local)
	day := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, time.Local) }
	for _, c := range []struct {
		in   any
		at   string
		want time.Time
	}{
		{float64(10), "", now.Add(10 * time.Second)}, {"90", "", now.Add(90 * time.Second)}, {nil, "", now},
		{nil, "17:00", day(28, 17, 0)}, {nil, "16:00", day(29, 16, 0)}, {nil, "2026-12-31 09:05", day(31, 9, 5)}, {nil, "2026-12-31T09:05", day(31, 9, 5)},
	} {
		if got, err := When(c.in, c.at, now); err != nil || !got.Equal(c.want) {
			t.Errorf("%v %q: %v %v, want %v", c.in, c.at, got, err, c.want)
		}
	}
	for _, c := range []struct {
		in any
		at string
	}{{float64(-1), ""}, {"soon", ""}, {"NaN", ""}, {float64(1e12), ""}, {float64(5), "17:00"}, {nil, "5pm"}, {nil, "2026-12-01 10:00"}, {nil, "2030-01-01 10:00"}} {
		if got, err := When(c.in, c.at, now); err == nil {
			t.Errorf("%v %q accepted: %v", c.in, c.at, got)
		}
	}
}

func TestToldOnceInOrder(t *testing.T) {
	told := make(chan store.Reminder, 9)
	c := New(open(t), func(r store.Reminder) { told <- r })
	defer c.Close()
	for _, x := range []struct {
		text string
		in   float64
	}{{"second", 0.4}, {"never", 0.5}, {"first", 0.1}} {
		if _, err := c.Add(0, x.text, x.in, ""); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := c.Waiting(0)
	if len(list) != 3 || list[2].Text != "never" {
		t.Fatalf("%+v", list)
	}
	if n, err := c.Cancel(7, list[2].ID); n != 0 || err != nil {
		t.Fatal("cancelled someone else's")
	}
	if n, err := c.Cancel(0, list[2].ID); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	for _, want := range []string{"first", "second"} {
		select {
		case r := <-told:
			if r.Text != want {
				t.Fatalf("%q, want %q", r.Text, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("not told: " + want)
		}
	}
	select {
	case r := <-told:
		t.Fatalf("told again: %+v", r)
	case <-time.After(300 * time.Millisecond):
	}
}

// HobStack was closed when it came due.
func TestToldAtStart(t *testing.T) {
	st := open(t)
	old := store.Reminder{Text: "Call Ana", DueAt: time.Now().Add(-time.Hour)}
	if err := st.AddReminder(&old); err != nil {
		t.Fatal(err)
	}
	var told []string
	c := New(st, func(r store.Reminder) { told = append(told, r.Text) })
	defer c.Close()
	c.Start()
	if len(told) != 1 || !strings.HasPrefix(told[0], "Call Ana (") {
		t.Fatalf("%q", told)
	}
}

func TestAddLimits(t *testing.T) {
	c := New(open(t), func(store.Reminder) {})
	defer c.Close()
	for _, text := range []string{" ", strings.Repeat("a", MaxText+1)} {
		if _, err := c.Add(0, text, float64(60), ""); err == nil {
			t.Fatalf("accepted %q", text)
		}
	}
	for i := 0; i < maxWaiting; i++ {
		if _, err := c.Add(0, "x", float64(60), ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.Add(0, "x", float64(60), ""); err == nil {
		t.Fatal("no limit")
	}
	if n, _ := c.Cancel(0, 0); n != maxWaiting {
		t.Fatal(n)
	}
}
