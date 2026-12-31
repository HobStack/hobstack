//go:build !windows

package longrun

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The test binary is the wrapper (cmd-run) and a HobStack that starts a command and quits (start-and-quit).
func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == "cmd-run" {
		os.Exit(Run(os.Args[2], os.Stdout))
	}
	if len(os.Args) > 3 && os.Args[1] == "start-and-quit" {
		if err := Start(os.Args[0], os.Args[2], Command{Command: os.Args[3], Workdir: os.Args[2], Env: os.Environ()}); err != nil {
			os.Stderr.WriteString(err.Error())
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func start(t *testing.T, command string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "run")
	if err := Start(os.Args[0], dir, Command{Command: command, Workdir: t.TempDir(), Env: os.Environ()}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { Stop(dir) })
	return dir
}

func TestTheEndIsHeard(t *testing.T) {
	dir := start(t, "echo one; sleep 0.4; echo two >&2; exit 3")
	if !Running(dir) {
		t.Fatal("not running")
	}
	r, err := Wait(dir)
	if err != nil || r.Exit != 3 || r.Interrupted || r.EndedAt.IsZero() {
		t.Fatalf("%v %+v", err, r)
	}
	if out := Tail(dir, 1000); out != "one\ntwo\n" {
		t.Fatalf("%q", out)
	}
	if r, _ := Wait(dir); r.Exit != 3 || Running(dir) {
		t.Fatal("a second look says something else")
	}
}

// HobStack quits while the command runs: another process finds it and hears its end.
func TestItOutlivesHobStack(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "run")
	os.MkdirAll(dir, 0o700)
	if out, err := exec.Command(os.Args[0], "start-and-quit", dir, "sleep 2; echo done").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if !Running(dir) {
		t.Fatal("it died with the process that started it")
	}
	if r, err := Wait(dir); err != nil || r.Interrupted || r.Exit != 0 || Tail(dir, 100) != "done\n" {
		t.Fatalf("%v %+v %q", err, r, Tail(dir, 100))
	}
}

func TestStopEndsWhatTheCommandStarted(t *testing.T) {
	dir := start(t, "sleep 60 & echo $!; wait")
	var child int
	for i := 0; i < 50 && child == 0; i++ {
		child, _ = strconv.Atoi(strings.TrimSpace(Tail(dir, 100)))
		time.Sleep(20 * time.Millisecond)
	}
	if err := Stop(dir); err != nil || Running(dir) {
		t.Fatalf("%v, running %v", err, Running(dir))
	}
	gone := false
	for i := 0; i < 50 && !gone; i++ {
		gone = syscall.Kill(child, 0) != nil
		time.Sleep(20 * time.Millisecond)
	}
	if child == 0 || !gone {
		t.Fatalf("child %d still there", child)
	}
	if err := Stop(dir); err != nil {
		t.Fatal(err)
	}
}

// The wrapper disappears without a word, as after a restart of the computer.
func TestInterrupted(t *testing.T) {
	dir := start(t, "sleep 60")
	raw, _ := os.ReadFile(filepath.Join(dir, pidFile))
	pid, _ := strconv.Atoi(string(raw))
	syscall.Kill(-pid, syscall.SIGKILL)
	if r, err := Wait(dir); err != nil || !r.Interrupted {
		t.Fatalf("%v %+v", err, r)
	}
	if r, err := Wait(filepath.Join(t.TempDir(), "gone")); err != nil || !r.Interrupted {
		t.Fatalf("%v %+v", err, r)
	}
}

func TestACommandThatCannotStart(t *testing.T) {
	err := Start(os.Args[0], filepath.Join(t.TempDir(), "run"), Command{Command: "true", Workdir: "/no/such/folder", Env: os.Environ()})
	if err == nil || !strings.Contains(err.Error(), "could not start") {
		t.Fatal(err)
	}
}
