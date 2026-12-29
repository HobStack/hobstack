package main

import (
	"testing"

	"hobstack/internal/appprefs"
)

func TestFloatOrigin(t *testing.T) {
	primary := rect{0, 0, 1440, 875}
	second := rect{1440, 0, 1920, 1050}
	pt := func(x, y float64) *appprefs.Point { return &appprefs.Point{X: x, Y: y} }
	cases := []struct {
		name    string
		saved   *appprefs.Point
		screens []rect
		want    appprefs.Point
	}{
		{"default corner", nil, []rect{primary}, appprefs.Point{X: 1326, Y: 24}},
		{"saved kept", pt(100, 200), []rect{primary}, appprefs.Point{X: 100, Y: 200}},
		{"saved on second screen", pt(2000, 200), []rect{primary, second}, appprefs.Point{X: 2000, Y: 200}},
		{"saved off every screen", pt(4000, 200), []rect{primary, second}, appprefs.Point{X: 1326, Y: 24}},
		{"square crosses the edge", pt(1420, 200), []rect{primary}, appprefs.Point{X: 1326, Y: 24}},
		{"a bit over the edge (saved when it was smaller)", pt(1380, 200), []rect{primary}, appprefs.Point{X: 1350, Y: 200}},
		{"no screens", nil, nil, appprefs.Point{}},
	}
	for _, c := range cases {
		if got := floatOrigin(c.saved, c.screens); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestFloatClamp(t *testing.T) {
	primary := rect{0, 0, 1440, 875} // visible frame: below the menu bar, above the Dock
	second := rect{1440, 0, 1920, 1050}
	cases := []struct {
		name string
		in   appprefs.Point
		want appprefs.Point
	}{
		{"inside stays", appprefs.Point{X: 100, Y: 200}, appprefs.Point{X: 100, Y: 200}},
		{"over the Dock", appprefs.Point{X: 600, Y: -30}, appprefs.Point{X: 600, Y: 0}},
		{"over the menu bar", appprefs.Point{X: 600, Y: 860}, appprefs.Point{X: 600, Y: 785}},
		{"straddles the monitors, center on the second", appprefs.Point{X: 1420, Y: 300}, appprefs.Point{X: 1440, Y: 300}},
		{"far off: nearest screen", appprefs.Point{X: 9000, Y: 9000}, appprefs.Point{X: 3270, Y: 960}},
	}
	for _, c := range cases {
		got := floatClamp(c.in, []rect{primary, second})
		if got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
		if p := got; floatOrigin(&p, []rect{primary, second}) != got {
			t.Errorf("%s: clamped %v is not restorable", c.name, got)
		}
	}
	if got := floatClamp(appprefs.Point{X: 5, Y: 5}, nil); got != (appprefs.Point{X: 5, Y: 5}) {
		t.Errorf("no screens: got %v", got)
	}
}

func TestQuickSize(t *testing.T) {
	for _, c := range []struct {
		in   *appprefs.Size
		want appprefs.Size
	}{
		{nil, appprefs.Size{W: 400, H: 560}},
		{&appprefs.Size{}, appprefs.Size{W: 400, H: 560}},
		{&appprefs.Size{W: 700, H: 900}, appprefs.Size{W: 700, H: 900}},
		{&appprefs.Size{W: 10, H: 99999}, appprefs.Size{W: 320, H: 4000}},
	} {
		if got := quickSize(c.in); got != c.want {
			t.Errorf("%+v = %+v, want %+v", c.in, got, c.want)
		}
	}
}
