//go:build darwin && cgo

package main

import "C"

import "log"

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

//export goFloatSized
func goFloatSized(w, h C.double) {
	go floatSized(float64(w), float64(h))
}
