//go:build !(darwin && cgo)

package main

// No floating button outside macOS (cgo build): the setting is not shown.
func floatingSupported() bool { return false }

func setFloatingHooks(root, page, quick string, open func(chat bool), openRoute func(route string)) {}

func showFloating(on bool) {}

func floatClosed() bool { return false }
