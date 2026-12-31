//go:build !windows

package term

import "syscall"

func alive(pgid int) bool { return syscall.Kill(-pgid, 0) == nil }
