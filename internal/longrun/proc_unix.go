//go:build !windows

package longrun

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

var errLocked = errors.New("locked")

// detach: a session of its own, so it outlives HobStack and its whole group can be stopped.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

// lockFile locks the file until it is closed or this process ends (flock); wait = until whoever has it lets go.
func lockFile(path string, wait bool) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	how := syscall.LOCK_EX
	if !wait {
		how |= syscall.LOCK_NB
	}
	for {
		err = syscall.Flock(int(f.Fd()), how)
		if err != syscall.EINTR {
			break
		}
	}
	if err == nil {
		return f, nil
	}
	f.Close()
	if err == syscall.EWOULDBLOCK {
		return nil, errLocked
	}
	return nil, err
}

// ignoreStop: a channel nobody reads; unlike an ignored signal, the command started afterwards gets it as usual.
func ignoreStop() {
	signal.Notify(make(chan os.Signal, 1), syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
}

func askStop(pid int) { syscall.Kill(-pid, syscall.SIGTERM) }

func killAll(pid int) error {
	if err := syscall.Kill(-pid, syscall.SIGKILL); err != nil && err != syscall.ESRCH {
		return err
	}
	return nil
}
