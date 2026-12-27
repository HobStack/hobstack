//go:build !windows

package hooks

import (
	"io"
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

// The guard keeps a git Before command from outliving its wrapper. The command runs in its own process
// group (so a timeout kills all of it), which also means it would survive when claude's group is killed
// (Stop, the end of the run): the wrapper dies, the command is reparented and runs on. So next to the command
// the wrapper starts this binary again as a guard, inside the command's group, holding the read end of a pipe
// whose write end only the wrapper has. When the wrapper exits for any reason (SIGKILL included) the pipe
// closes and the guard kills the group.

const guardEnv = "HOBSTACK_HOOK_GUARD" // the process group the guard watches over; the pipe is fd 3

// IsGuard: this process was started as a hook guard (checked first in main, like hook-run).
func IsGuard() bool { return os.Getenv(guardEnv) != "" }

// RunGuard waits until the wrapper's pipe closes, then kills the command's process group.
func RunGuard() {
	pgid, err := strconv.Atoi(os.Getenv(guardEnv))
	if err != nil || pgid <= 1 {
		return
	}
	io.Copy(io.Discard, os.NewFile(3, "guard"))
	syscall.Kill(-pgid, syscall.SIGKILL) // the guard is in the group too: it ends here
}

// startGuard starts the guard for cmd (already started, its own group) and returns the pipe's write end:
// close it when the command is done. nil when the guard could not start (the command then just runs).
func startGuard(cmd *exec.Cmd) io.Closer {
	exe, err := os.Executable()
	if err != nil || cmd.Process == nil {
		return nil
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil
	}
	g := exec.Command(exe)
	g.Env = append(os.Environ(), guardEnv+"="+strconv.Itoa(cmd.Process.Pid))
	g.ExtraFiles = []*os.File{r}
	g.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: cmd.Process.Pid}
	if err := g.Start(); err != nil {
		r.Close()
		w.Close()
		return nil
	}
	r.Close()
	go g.Wait() // reaped when it ends
	return w
}
