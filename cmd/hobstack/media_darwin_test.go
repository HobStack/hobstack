//go:build darwin && cgo

package main

import "testing"

func TestMediaState(t *testing.T) {
	full, awake, helper := rect{0, 0, 1920, 1080}, "NoDisplaySleepAssertion", "/Applications/Player.app/Contents/Frameworks/Helper.app/Contents/MacOS/helper"
	cases := []struct {
		name   string
		window rect
		layer  int
		notch  float64
		holder int
		kind   string
		path   string
		want   int
	}{
		{"a video on the whole screen", full, 0, 0, 10, awake, "", 2},
		{"the other name of the same assertion", full, 0, 0, 10, "PreventUserIdleDisplaySleep", "", 2},
		{"held by the app's helper", full, 0, 0, 11, awake, helper, 2},
		{"only music", full, 0, 0, 10, "NoIdleSleepAssertion", "", 1},
		{"caffeinate, not the app on screen", full, 0, 0, 11, awake, "/usr/bin/caffeinate", 1},
		{"a video in a window", rect{0, 25, 1920, 1055}, 0, 0, 10, awake, "", 0},
		{"the same below a notch", rect{0, 25, 1920, 1055}, 0, 32, 10, awake, "", 2},
		{"full screen on the other monitor", rect{1920, 0, 1920, 1080}, 0, 0, 10, awake, "", 0},
		{"an overlay, not an app's window", full, 25, 0, 10, awake, "", 0},
	}
	for _, c := range cases {
		if got := mediaCase(c.window, c.layer, c.notch, c.holder, c.kind, c.path); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}
