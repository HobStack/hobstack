package main

import (
	"strings"
	"testing"

	"hobstack/internal/appprefs"
)

// a 1920x1080 monitor at 100% with a 48 px taskbar, and at its right a 4K one at 150%
var (
	deskMain  = deskScreen{X: 0, Y: 0, W: 1920, H: 1032, Scale: 1}
	deskRight = deskScreen{X: 1920, Y: 0, W: 3840, H: 2088, Scale: 1.5}
)

func TestDeskOrigin(t *testing.T) {
	both := []deskScreen{deskMain, deskRight}
	pt := func(x, y float64) *appprefs.Point { return &appprefs.Point{X: x, Y: y} }
	cases := []struct {
		name    string
		saved   *appprefs.Point
		screens []deskScreen
		x, y    int
	}{
		{"first time: bottom right, over the taskbar", nil, both, 1920 - 90 - 24, 1032 - 90 - 24},
		{"first time on a scaled screen", nil, []deskScreen{deskRight}, 1920 + 3840 - 135 - 36, 2088 - 135 - 36},
		{"saved kept", pt(100, 200), both, 100, 200},
		{"saved on the scaled screen", pt(3000, 1000), both, 3000, 1000},
		{"its monitor is gone", pt(3000, 1000), []deskScreen{deskMain}, 1806, 918},
		{"over the taskbar: pulled up", pt(100, 960), both, 100, 942},
		{"no screens", pt(1, 2), nil, 0, 0},
	}
	for _, c := range cases {
		if x, y := deskOrigin(c.saved, c.screens); x != c.x || y != c.y {
			t.Errorf("%s: got %d,%d, want %d,%d", c.name, x, y, c.x, c.y)
		}
	}
}

func TestDeskThrow(t *testing.T) {
	// up and slightly right, on the scaled screen: it ends at that screen's top, and never leaves it
	way, ms := deskThrow(3000, 1000, 100, -3000, deskRight)
	if len(way) == 0 || ms <= 0 {
		t.Fatal("not thrown")
	}
	end := way[len(way)-1]
	if end.Y != 0 || end.X <= 3000 {
		t.Errorf("ends at %v, want the top edge, to the right of the start", end)
	}
	for _, p := range way {
		if p.X < 1920 || p.Y < 0 || int(p.X)+135 > 1920+3840 || int(p.Y)+135 > 2088 {
			t.Fatalf("leaves its screen: %v", p)
		}
	}
	// 1200 px a second is 800 points a second at 150%: a plain drop
	if way, _ := deskThrow(3000, 1000, 0, -1200, deskRight); way != nil {
		t.Error("a slow hand threw it")
	}
}

func TestParseFloatMessage(t *testing.T) {
	if m := parseFloatMessage(`"ready"`); m.Kind != "ready" {
		t.Errorf("ready: %+v", m)
	}
	if m := parseFloatMessage(`"none"`); m.Kind != "none" {
		t.Errorf("none: %+v", m)
	}
	m := parseFloatMessage(`{"bubble":"hi\u0000 there","asked":true,"fade":5000}`)
	if m.Kind != "bubble" || m.Line != "hi there" || !m.Asked || m.Fade != 5000 {
		t.Errorf("bubble: %+v", m)
	}
	if m := parseFloatMessage(`{"bubble":""}`); m.Kind != "bubble" || m.Line != "" {
		t.Errorf("bubble taken back: %+v", m)
	}
	if m := parseFloatMessage(`{"bubble":"` + strings.Repeat("é", 900) + `"}`); len([]rune(m.Line)) > maxBubbleRunes {
		t.Error("a long line is not cut")
	}
	if m := parseFloatMessage(`{"open":"#/p/3/chat/7"}`); m.Kind != "open" || m.Line != "#/p/3/chat/7" {
		t.Errorf("open: %+v", m)
	}
	if m := parseFloatMessage(`{"open":"#/quick"}`); m.Kind != "open" || m.Line != "#/kai" {
		t.Errorf("no small window here: %+v", m)
	}
	for _, raw := range []string{`{"open":"https://x.test/"}`, `{"open":""}`, ``, `7`, `null`, `"open"`, `{"x":1}`, `{"bubble":5}`} {
		if m := parseFloatMessage(raw); m.Kind != "" {
			t.Errorf("%s: %+v", raw, m)
		}
	}
}

func TestPlaceBubble(t *testing.T) {
	const w, h = 200, 60
	// the icon at the right of the screen: the bubble at its left, the tail at the icon's middle
	b := placeBubble(1800, 500, w, h, deskMain)
	if !b.Left || b.X != 1800-w+8 || b.Y+int(b.Tail) != 545 {
		t.Errorf("right side: %+v", b)
	}
	if b := placeBubble(100, 500, w, h, deskMain); b.Left || b.X != 100+90-8 {
		t.Errorf("left side: %+v", b)
	}
	// in the corner it stays on the screen and the tail inside the bubble
	b = placeBubble(1830, 942, w, h, deskMain)
	if b.Y+h > 1032 || b.Tail > h-14 {
		t.Errorf("bottom: %+v", b)
	}
	if b := placeBubble(1830, 0, w, 100, deskMain); b.Y < 0 || b.Tail < 14 {
		t.Errorf("top: %+v", b)
	}
}

func TestBubblePixels(t *testing.T) {
	const w, h, pad = 120, 60, 12
	text := make([]byte, w*h)
	text[30*w+60] = 255
	px := bubblePixels(w, h, pad, true, 30, 1, text)
	const row = w + 2*pad
	if len(px) != row*(h+2*pad)*4 {
		t.Fatalf("%d bytes", len(px))
	}
	at := func(x, y int) [4]byte { return [4]byte(px[((y+pad)*row+x+pad)*4:][:4]) }
	if at(40, 30) != [4]byte{46, 38, 33, 255} {
		t.Errorf("the body: %v", at(40, 30))
	}
	if at(60, 30) != [4]byte{242, 242, 242, 255} {
		t.Errorf("the text: %v", at(60, 30))
	}
	if a := at(w-6, 30)[3]; a != 255 { // the tail, at the right edge of a bubble at the icon's left
		t.Errorf("the tail: %d", a)
	}
	if a := at(0, 0)[3]; a > 90 { // outside the round corner: only the shadow
		t.Errorf("the corner: %d", a)
	}
	if px[3] != 0 {
		t.Errorf("the picture's corner is not clear: %d", px[3])
	}
	for i := 0; i < len(px); i += 4 { // premultiplied, as UpdateLayeredWindow wants
		if px[i] > px[i+3] || px[i+1] > px[i+3] || px[i+2] > px[i+3] {
			t.Fatalf("pixel %d is not premultiplied: %v", i/4, px[i:i+4])
		}
	}
}
