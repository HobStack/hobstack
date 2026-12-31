package main

import (
	"encoding/json"
	"math"
	"strings"

	"hobstack/internal/appprefs"
)

// The logic of the desktop icon on Windows (floating_windows.go) that needs no Windows, so it is tested everywhere. Windows counts in
// physical pixels with y going down; floating_logic.go in points with y going up. Each screen has its own scale, so every
// calculation is made in the points of the one screen the icon is on.

// deskScreen: a monitor's work area (without the taskbar) in pixels, and its scale (1.5 = 150%).
type deskScreen struct {
	X, Y, W, H int
	Scale      float64
}

type deskPoint struct{ X, Y int }

// iconSize: the icon window's side on this screen, in pixels.
func (s deskScreen) iconSize() int { return int(math.Round(floatSize * s.Scale)) }

func (s deskScreen) points() rect {
	k := s.Scale
	return rect{float64(s.X) / k, -float64(s.Y+s.H) / k, float64(s.W) / k, float64(s.H) / k}
}

// toPoints / toPixels: the icon's place, its top left corner in pixels <-> its bottom left one in points.
func (s deskScreen) toPoints(x, y float64) appprefs.Point {
	return appprefs.Point{X: x / s.Scale, Y: -y/s.Scale - floatSize}
}

func (s deskScreen) toPixels(p appprefs.Point) deskPoint {
	return deskPoint{int(math.Round(p.X * s.Scale)), int(math.Round((-p.Y - floatSize) * s.Scale))}
}

// deskScreenAt: the screen nearest to (x, y); screens is not empty.
func deskScreenAt(x, y int, screens []deskScreen) deskScreen {
	best, bestDist := screens[0], math.Inf(1)
	for _, s := range screens {
		dx := float64(max(s.X-x, 0, x-(s.X+s.W)))
		dy := float64(max(s.Y-y, 0, y-(s.Y+s.H)))
		if d := dx*dx + dy*dy; d < bestDist {
			best, bestDist = s, d
		}
	}
	return best
}

// deskOrigin: where the icon goes as it is shown (pixels): the saved place while its middle is on a screen, else the bottom right
// corner of the main one (screens[0]).
func deskOrigin(saved *appprefs.Point, screens []deskScreen) (x, y int) {
	if len(screens) == 0 {
		return 0, 0
	}
	if saved != nil {
		for _, s := range screens {
			mx, my := saved.X+floatSize/2*s.Scale, saved.Y+floatSize/2*s.Scale
			if mx >= float64(s.X) && mx <= float64(s.X+s.W) && my >= float64(s.Y) && my <= float64(s.Y+s.H) {
				p := deskClamp(int(saved.X), int(saved.Y), s)
				return p.X, p.Y
			}
		}
	}
	s := screens[0]
	p := s.toPixels(floatOrigin(nil, []rect{s.points()}))
	return p.X, p.Y
}

// deskClamp: the icon pulled fully inside the screen s.
func deskClamp(x, y int, s deskScreen) deskPoint {
	return s.toPixels(floatClamp(s.toPoints(float64(x), float64(y)), []rect{s.points()}))
}

// deskThrow: the way of an icon let go at (x, y) with this speed (pixels a second), floatRate places a second; nil = not a throw.
func deskThrow(x, y int, vx, vy float64, s deskScreen) (way []deskPoint, ms float64) {
	path, ms := floatThrow(s.toPoints(float64(x), float64(y)), vx/s.Scale, -vy/s.Scale, []rect{s.points()})
	for _, p := range path {
		way = append(way, s.toPixels(p))
	}
	return way, ms
}

// floatMessage: what the icon's page tells (float.js tell). Kind "ready" = it draws the assistant, "none" = there is no assistant,
// "bubble" = words beside the icon ("" = take them back), "open" = a click while it has something to say: the page Line, "" = nothing known.
type floatMessage struct {
	Kind  string
	Line  string
	Asked bool    // a reminder the user asked for: shown while the icon is quiet too
	Fade  float64 // ms until it goes by itself, 0 = stays
}

const maxBubbleRunes = 300

func parseFloatMessage(raw string) floatMessage {
	var word string
	if json.Unmarshal([]byte(raw), &word) == nil {
		if word == "ready" || word == "none" {
			return floatMessage{Kind: word}
		}
		return floatMessage{}
	}
	var b struct {
		Bubble *string `json:"bubble"`
		Open   string  `json:"open"`
		Asked  bool    `json:"asked"`
		Fade   float64 `json:"fade"`
	}
	if json.Unmarshal([]byte(raw), &b) != nil {
		return floatMessage{}
	}
	if route := windowHash(b.Open); route != "" {
		if route == "#/quick" { // the small window is only on macOS for now
			route = "#/kai"
		}
		return floatMessage{Kind: "open", Line: route}
	}
	if b.Bubble == nil {
		return floatMessage{}
	}
	line := []rune(strings.ReplaceAll(*b.Bubble, "\x00", "")) // a NUL would end the text for Windows
	if len(line) > maxBubbleRunes {
		line = append(line[:maxBubbleRunes-1], '…')
	}
	return floatMessage{Kind: "bubble", Line: string(line), Asked: b.Asked, Fade: b.Fade}
}

// The bubble, in points (as on macOS: HS_BUBBLE_* in floating_darwin.go).
const (
	bubbleText   = 230.0 // the widest line
	bubbleTail   = 8.0
	bubbleRound  = 14.0
	bubbleShadow = 12.0 // the room around it for its shadow
)

// bubbleSpot: the bubble's top left corner (pixels, without the shadow's room); Left = it is at the icon's left, so its tail is on
// its right edge; Tail = the tail's height, from its top.
type bubbleSpot struct {
	X, Y int
	Left bool
	Tail float64
}

// placeBubble: beside the icon at (x, y), on the side with more room, inside the screen.
func placeBubble(x, y, w, h int, s deskScreen) bubbleSpot {
	k, size := s.Scale, s.iconSize()
	px := func(v float64) int { return int(math.Round(v * k)) }
	mid := y + size/2
	b := bubbleSpot{Left: x+size/2 > s.X+s.W/2}
	if b.Left {
		b.X = x - w + px(8)
	} else {
		b.X = x + size - px(8)
	}
	b.Y = max(min(mid-h/2-px(6), s.Y+s.H-h-px(4)), s.Y+px(4))
	b.Tail = min(max(float64(mid-b.Y), bubbleRound*k), float64(h)-bubbleRound*k)
	return b
}

// bubblePixels draws the bubble, w x h with its tail, and pad pixels of shadow around it: rows from the top, each pixel B G R A with
// the color already multiplied by the alpha. text: how much of each of the w x h pixels its letters cover (0..255).
func bubblePixels(w, h, pad int, left bool, tail, scale float64, text []byte) []byte {
	x0, x1 := bubbleTail*scale, float64(w) // the body, without the tail
	edge, tip := x0, 0.0
	if left {
		x0, x1 = 0, float64(w)-bubbleTail*scale
		edge, tip = x1, float64(w)
	}
	r := min(bubbleRound*scale, float64(h)/2)
	// how far (x, y) is from the round body's edge, negative inside
	body := func(x, y float64) float64 {
		dx := max(x0+r-x, x-(x1-r))
		dy := max(r-y, y-(float64(h)-r))
		return math.Hypot(max(dx, 0), max(dy, 0)) + min(max(dx, dy), 0) - r
	}
	inTail := func(x, y float64) bool {
		if (x-edge)*(x-tip) > 0 {
			return false
		}
		return math.Abs(y-tail) <= 7*scale*(x-tip)/(edge-tip)
	}
	const n = 4 // n x n samples where the edge passes
	cover := func(x, y int) float64 {
		cx, cy := float64(x)+0.5, float64(y)+0.5
		if d := body(cx, cy); d < -1 {
			return 1
		} else if d > 1 && (cx-edge)*(cx-tip) > 2*scale*scale {
			return 0
		}
		in := 0
		for i := 0; i < n; i++ {
			for j := 0; j < n; j++ {
				sx, sy := float64(x)+(float64(i)+0.5)/n, float64(y)+(float64(j)+0.5)/n
				if body(sx, sy) <= 0 || inTail(sx, sy) {
					in++
				}
			}
		}
		return float64(in) / (n * n)
	}
	row := w + 2*pad
	out := make([]byte, row*(h+2*pad)*4)
	for y := -pad; y < h+pad; y++ {
		for x := -pad; x < w+pad; x++ {
			c := cover(x, y)
			// the shadow: black, a little lower than the bubble, gone at the end of its room
			far := min(max(1-max(body(float64(x)+0.5, float64(y)+0.5-2*scale), 0)/max(float64(pad)-2*scale-1, 1), 0), 1)
			a := c + (1-c)*0.3*far*far
			t := 0.0
			if x >= 0 && x < w && y >= 0 && y < h {
				t = float64(text[y*w+x]) / 255
			}
			p := out[((y+pad)*row+x+pad)*4:]
			for i, back := range [3]float64{46, 38, 33} { // B G R, as on macOS
				p[i] = byte(math.Round(c * (back + (242-back)*t)))
			}
			p[3] = byte(math.Round(255 * a))
		}
	}
	return out
}
