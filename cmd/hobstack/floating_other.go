//go:build !(darwin && cgo) && !windows

package main

// No floating button outside macOS (cgo build) and Windows: the setting is not shown.
func floatingSupported() bool { return false }

func setFloatingHooks(root, page, quick string, open func(chat bool), openRoute func(route string)) {}

func showFloating(on bool) {}

func floatClosed() bool { return false }

func endFloating() {}
