package team

import "testing"

// A running task stopped through the assistant says so when its run ends.
func TestStoppedTextVia(t *testing.T) {
	if got := stoppedByUser("Pixel", "Kai"); got != "You stopped Pixel (via Kai); it waits in Queued until you resume it" {
		t.Fatal(got)
	}
	if got := stoppedByUser("Pixel", ""); got != "You stopped Pixel; it waits in Queued until you resume it" {
		t.Fatal(got)
	}
}
