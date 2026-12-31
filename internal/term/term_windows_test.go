package term

import (
	"bytes"
	"testing"
	"time"
)

// The shell on a real pseudo console: output, size, a running command, the end.
func TestConPTY(t *testing.T) {
	if !Supported() {
		t.Skip("no ConPTY on this Windows")
	}
	m := NewManager()
	t.Cleanup(m.CloseAll)
	s, err := m.Open(1, 2, t.TempDir(), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	got, live, detach := s.Attach()
	defer detach()
	if err := s.Resize(120, 30); err != nil {
		t.Fatal(err)
	}
	s.Input([]byte("echo hi-$(40+2)\r"))
	timeout := time.After(60 * time.Second) // PowerShell's first start is slow
	for !bytes.Contains(got, []byte("hi-42")) {
		select {
		case b, ok := <-live:
			if !ok {
				t.Fatalf("closed early: %q", got)
			}
			got = append(got, b...)
		case <-timeout:
			t.Fatalf("no output: %q", got)
		}
	}
	s.Input([]byte("ping -n 60 127.0.0.1\r"))
	for end := time.Now().Add(20 * time.Second); m.Busy() == 0; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("not busy while ping runs")
		}
	}
	go func() { // keeps reading, as a page does
		for range live {
		}
	}()
	s.Close()
	if len(m.List(1)) != 0 {
		t.Error("the closed terminal is still listed")
	}
}
