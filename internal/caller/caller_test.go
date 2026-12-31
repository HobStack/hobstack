package caller

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"testing"
)

// TestMain: with CALLER_TEST_URL the test binary is the client, so the request comes from a process of its own.
func TestMain(m *testing.M) {
	if url := os.Getenv("CALLER_TEST_URL"); url != "" {
		if _, err := http.Get(url); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestFamily(t *testing.T) {
	all := []proc{{1, 0, 1, 0}, {10, 1, 10, 0}, {11, 10, 10, 0}, {12, 11, 12, 0}, {13, 12, 12, 0}, {14, 1, 12, 0}, {20, 1, 20, 0}, {21, 20, 20, 0}}
	got := family([]int{10}, all)
	for pid, want := range map[int]bool{1: false, 10: true, 11: true, 12: true, 13: true, // 12: a command in a group of its own
		14: true, // its parent is gone, its group's leader is not
		20: false, 21: false} {
		if got[pid] != want {
			t.Errorf("%d: %v, want %v", pid, got[pid], want)
		}
	}
	// Windows: 31 is older than 30, which only got the number of its parent
	if got := family([]int{30}, []proc{{30, 1, 0, 500}, {31, 30, 0, 400}, {32, 30, 0, 600}}); got[31] || !got[32] {
		t.Errorf("a reused number: %v", got)
	}
	if len(family([]int{99}, all)) != 0 {
		t.Error("a run that ended has no family")
	}
}

// A request from a process started (two levels down) by the given one is found, any other is not.
func TestIsFrom(t *testing.T) {
	root := make(chan int, 1)
	type answer struct {
		from bool
		err  error
	}
	answers := make(chan answer, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		from, err := IsFrom(r.RemoteAddr, []int{<-root})
		answers <- answer{from, err}
	}))
	defer srv.Close()
	run := func() *exec.Cmd {
		cmd := exec.Command("sh", "-c", `"$0"; true`, os.Args[0])
		if runtime.GOOS == "windows" {
			cmd = exec.Command(os.Args[0])
		}
		cmd.Env = append(os.Environ(), "CALLER_TEST_URL="+srv.URL)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		return cmd
	}
	cmd := run()
	root <- cmd.Process.Pid
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if a := <-answers; a.err != nil || !a.from {
		t.Errorf("from the run: %+v", a)
	}

	other := exec.Command("sleep", "30")
	if runtime.GOOS == "windows" {
		other = exec.Command("ping", "-n", "30", "127.0.0.1")
	}
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { other.Process.Kill(); other.Wait() }()
	cmd = run()
	root <- other.Process.Pid
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if a := <-answers; a.err != nil || a.from {
		t.Errorf("from somewhere else: %+v", a)
	}
}

func TestIsFromNoRuns(t *testing.T) {
	if got, err := IsFrom("127.0.0.1:1", nil); got || err != nil {
		t.Errorf("%v %v", got, err)
	}
	if got, err := IsFrom("", []int{os.Getpid()}); got || err != nil {
		t.Errorf("a request without the network: %v %v", got, err)
	}
}
