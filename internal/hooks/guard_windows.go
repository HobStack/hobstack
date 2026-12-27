package hooks

import (
	"io"
	"os/exec"
)

// Windows has no process groups to escape: the guard (guard_unix.go) is not needed there.
func IsGuard() bool                  { return false }
func RunGuard()                      {}
func startGuard(*exec.Cmd) io.Closer { return nil }
