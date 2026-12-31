//go:build !windows

package term

import (
	"os"
	"os/exec"
	"runtime"
	"syscall"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

func Supported() bool { return true }

// Build: the Windows build number; 0 here.
func Build() int { return 0 }

type unixPTY struct {
	*os.File // the terminal's own side: read = output, write = keys
	cmd      *exec.Cmd
}

// startShell runs the user's shell as a login shell, like Terminal does: their PATH, aliases and prompt.
func startShell(dir string, cols, rows uint16) (ptyProc, error) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
		if runtime.GOOS == "darwin" {
			shell = "/bin/zsh"
		}
	}
	cmd := exec.Command(shell, "-l")
	cmd.Dir = dir
	cmd.Env = append(shellEnv(), "PWD="+dir)
	// its own session (setsid), so the shell's pid is also its process group
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: cols, Rows: rows})
	if err != nil {
		return nil, err
	}
	return &unixPTY{File: f, cmd: cmd}, nil
}

func (p *unixPTY) Resize(cols, rows uint16) error {
	return pty.Setsize(p.File, &pty.Winsize{Cols: cols, Rows: rows})
}

// foreground is the process group that has the terminal now (0 = unknown).
func (p *unixPTY) foreground() int {
	pgid := 0
	conn, err := p.File.SyscallConn()
	if err != nil {
		return 0
	}
	conn.Control(func(fd uintptr) { pgid, _ = unix.IoctlGetInt(int(fd), unix.TIOCGPGRP) })
	return pgid
}

func (p *unixPTY) Busy() bool {
	fg := p.foreground()
	return fg > 0 && fg != p.cmd.Process.Pid
}

func (p *unixPTY) Wait() { p.cmd.Wait() }

func (p *unixPTY) Hangup() { p.signal(syscall.SIGHUP) }
func (p *unixPTY) Kill()   { p.signal(syscall.SIGKILL) }

// signal reaches the running command's group and the shell's.
func (p *unixPTY) signal(sig syscall.Signal) {
	if fg := p.foreground(); fg > 1 && fg != p.cmd.Process.Pid {
		syscall.Kill(-fg, sig)
	}
	syscall.Kill(-p.cmd.Process.Pid, sig)
}
