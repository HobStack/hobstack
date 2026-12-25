//go:build windows

package remote

import (
	"os/exec"
	"syscall"
	"time"
)

// createNoWindow: the GUI build of HobStack must not open a console window for ssh.
const createNoWindow = 0x08000000

func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	cmd.WaitDelay = time.Second
}

func killTree(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}

func detachTerminal(cmd *exec.Cmd) { setProcessGroup(cmd) }
