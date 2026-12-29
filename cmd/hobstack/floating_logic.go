package main

import (
	"math"

	"hobstack/internal/appprefs"
)

// rect: a screen's visible frame in points (macOS: origin bottom-left).
type rect struct{ X, Y, W, H float64 }

const (
	floatSize   = 90.0 // the floating button's side: the icon and the room it moves in (HS_FLOAT_SIZE)
	floatMargin = 24.0 // the default corner's distance from the screen's edges
)

// floatOrigin picks where the floating button goes: the saved origin, pulled inside its screen, while the button's middle is
// on one of the screens (a monitor may have been unplugged since), otherwise the bottom-right corner of the main screen
// (screens[0]). With no screens it returns {0, 0}.
func floatOrigin(saved *appprefs.Point, screens []rect) appprefs.Point {
	if len(screens) == 0 {
		return appprefs.Point{}
	}
	if saved != nil {
		for _, s := range screens {
			cx, cy := saved.X+floatSize/2, saved.Y+floatSize/2
			if cx >= s.X && cy >= s.Y && cx <= s.X+s.W && cy <= s.Y+s.H {
				return floatClamp(*saved, []rect{s})
			}
		}
	}
	s := screens[0]
	return appprefs.Point{X: s.X + s.W - floatSize - floatMargin, Y: s.Y + floatMargin}
}

// floatClamp: where a dragged button settles. The panel can be dragged over the menu bar, the Dock or across two
// monitors, but floatOrigin only restores an origin whose whole button is inside a visible frame; so the button is
// pulled fully inside the visible frame nearest to its center (the Dock and the menu bar are outside every visible
// frame). What is saved is then always restored at the next start. With no screens p is returned unchanged.
func floatClamp(p appprefs.Point, screens []rect) appprefs.Point {
	if len(screens) == 0 {
		return p
	}
	cx, cy := p.X+floatSize/2, p.Y+floatSize/2
	best, bestDist := screens[0], math.Inf(1)
	for _, s := range screens {
		dx := max(s.X-cx, 0, cx-(s.X+s.W))
		dy := max(s.Y-cy, 0, cy-(s.Y+s.H))
		if d := dx*dx + dy*dy; d < bestDist {
			best, bestDist = s, d
		}
	}
	return appprefs.Point{
		X: min(max(p.X, best.X), best.X+best.W-floatSize),
		Y: min(max(p.Y, best.Y), best.Y+best.H-floatSize),
	}
}

// The small window of the floating button: its size at first and the least it can be (HS_QUICK_MIN).
const (
	quickW, quickH = 400.0, 560.0
	quickMin       = 320.0
	quickMax       = 4000.0
)

// quickSize: the saved size when it makes sense, else the first one. A size larger than the screen is cut as the window is
// placed, not here: it is right again on the larger screen.
func quickSize(saved *appprefs.Size) appprefs.Size {
	if saved == nil || !(saved.W > 0 && saved.H > 0) {
		return appprefs.Size{W: quickW, H: quickH}
	}
	return appprefs.Size{W: min(max(saved.W, quickMin), quickMax), H: min(max(saved.H, quickMin), quickMax)}
}
