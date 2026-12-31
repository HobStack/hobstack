//go:build darwin && cgo

package main

import (
	"testing"
	"time"

	"hobstack/internal/appprefs"
)

// In full screen the frame is the screen's: the one to come back to stays, and the next start knows it was in full screen.
func TestWindowStateFullScreen(t *testing.T) {
	root := t.TempDir()
	windowHooks.Lock()
	windowHooks.root = root
	windowHooks.Unlock()
	t.Cleanup(func() {
		windowHooks.Lock()
		windowHooks.root = ""
		windowHooks.Unlock()
	})
	saved := func(full bool, want appprefs.Frame) {
		t.Helper()
		var p appprefs.Prefs
		for range 60 {
			if p = appprefs.Load(root); p.Full == full && p.Frame != nil && *p.Frame == want {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("saved %+v full %v, want %+v full %v", p.Frame, p.Full, want, full)
	}
	small := appprefs.Frame{X: 100, Y: 80, W: 1200, H: 800}
	goWindowState(100, 80, 1200, 800, 1, 0)
	saved(false, small)
	goWindowState(0, 0, 2056, 1329, 1, 1)
	saved(true, small)
	goWindowState(100, 80, 1200, 800, 1, 0)
	saved(false, small)
}
