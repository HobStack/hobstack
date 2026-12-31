//go:build !windows

package term

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"
)

func open(t *testing.T, m *Manager, dir string) *Session {
	t.Helper()
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("HOME", t.TempDir()) // not the user's own profile
	s, err := m.Open(1, 2, dir, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.CloseAll)
	return s
}

// waitFor reads until the output holds want.
func waitFor(t *testing.T, got []byte, live <-chan []byte, want string) {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for !bytes.Contains(got, []byte(want)) {
		select {
		case b, ok := <-live:
			if !ok {
				t.Fatalf("closed before %q; got %q", want, got)
			}
			got = append(got, b...)
		case <-timeout:
			t.Fatalf("no %q in %q", want, got)
		}
	}
}

func TestShellRunsInFolderAndReplays(t *testing.T) {
	m := NewManager()
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	s := open(t, m, dir)
	replay, live, detach := s.Attach()
	s.Input([]byte("pwd; tty; echo a$((40+2))b\n"))
	waitFor(t, replay, live, dir)
	detach()

	replay, live, detach = s.Attach() // another page: the old output comes first
	defer detach()
	waitFor(t, replay, live, "a42b")
	if m.Get(9, s.ID) != nil {
		t.Error("the session is visible from another project")
	}
}

func TestResize(t *testing.T) {
	s := open(t, NewManager(), t.TempDir())
	replay, live, detach := s.Attach()
	defer detach()
	if err := s.Resize(133, 41); err != nil {
		t.Fatal(err)
	}
	s.Input([]byte("stty size\n"))
	waitFor(t, replay, live, "41 133")
}

func TestExitRemovesTheSession(t *testing.T) {
	m := NewManager()
	s := open(t, m, t.TempDir())
	s.Input([]byte("exit\n"))
	select {
	case <-s.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("still running after exit")
	}
	if len(m.List(1)) != 0 {
		t.Error("the ended session is still listed")
	}
}

func TestCloseEndsARunningCommand(t *testing.T) {
	m := NewManager()
	s := open(t, m, t.TempDir())
	s.Input([]byte("trap '' HUP; sleep 300\n")) // ignores the hang up: needs the kill
	for end := time.Now().Add(10 * time.Second); !m.List(1)[0].Busy; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("not busy while sleep runs")
		}
	}
	fg := s.pty.(*unixPTY).foreground()
	s.Close()
	for end := time.Now().Add(5 * time.Second); alive(fg); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the command outlived its terminal")
		}
	}
}

func TestOutputKeptIsBounded(t *testing.T) {
	s := &Session{subs: map[chan []byte]struct{}{}}
	for range 100 {
		s.publish(append(bytes.Repeat([]byte("x"), 9999), '\n'))
	}
	if len(s.out) > keepOutput || len(s.out)%10000 != 0 {
		t.Errorf("kept %d bytes, want whole lines under %d", len(s.out), keepOutput)
	}
}
