//go:build !(darwin && cgo) && !windows

package main

// setMenuState: only the macOS menu bar and the desktop icon on Windows show the running agents and what waits on you.
func setMenuState(menuState, func(url string)) {}
