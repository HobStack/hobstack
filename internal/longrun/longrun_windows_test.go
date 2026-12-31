package longrun

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// The same as longrun_test.go, with what Windows has: cmd, ping as sleep, taskkill.
func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == "cmd-run" {
		os.Exit(Run(os.Args[2], os.Stdout))
	}
	if len(os.Args) > 3 && os.Args[1] == "start-and-quit" {
		if err := Start(os.Args[0], os.Args[2], Command{Command: os.Args[3], Workdir: os.TempDir(), Env: os.Environ()}); err != nil {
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
	if err := Start(os.Args[0], dir, Command{Command: command, Workdir: os.TempDir(), Env: os.Environ()}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { Stop(dir); Wait(dir) })
	return dir
}

func alive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	ev, _ := windows.WaitForSingleObject(h, 0)
	return ev == uint32(windows.WAIT_TIMEOUT)
}

func TestTheEndIsHeard(t *testing.T) {
	dir := start(t, "echo one& ping -n 3 127.0.0.1 >nul& echo two 1>&2& exit /b 3")
	if !Running(dir) {
		t.Fatal("not running")
	}
	r, err := Wait(dir)
	if err != nil || r.Exit != 3 || r.Interrupted || r.EndedAt.IsZero() {
		t.Fatalf("%v %+v", err, r)
	}
	if out := strings.Fields(Tail(dir, 1000)); strings.Join(out, " ") != "one two" {
		t.Fatalf("%q", out)
	}
	if Running(dir) {
		t.Fatal("a second look says something else")
	}
}

func TestItOutlivesHobStack(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "run")
	if out, err := exec.Command(os.Args[0], "start-and-quit", dir, "ping -n 4 127.0.0.1 >nul& echo done").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if !Running(dir) {
		t.Fatal("it died with the process that started it")
	}
	if r, err := Wait(dir); err != nil || r.Interrupted || r.Exit != 0 || strings.TrimSpace(Tail(dir, 100)) != "done" {
		t.Fatalf("%v %+v %q", err, r, Tail(dir, 100))
	}
}

func TestStopEndsWhatTheCommandStarted(t *testing.T) {
	dir := start(t, `powershell -NoProfile -Command "$PID; Start-Sleep 60"`)
	child := 0
	for i := 0; i < 200 && child == 0; i++ {
		child, _ = strconv.Atoi(strings.TrimSpace(Tail(dir, 100)))
		time.Sleep(50 * time.Millisecond)
	}
	if child == 0 || !alive(child) {
		t.Fatalf("child %d is not running", child)
	}
	if err := Stop(dir); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100 && (alive(child) || Running(dir)); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if alive(child) || Running(dir) {
		t.Fatalf("child alive %v, running %v", alive(child), Running(dir))
	}
	if r, err := Wait(dir); err != nil || !r.Interrupted {
		t.Fatalf("%v %+v", err, r)
	}
	if err := Stop(dir); err != nil {
		t.Fatal(err)
	}
}

func TestACommandThatCannotStart(t *testing.T) {
	err := Start(os.Args[0], filepath.Join(t.TempDir(), "run"), Command{Command: "ver", Workdir: `C:\no\such\folder`, Env: os.Environ()})
	if err == nil || !strings.Contains(err.Error(), "could not start") {
		t.Fatal(err)
	}
}
