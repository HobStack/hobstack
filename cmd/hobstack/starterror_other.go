//go:build !darwin

package main

// tellStartError: Windows has its message box (main); on Linux the error is on stderr.
func tellStartError(error) {}
