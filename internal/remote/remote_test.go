package remote

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"hobstack/internal/appprefs"
)

// TestMain lets the test binary act as a fake ssh: with REMOTE_FAKE_SSH set it forwards the -L port
// locally (what a real tunnel does, minus the network), or fails like ssh when asked to.
func TestMain(m *testing.M) {
	if IsAskPass() && os.Getenv("REMOTE_FAKE_SSH") == "" { // ssh's SSH_ASKPASS, while a test pairs (fakePair)
		AskPass()
		return
	}
	switch os.Getenv("REMOTE_FAKE_SSH") {
	case "":
		os.Exit(m.Run())
	case "pair":
		fakePair(os.Args[1:])
	case "start":
		fakeStart(os.Args[1:])
	case "fail":
		fmt.Fprintln(os.Stderr, "user@box: Permission denied (publickey).")
		os.Exit(255)
	default:
		fakeForward(os.Args[1:])
	}
}

func fakeForward(args []string) {
	var spec string
	for i, a := range args {
		if a == "-L" && i+1 < len(args) {
			spec = args[i+1]
		}
	}
	p := strings.Split(spec, ":") // 127.0.0.1:L:127.0.0.1:R
	l, err := net.Listen("tcp", p[0]+":"+p[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "bind: Address already in use")
		os.Exit(255)
	}
	for {
		c, err := l.Accept()
		if err != nil {
			os.Exit(1)
		}
		go func() {
			defer c.Close()
			r, err := net.Dial("tcp", p[2]+":"+p[3])
			if err != nil {
				return // like ssh: the channel opens and closes at once
			}
			defer r.Close()
			go io.Copy(r, c)
			io.Copy(c, r)
		}()
	}
}

func fakeManager(t *testing.T, mode string) *Manager {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REMOTE_FAKE_SSH", mode)
	m := New(t.TempDir())
	m.ssh = exe
	m.probeEvery = 50 * time.Millisecond
	m.patience = 600 * time.Millisecond
	t.Cleanup(m.Close)
	return m
}

func port(t *testing.T, url string) int {
	_, p, _ := net.SplitHostPort(strings.TrimPrefix(url, "http://"))
	var n int
	fmt.Sscan(p, &n)
	return n
}

func waitState(t *testing.T, m *Manager, id, want string) Status {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := m.Get(id)
		if s.State == want {
			return s
		}
		time.Sleep(20 * time.Millisecond)
	}
	s, _ := m.Get(id)
	t.Fatalf("state %q (%s), want %q", s.State, s.Error, want)
	return s
}

func off() *bool { b := false; return &b }

func TestConnectsToRemoteHobStack(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"name":"HobStack","version":"v9.9.9","host":"box"}`)
	}))
	defer srv.Close()
	m := fakeManager(t, "forward")
	st, err := m.Add(Input{Name: "Box", Target: "user@box", RemotePort: port(t, srv.URL)})
	if err != nil {
		t.Fatal(err)
	}
	if st.LocalPort < FirstLocalPort {
		t.Fatalf("local port %d", st.LocalPort)
	}
	s := waitState(t, m, st.ID, StateConnected)
	if s.Version != "v9.9.9" || s.Host != "box" || s.URL != fmt.Sprintf("http://127.0.0.1:%d/", st.LocalPort) {
		t.Fatalf("%+v", s)
	}
	m.Disconnect(st.ID)
	if s, _ := m.Get(st.ID); s.State != StateOff {
		t.Fatalf("after disconnect: %s", s.State)
	}
	if portFree(st.LocalPort) == false {
		t.Fatal("the tunnel's port is still taken after Disconnect")
	}
}

func TestNotHobStackStops(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<html>nginx</html>")
	}))
	defer srv.Close()
	m := fakeManager(t, "forward")
	st, _ := m.Add(Input{Name: "Web", Target: "web", RemotePort: port(t, srv.URL)})
	s := waitState(t, m, st.ID, StateFailed)
	if !strings.Contains(s.Error, "not HobStack") {
		t.Fatal(s.Error)
	}
}

func TestNothingListeningIsNoApp(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	dead := l.Addr().(*net.TCPAddr).Port
	l.Close()
	m := fakeManager(t, "forward")
	st, _ := m.Add(Input{Name: "Idle", Target: "idle", RemotePort: dead})
	s := waitState(t, m, st.ID, StateNoApp)
	if !strings.Contains(s.Error, "not running") {
		t.Fatal(s.Error)
	}
}

func TestSSHFailureHasHint(t *testing.T) {
	m := fakeManager(t, "fail")
	st, _ := m.Add(Input{Name: "Locked", Target: "user@box"})
	s := waitState(t, m, st.ID, StateFailed)
	if !strings.Contains(s.Error, "Permission denied") || !strings.Contains(s.Error, "Set up access") {
		t.Fatal(s.Error)
	}
}

func TestAddValidatesAndKeepsOff(t *testing.T) {
	m := fakeManager(t, "forward")
	if _, err := m.Add(Input{Name: "", Target: "-oProxyCommand=x"}); err == nil ||
		!strings.Contains(err.Error(), "Name") || !strings.Contains(err.Error(), `"-"`) {
		t.Fatalf("%v", err)
	}
	a, err := m.Add(Input{Name: "A", Target: "a", Auto: off()})
	if err != nil {
		t.Fatal(err)
	}
	if a.State != StateOff || a.Auto {
		t.Fatalf("%+v", a)
	}
	if _, err := m.Add(Input{Name: "a", Target: "b"}); err == nil {
		t.Fatal("duplicate name accepted")
	}
	b, _ := m.Add(Input{Name: "B", Target: "b", Auto: off()})
	if b.LocalPort == a.LocalPort {
		t.Fatal("two machines on one local port")
	}
	if _, err := m.Update(a.ID, Input{Name: "A2", Target: "a2", RemotePort: 9000}); err != nil {
		t.Fatal(err)
	}
	got, _ := m.Get(a.ID)
	if got.Name != "A2" || got.RemotePort != 9000 || got.LocalPort != a.LocalPort || got.Auto {
		t.Fatalf("%+v", got)
	}
	if err := m.Remove(a.ID); err != nil {
		t.Fatal(err)
	}
	if len(appprefs.Load(m.root).Machines) != 1 {
		t.Fatal("not removed")
	}
}

func TestHelpers(t *testing.T) {
	if backoff(1) != 2*time.Second || backoff(3) != 8*time.Second || backoff(20) != time.Minute {
		t.Fatal("backoff")
	}
	p, _ := pickPort(map[int]bool{FirstLocalPort: true}, func(p int) bool { return p != FirstLocalPort+1 })
	if p != FirstLocalPort+2 {
		t.Fatal(p)
	}
	a := strings.Join(sshArgs("me@h", 7801, 7777), " ")
	if !strings.Contains(a, "-L 127.0.0.1:7801:127.0.0.1:7777 -- me@h") || !strings.Contains(a, "BatchMode=yes") {
		t.Fatal(a)
	}
	if lastLine("a\nb\n\n") != "b" {
		t.Fatal("lastLine")
	}
	if !strings.Contains(sshHint("Host key verification failed.", "h"), "ssh-keygen -R") {
		t.Fatal("hint")
	}
}

func TestFetchAllThroughTunnel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/projects" {
			fmt.Fprint(w, `[{"id":3,"name":"Shop"}]`)
			return
		}
		fmt.Fprint(w, `{"name":"HobStack","version":"v1"}`)
	}))
	defer srv.Close()
	m := fakeManager(t, "forward")
	up, _ := m.Add(Input{Name: "Up", Target: "up", RemotePort: port(t, srv.URL)})
	m.Add(Input{Name: "Down", Target: "down", Auto: off()})
	waitState(t, m, up.ID, StateConnected)
	got := m.FetchAll(t.Context(), "/api/projects")
	if len(got) != 2 || string(got[0].Data) != `[{"id":3,"name":"Shop"}]` || got[1].Data != nil || got[1].Machine.State != StateOff {
		t.Fatalf("%+v", got)
	}
	if _, err := m.Fetch(t.Context(), up.ID, "/etc/passwd"); err == nil {
		t.Fatal("a path outside /api/ was fetched")
	}
}

func TestProxyForwardsOnlyAPI(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/info" {
			fmt.Fprint(w, `{"name":"HobStack"}`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.URL.RequestURI() + " " + r.Header.Get("Content-Type") + " " + string(b)
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer srv.Close()
	m := fakeManager(t, "forward")
	st, _ := m.Add(Input{Name: "P", Target: "p", RemotePort: port(t, srv.URL)})
	waitState(t, m, st.ID, StateConnected)
	code, out, err := m.Proxy(t.Context(), st.ID, "POST", "/api/tasks/4/nudge?x=1", []byte(`{}`))
	if err != nil || code != 202 || string(out) != `{"ok":true}` || got != "POST /api/tasks/4/nudge?x=1 application/json {}" {
		t.Fatalf("%v %d %s %q", err, code, out, got)
	}
	for _, p := range []string{"/api/machines", "/api/machines/x/connect", "/api/events", "/api/projects/1/events", "/mcp/abc", "/api/../x"} {
		if _, _, err := m.Proxy(t.Context(), st.ID, "GET", p, nil); err != ErrPath {
			t.Fatalf("%s: %v", p, err)
		}
	}
}

// Another program on the machine's local port (a second HobStack, say) is never taken for the machine: the tunnel
// moves to a free port before ssh starts.
func TestBusyLocalPortMovesTheTunnel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"name":"HobStack","version":"v9.9.9","host":"box"}`)
	}))
	defer srv.Close()
	m := fakeManager(t, "forward")
	st, err := m.Add(Input{Name: "Box", Target: "user@box", RemotePort: port(t, srv.URL), Auto: off()})
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", st.LocalPort))
	if err != nil {
		t.Fatal(err)
	}
	impostor := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"name":"HobStack","version":"v0.0.1","host":"impostor"}`)
	})}
	go impostor.Serve(l)
	defer impostor.Close()

	m.Connect(st.ID)
	s := waitState(t, m, st.ID, StateConnected)
	if s.Host != "box" || s.LocalPort == st.LocalPort {
		t.Fatalf("connected to the program on the old port: host %q, port %d (was %d)", s.Host, s.LocalPort, st.LocalPort)
	}
	if got, _ := m.machine(st.ID); got.LocalPort != s.LocalPort {
		t.Fatalf("the new port is saved: %d, want %d", got.LocalPort, s.LocalPort)
	}
}

func TestListenTellsTheProjects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/events" {
			fmt.Fprint(w, `{"name":"HobStack"}`)
			return
		}
		fmt.Fprint(w, ": connected\n\ndata: {\"type\":\"ping\"}\n\ndata: {\"data\":{\"projectId\":4},\"type\":\"projects\"}\n\ndata: {\"data\":{\"projectId\":5},\"type\":\"notices\"}\n\n")
	}))
	defer srv.Close()
	m := fakeManager(t, "forward")
	st, _ := m.Add(Input{Name: "P", Target: "p", RemotePort: port(t, srv.URL)})
	waitState(t, m, st.ID, StateConnected)
	opened := 0
	var got []int64
	if err := m.Listen(t.Context(), st.ID, func() { opened++ }, func(id int64) { got = append(got, id) }); err != nil {
		t.Fatal(err)
	}
	if opened != 1 || len(got) != 1 || got[0] != 4 {
		t.Fatal(opened, got)
	}
}

// Start on Windows: `uname` fails or answers as Git's tools do, then the PowerShell script runs, and its reason reaches the page.
func TestStartThere(t *testing.T) {
	for shell, want := range map[string]string{"cmd": "HobStack did not start: sign in to Windows", "git": "HobStack did not start: sign in to Windows", "refused": "needs your own SSH key", "started": ""} {
		m := fakeManager(t, "start")
		t.Setenv("REMOTE_FAKE_SHELL", shell)
		st, _ := m.Add(Input{Name: "PC", Target: "me@pc", Auto: off()})
		err := m.StartThere(st.ID)
		if want == "" && err != nil || want != "" && (err == nil || !strings.HasPrefix(err.Error(), want) && !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v", shell, err)
		}
		m.Disconnect(st.ID)
	}
	m := fakeManager(t, "start")
	st, _ := m.Add(Input{Name: "PC", Target: "me@pc", RemotePort: 7778, Auto: off()})
	if err := m.StartThere(st.ID); err == nil || !strings.Contains(err.Error(), "port 7778") {
		t.Fatal(err)
	}
	if n := len(encodedPowerShell(windowsStart)); n > 8000 { // cmd.exe takes 8191 characters
		t.Fatalf("the command is %d characters", n)
	}
}

func fakeStart(args []string) {
	shell, command := os.Getenv("REMOTE_FAKE_SHELL"), args[len(args)-1]
	switch {
	case shell == "refused":
		fmt.Fprintln(os.Stderr, "me@pc: Permission denied (publickey).")
		os.Exit(255)
	case command == "uname -s" && shell == "git":
		fmt.Println("MINGW64_NT-10.0-26300")
	case command == "uname -s":
		fmt.Fprintln(os.Stderr, "operable program or batch file.")
		os.Exit(1)
	case strings.HasPrefix(command, "powershell ") && shell == "started":
		fmt.Println("started")
	case strings.HasPrefix(command, "powershell "):
		fmt.Println("error: HobStack did not start: sign in to Windows on that computer first")
		os.Exit(3)
	default:
		os.Exit(9)
	}
	os.Exit(0)
}
