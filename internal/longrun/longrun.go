// Package longrun runs a long command that outlives HobStack: a small process of ours (`hobstack cmd-run <dir>`) starts
// it, holds a lock on a file while it runs and writes how it ended. Whoever waits for the end waits for that lock: the
// system wakes it, nothing is checked from time to time, and it works the same after HobStack was closed and opened again.
package longrun

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"hobstack/internal/hooks"
)

// Command is what the wrapper runs.
type Command struct {
	Command string   `json:"command"`
	Workdir string   `json:"workdir"`
	Env     []string `json:"-"` // of the process, never written down
}

// Result is how a command ended. Interrupted: nobody wrote it (the computer was restarted, the wrapper was killed).
type Result struct {
	Exit        int       `json:"exit"`
	EndedAt     time.Time `json:"endedAt"`
	Error       string    `json:"error,omitempty"` // it could not start
	Interrupted bool      `json:"-"`
}

const (
	commandFile = "command.json"
	resultFile  = "result.json"
	lockName    = "lock"
	pidFile     = "pid"
	LogFile     = "output.log" // stdout and stderr together
)

// startWait: how long the wrapper may take to say that it runs.
const startWait = 15 * time.Second

// Start runs c with its files in dir (created). exe = the HobStack binary. It returns once the command runs.
func Start(exe, dir string, c Command) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, commandFile), raw, 0o600); err != nil {
		return err
	}
	// the lock's file is there before anyone can wait on it
	if err := os.WriteFile(filepath.Join(dir, lockName), nil, 0o600); err != nil {
		return err
	}
	cmd := exec.Command(exe, "cmd-run", dir)
	cmd.Env = c.Env
	cmd.Dir = dir
	detach(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	said := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(out).ReadString('\n')
		said <- strings.TrimSpace(line)
		cmd.Wait() // collects the wrapper when it ends while HobStack still runs
	}()
	select {
	case line := <-said:
		if line != "ready" {
			return errors.New("the command could not start: " + orText(line, "its process ended at once"))
		}
		return nil
	case <-time.After(startWait):
		cmd.Process.Kill()
		return errors.New("the command could not start in time")
	}
}

func orText(s, other string) string {
	if s == "" {
		return other
	}
	return s
}

// Run is the wrapper (`hobstack cmd-run <dir>`); it returns the process's exit code.
func Run(dir string, stdout io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintln(stdout, err)
		return 1
	}
	raw, err := os.ReadFile(filepath.Join(dir, commandFile))
	if err != nil {
		return fail(err)
	}
	var c Command
	if err := json.Unmarshal(raw, &c); err != nil {
		return fail(err)
	}
	lock, err := lockFile(filepath.Join(dir, lockName), true)
	if err != nil {
		return fail(err)
	}
	defer lock.Close()
	log, err := os.OpenFile(filepath.Join(dir, LogFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fail(err)
	}
	defer log.Close()
	if err := os.WriteFile(filepath.Join(dir, pidFile), []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		return fail(err)
	}
	ignoreStop() // Stop reaches the whole group: the command ends, and this process writes how
	cmd := hooks.Shell(c.Command)
	cmd.Dir = c.Workdir
	cmd.Stdout, cmd.Stderr = log, log // the file itself, so the command does not depend on this process
	if err := cmd.Start(); err != nil {
		return fail(err)
	}
	fmt.Fprintln(stdout, "ready")
	err = cmd.Wait()
	r := Result{EndedAt: time.Now().UTC()}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		r.Exit = exit.ExitCode()
	case err != nil:
		r.Exit, r.Error = -1, err.Error()
	}
	if err := writeResult(dir, r); err != nil {
		return 1
	}
	return 0
}

// writeResult goes through a rename: a reader sees the whole file or none.
func writeResult(dir string, r Result) error {
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, resultFile+".new")
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, resultFile))
}

// Wait blocks until the command in dir is over (at once when it already is) and says how it ended.
func Wait(dir string) (Result, error) {
	lock, err := lockFile(filepath.Join(dir, lockName), true)
	if errors.Is(err, os.ErrNotExist) {
		return Result{Interrupted: true, Exit: -1}, nil // its files are gone
	}
	if err != nil {
		return Result{}, err
	}
	defer lock.Close()
	raw, err := os.ReadFile(filepath.Join(dir, resultFile))
	if errors.Is(err, os.ErrNotExist) {
		return Result{Interrupted: true, Exit: -1}, nil
	}
	if err != nil {
		return Result{}, err
	}
	var r Result
	return r, json.Unmarshal(raw, &r)
}

// Running: the command's process still holds its lock.
func Running(dir string) bool {
	lock, err := lockFile(filepath.Join(dir, lockName), false)
	if err != nil {
		return errors.Is(err, errLocked)
	}
	lock.Close()
	return false
}

// stopWait: how long a command may take to end by itself after Stop.
const stopWait = 5 * time.Second

// Stop ends the command with everything it started: asked first, then forced. The process id is used only while the lock
// is held, so another program that got the same number is never touched.
func Stop(dir string) error {
	raw, err := os.ReadFile(filepath.Join(dir, pidFile))
	if err != nil || !Running(dir) {
		return nil // already over
	}
	pid, err := strconv.Atoi(string(raw))
	if err != nil || pid <= 1 {
		return fmt.Errorf("the command's process is unknown (%q)", raw)
	}
	askStop(pid)
	ended := make(chan struct{})
	go func() { Wait(dir); close(ended) }()
	select {
	case <-ended:
		return nil
	case <-time.After(stopWait):
	}
	return killAll(pid)
}

// Tail: the end of the output, at most max bytes, cut at a line.
func Tail(dir string, max int64) string {
	f, err := os.Open(filepath.Join(dir, LogFile))
	if err != nil {
		return ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return ""
	}
	from := st.Size() - max
	if from > 0 {
		f.Seek(from, io.SeekStart)
	}
	raw, _ := io.ReadAll(io.LimitReader(f, max))
	s := strings.ToValidUTF8(string(raw), "")
	if i := strings.IndexByte(s, '\n'); from > 0 && i >= 0 {
		s = s[i+1:]
	}
	return s
}
