//go:build !windows

package remote

import (
	"os/exec"
	"syscall"
	"time"
)

// ssh runs in its own process group, so Disconnect kills it with whatever it started (a ProxyCommand).
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return killTree(cmd) }
	cmd.WaitDelay = time.Second
}

func killTree(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

// detachTerminal: a new session without a controlling terminal, so an older ssh asks SSH_ASKPASS for the password
// instead of the terminal HobStack was started from.
func detachTerminal(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return killTree(cmd) }
	cmd.WaitDelay = time.Second
}
