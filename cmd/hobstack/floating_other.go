//go:build !(darwin && cgo)

package main

// No floating button outside macOS (cgo build): the setting is not shown.
func floatingSupported() bool { return false }

func setFloatingHooks(root, page string, open func(chat bool)) {}

func showFloating(on bool) {}
