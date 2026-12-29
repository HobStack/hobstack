//go:build darwin && cgo

package main

import "C"

import (
	"log"
	"unsafe"

	"hobstack/internal/appprefs"
)

// Called from the floating button (Objective-C, on the main thread); the work goes in a goroutine.

//export goFloatClick
func goFloatClick(chat C.int) {
	floatHooks.Lock()
	open := floatHooks.open
	floatHooks.Unlock()
	if open != nil {
		go open(chat != 0)
	}
}

//export goFloatOpen
func goFloatOpen(route *C.char) {
	floatHooks.Lock()
	open := floatHooks.openRoute
	floatHooks.Unlock()
	if open != nil {
		go open(windowHash(C.GoString(route))) // only a page of the app, checked
	}
}

//export goFloatClose
func goFloatClose() { go closeFloating() }

// a menu slow to open leaves a line in the log
//
//export goFloatMenuOpened
func goFloatMenuOpened(ms C.double) {
	if ms > 100 {
		go log.Printf("floating button: the menu took %.0f ms to open", float64(ms))
	}
}

//export goFloatShowAgain
func goFloatShowAgain() { go showFloating(true) }

//export goFloatMoved
func goFloatMoved(x, y C.double) {
	go floatMoved(float64(x), float64(y))
}

// goFloatThrow: the way of a button let go at (x, y) with this speed, as x, y pairs in out (max pairs); how many, 0 = not thrown.
// It answers at once, on the main thread.
//
//export goFloatThrow
func goFloatThrow(x, y, vx, vy C.double, out *C.double, max C.int, ms *C.double) C.int {
	path, hit := floatThrow(appprefs.Point{X: float64(x), Y: float64(y)}, float64(vx), float64(vy), floatScreens())
	if len(path) == 0 || len(path) > int(max) {
		return 0
	}
	to := unsafe.Slice(out, 2*len(path))
	for i, p := range path {
		to[2*i], to[2*i+1] = C.double(p.X), C.double(p.Y)
	}
	*ms = C.double(hit)
	return C.int(len(path))
}

//export goFloatSized
func goFloatSized(w, h C.double) {
	go floatSized(float64(w), float64(h))
}
