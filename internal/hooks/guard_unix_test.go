//go:build !windows

package hooks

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

// TestMain lets the test binary act as the guard and as a wrapper (the real binary does it in main).
func TestMain(m *testing.M) {
	if IsGuard() {
		RunGuard()
		os.Exit(0)
	}
	if f := os.Getenv("HOBSTACK_TEST_WRAPPER"); f != "" {
		// a wrapper running a slow Before command; it writes the command's pid to f
		rule := ruleData{Name: "slow", Text: "echo $$ > " + f + "; sleep 30"}
		os.Exit(runLimited(rule, filepath.Dir(f), nil, os.Stdout, os.Stderr, os.Environ(), time.Minute))
	}
	os.Exit(m.Run())
}

// a wrapper killed with SIGKILL (claude's group killed) takes its Before command with it
func TestBeforeCommandDiesWithWrapper(t *testing.T) {
	f := filepath.Join(t.TempDir(), "pid")
	w := exec.Command(os.Args[0], "-test.run=^$")
	w.Env = append(os.Environ(), "HOBSTACK_TEST_WRAPPER="+f)
	if err := w.Start(); err != nil {
		t.Fatal(err)
	}
	var pid int
	deadline := time.Now().Add(5 * time.Second)
	for pid == 0 && time.Now().Before(deadline) {
		b, _ := os.ReadFile(f)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		time.Sleep(20 * time.Millisecond)
	}
	if pid == 0 {
		t.Fatal("the command did not start")
	}
	w.Process.Kill()
	w.Wait()
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if syscall.Kill(pid, 0) == syscall.ESRCH {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	syscall.Kill(-pid, syscall.SIGKILL)
	t.Fatal("the Before command outlived its wrapper")
}
