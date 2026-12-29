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
	s := floatScreen(p, screens)
	return appprefs.Point{
		X: min(max(p.X, s.X), s.X+s.W-floatSize),
		Y: min(max(p.Y, s.Y), s.Y+s.H-floatSize),
	}
}

// floatScreen: the visible frame nearest to the button's middle; screens is not empty.
func floatScreen(p appprefs.Point, screens []rect) rect {
	cx, cy := p.X+floatSize/2, p.Y+floatSize/2
	best, bestDist := screens[0], math.Inf(1)
	for _, s := range screens {
		dx := max(s.X-cx, 0, cx-(s.X+s.W))
		dy := max(s.Y-cy, 0, cy-(s.Y+s.H))
		if d := dx*dx + dy*dy; d < bestDist {
			best, bestDist = s, d
		}
	}
	return best
}

// A throw: the button let go while the hand still moves fast.
const (
	floatRate     = 120.0 // steps a second
	throwSpeed    = 900.0 // points a second; slower is a plain drop
	throwDistance = 40.0  // closer to the edge than this there is nothing to fly
)

// floatThrow: the way of a thrown button, one origin per step: straight where the hand was going, to the edge of its screen, then
// two small bounces off that edge. ms = when it hits it. nil = not a throw. vx, vy: points a second.
func floatThrow(from appprefs.Point, vx, vy float64, screens []rect) (path []appprefs.Point, ms float64) {
	speed := math.Hypot(vx, vy)
	if len(screens) == 0 || speed < throwSpeed {
		return nil, 0
	}
	from = floatClamp(from, screens)
	s := floatScreen(from, screens)
	// how long until each edge, at this speed
	until := func(at, v, lo, hi float64) float64 {
		switch {
		case v > 0:
			return (hi - at) / v
		case v < 0:
			return (lo - at) / v
		}
		return math.Inf(1)
	}
	tx, ty := until(from.X, vx, s.X, s.X+s.W-floatSize), until(from.Y, vy, s.Y, s.Y+s.H-floatSize)
	t := min(tx, ty)
	dx, dy := vx*t, vy*t
	far := math.Hypot(dx, dy)
	if far < throwDistance {
		return nil, 0
	}
	// it leaves at the hand's speed and slows a little on the way
	fly := min(max(1.5*far/speed, 0.18), 0.7)
	nx, ny := 0.0, 0.0 // away from the edge it hits
	if tx <= ty {
		nx = -math.Copysign(1, vx)
	} else {
		ny = -math.Copysign(1, vy)
	}
	hop := min(far*0.12, 34)
	const first, second = 0.26, 0.16
	for i := 1; ; i++ {
		at, k, off := float64(i)/floatRate, 1.0, 0.0
		switch {
		case at < fly:
			u := at / fly
			k = u * (1.5 - 0.5*u)
		case at < fly+first:
			u := (at - fly) / first
			off = hop * 4 * u * (1 - u)
		case at < fly+first+second:
			u := (at - fly - first) / second
			off = hop * 0.3 * 4 * u * (1 - u)
		}
		p := floatClamp(appprefs.Point{X: from.X + dx*k + nx*off, Y: from.Y + dy*k + ny*off}, []rect{s})
		path = append(path, p)
		if at >= fly+first+second {
			return path, fly * 1000
		}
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
