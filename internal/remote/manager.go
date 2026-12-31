package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"hobstack/internal/appprefs"
	"hobstack/internal/config"
)

// ErrNotFound: no machine with that id.
var ErrNotFound = errors.New("machine not found")

// ErrNoSSH: the system has no ssh client.
var ErrNoSSH = errors.New("no ssh client found: install OpenSSH")

// Status: a machine with its tunnel's state, as the API shows it.
type Status struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Target     string `json:"target"`
	RemotePort int    `json:"remotePort"`
	LocalPort  int    `json:"localPort"`
	Auto       bool   `json:"auto"`
	State      string `json:"state"`
	Error      string `json:"error,omitempty"`
	Version    string `json:"version,omitempty"` // the remote HobStack's version (newer remotes only)
	Host       string `json:"host,omitempty"`    // the remote machine's hostname (newer remotes only)
	URL        string `json:"url,omitempty"`     // where its UI opens, once connected
	Paired     bool   `json:"paired"`            // HobStack's key is installed there (tunnel only: no "Start HobStack there")
	RePair     bool   `json:"rePair,omitempty"`  // paired for another port: the key cannot reach the current one
}

// tunnel: the live side of one machine (only while it is connecting / connected / retrying).
type tunnel struct {
	cancel  context.CancelFunc
	done    chan struct{} // closed when the loop has ended (and ssh is gone)
	state   string
	err     string
	version string
	host    string
	wake    chan struct{} // Wake: end the wait before the next try
	said    []string      // the problems logged since it last worked (a computer that is off is one line, not one per try)
}

// Manager keeps the tunnels. The machines themselves live in app.json (appprefs).
type Manager struct {
	root     string // the data folder, where app.json is
	ssh      string // the ssh client's path; "" = not found
	OnChange func() // called after any state change (the web layer publishes the SSE event); set before Start

	// test seams
	probeEvery time.Duration
	wait       func(attempt int) time.Duration // before the next try (backoff)
	patience   time.Duration                   // how long "connecting" waits before saying "noapp"

	mu           sync.Mutex
	tunnels      map[string]*tunnel
	closed       bool
	enabling     bool               // EnableSSH is running
	enableErr    string             // its last failure
	enableStep   string             // what it is doing now ("Installing OpenSSH Server…"), shown under Turning SSH on
	enableCancel context.CancelFunc // stops the wait (Stop waiting)
	enableStop   bool               // the user stopped the wait
	enableOff    bool               // the running switch turns SSH off (Turn off SSH)
}

func New(root string) *Manager {
	return &Manager{
		root:       root,
		ssh:        FindSSH(),
		probeEvery: 500 * time.Millisecond,
		wait:       backoff,
		patience:   15 * time.Second,
		tunnels:    map[string]*tunnel{},
	}
}

// FindSSH looks for the ssh client on PATH and, on Windows, in the built-in OpenSSH folder.
func FindSSH() string {
	if p, err := exec.LookPath("ssh"); err == nil {
		return p
	}
	if runtime.GOOS == "windows" {
		p := filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", "ssh.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// SSHFound: the UI tells the user to install OpenSSH when false.
func (m *Manager) SSHFound() bool { return m.ssh != "" }

// Start connects the machines that connect at startup.
func (m *Manager) Start() {
	for _, mc := range appprefs.Load(m.root).Machines {
		if mc.AutoOn() {
			m.Connect(mc.ID)
		}
	}
}

// Close stops every tunnel and waits for the ssh processes to end (at exit / restart).
func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	var waits []chan struct{}
	for id, t := range m.tunnels {
		t.cancel()
		waits = append(waits, t.done)
		delete(m.tunnels, id)
	}
	m.mu.Unlock()
	for _, d := range waits {
		select {
		case <-d:
		case <-time.After(3 * time.Second):
		}
	}
}

func (m *Manager) changed() {
	if m.OnChange != nil {
		m.OnChange()
	}
}

// List: every machine with its state, in the saved order.
func (m *Manager) List() []Status {
	machines := appprefs.Load(m.root).Machines
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Status, 0, len(machines))
	for _, mc := range machines {
		out = append(out, m.statusLocked(mc))
	}
	return out
}

// Get: one machine's status.
func (m *Manager) Get(id string) (Status, error) {
	mc, ok := m.machine(id)
	if !ok {
		return Status{}, ErrNotFound
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.statusLocked(mc), nil
}

func (m *Manager) statusLocked(mc appprefs.Machine) Status {
	s := Status{ID: mc.ID, Name: mc.Name, Target: mc.Target, RemotePort: remotePort(mc), LocalPort: mc.LocalPort,
		Auto: mc.AutoOn(), State: StateOff, Paired: mc.Paired}
	s.RePair = mc.Paired && mc.PairedPort != 0 && mc.PairedPort != remotePort(mc)
	if t := m.tunnels[mc.ID]; t != nil {
		s.State, s.Error, s.Version, s.Host = t.state, t.err, t.version, t.host
	}
	if s.State == StateConnected {
		s.URL = fmt.Sprintf("http://127.0.0.1:%d/", mc.LocalPort)
	}
	return s
}

func (m *Manager) machine(id string) (appprefs.Machine, bool) {
	for _, mc := range appprefs.Load(m.root).Machines {
		if mc.ID == id {
			return mc, true
		}
	}
	return appprefs.Machine{}, false
}

// Add saves a new machine (with its local port chosen now) and connects it when Auto.
func (m *Manager) Add(in Input) (Status, error) {
	if err := in.Clean(); err != nil {
		return Status{}, err
	}
	var added appprefs.Machine
	var fail error
	err := appprefs.Update(m.root, func(p *appprefs.Prefs) {
		if len(p.Machines) >= MaxMachines {
			fail = InputError(fmt.Sprintf("At most %d machines", MaxMachines))
			return
		}
		taken := map[int]bool{}
		for _, mc := range p.Machines {
			if strings.EqualFold(mc.Name, in.Name) {
				fail = InputError(fmt.Sprintf("A machine named %q already exists", in.Name))
				return
			}
			taken[mc.LocalPort] = true
		}
		port, err := pickPort(taken, portFree)
		if err != nil {
			fail = err
			return
		}
		added = appprefs.Machine{ID: newID(), Name: in.Name, Target: in.Target, RemotePort: in.RemotePort,
			LocalPort: port, Auto: in.Auto}
		p.Machines = append(p.Machines, added)
	})
	if err == nil {
		err = fail
	}
	if err != nil {
		return Status{}, err
	}
	m.changed()
	if added.AutoOn() {
		m.Connect(added.ID)
	}
	return m.Get(added.ID)
}

// Update changes a machine; a live tunnel restarts when the target or the port changed.
func (m *Manager) Update(id string, in Input) (Status, error) {
	if err := in.Clean(); err != nil {
		return Status{}, err
	}
	var before appprefs.Machine
	var fail error
	err := appprefs.Update(m.root, func(p *appprefs.Prefs) {
		i := slices.IndexFunc(p.Machines, func(mc appprefs.Machine) bool { return mc.ID == id })
		if i < 0 {
			fail = ErrNotFound
			return
		}
		for _, mc := range p.Machines {
			if mc.ID != id && strings.EqualFold(mc.Name, in.Name) {
				fail = InputError(fmt.Sprintf("A machine named %q already exists", in.Name))
				return
			}
		}
		before = p.Machines[i]
		p.Machines[i].Name, p.Machines[i].Target, p.Machines[i].RemotePort = in.Name, in.Target, in.RemotePort
		if in.Auto != nil {
			p.Machines[i].Auto = in.Auto
		}
	})
	if err == nil {
		err = fail
	}
	if err != nil {
		return Status{}, err
	}
	if (before.Target != in.Target || remotePort(before) != remotePort(appprefs.Machine{RemotePort: in.RemotePort})) && m.live(id) {
		m.Disconnect(id)
		m.Connect(id)
	}
	m.changed()
	return m.Get(id)
}

// Remove stops the tunnel and forgets the machine.
func (m *Manager) Remove(id string) error {
	if _, ok := m.machine(id); !ok {
		return ErrNotFound
	}
	m.Disconnect(id)
	err := appprefs.Update(m.root, func(p *appprefs.Prefs) {
		p.Machines = slices.DeleteFunc(p.Machines, func(mc appprefs.Machine) bool { return mc.ID == id })
	})
	m.changed()
	return err
}

func (m *Manager) live(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tunnels[id] != nil
}

// Connect starts the machine's tunnel (nothing when it already runs).
func (m *Manager) Connect(id string) error {
	mc, ok := m.machine(id)
	if !ok {
		return ErrNotFound
	}
	if m.ssh == "" {
		return ErrNoSSH
	}
	m.mu.Lock()
	if m.closed || m.tunnels[id] != nil {
		m.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	t := &tunnel{cancel: cancel, done: make(chan struct{}), state: StateConnecting, wake: make(chan struct{}, 1)}
	m.tunnels[id] = t
	m.mu.Unlock()
	go m.loop(ctx, mc, t)
	m.changed()
	return nil
}

// Wake makes the tunnels that wait for their next try do it now: the user looks at the machines.
func (m *Manager) Wake() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.tunnels {
		if t.state == StateFailed {
			select {
			case t.wake <- struct{}{}:
			default:
			}
		}
	}
}

// Disconnect stops the tunnel and waits for ssh to end.
func (m *Manager) Disconnect(id string) {
	m.mu.Lock()
	t := m.tunnels[id]
	delete(m.tunnels, id)
	m.mu.Unlock()
	if t == nil {
		return
	}
	t.cancel()
	select {
	case <-t.done:
	case <-time.After(3 * time.Second):
	}
	m.changed()
}

// set changes a tunnel's state (only while it is still the machine's tunnel) and tells the UI.
func (m *Manager) set(id string, t *tunnel, fn func(*tunnel)) {
	m.mu.Lock()
	if m.tunnels[id] != t {
		m.mu.Unlock()
		return
	}
	before := *t
	fn(t)
	same := before.state == t.state && before.err == t.err && before.version == t.version && before.host == t.host
	line := ""
	if !same {
		line = t.news()
	}
	m.mu.Unlock()
	if !same {
		if line != "" {
			log.Printf("machine %s: %s", id, line)
		}
		m.changed()
	}
}

// news: what the log says about the new state; "" = nothing new (another try, or a problem already told since it last worked).
func (t *tunnel) news() string {
	switch t.state {
	case StateConnected:
		t.said = nil
		return "connected"
	case StateFailed, StateNoApp:
		if !slices.Contains(t.said, t.err) {
			t.said = append(t.said, t.err)
			return t.err + " (it keeps trying; the same problem is not logged again)"
		}
	}
	return ""
}

// loop keeps one tunnel up until ctx ends: starts ssh, probes the remote HobStack, retries with backoff.
func (m *Manager) loop(ctx context.Context, mc appprefs.Machine, t *tunnel) {
	defer close(t.done)
	for attempt := 1; ; attempt++ {
		ok, stop := m.once(ctx, &mc, t)
		if stop || ctx.Err() != nil {
			return
		}
		if ok {
			attempt = 0 // it worked for a while: the next retry starts fast again
		}
		select {
		case <-ctx.Done():
			return
		case <-t.wake:
		case <-time.After(m.wait(max(attempt, 1))):
		}
		m.set(mc.ID, t, func(t *tunnel) { t.state = StateConnecting })
	}
}

// once runs one ssh process until it exits. ok = the remote HobStack answered at some point;
// stop = do not retry (the port is not a HobStack).
func (m *Manager) once(ctx context.Context, mc *appprefs.Machine, t *tunnel) (ok, stop bool) {
	// ssh opens the local port only once it reached the machine (up to ConnectTimeout): until then a probe would ask
	// whatever else listens there (another program, a second HobStack) and take it for the machine. A busy port is
	// replaced by a free one first.
	if !portFree(mc.LocalPort) {
		if err := m.movePort(mc); err != nil {
			m.set(mc.ID, t, func(t *tunnel) { t.state, t.err = StateFailed, err.Error() })
			return false, false
		}
	}
	cmd := exec.CommandContext(ctx, m.ssh, append(m.keyArgs(), sshArgs(mc.Target, mc.LocalPort, remotePort(*mc))...)...)
	setProcessGroup(cmd)
	errs := &tail{}
	cmd.Stderr = errs
	if err := cmd.Start(); err != nil {
		m.set(mc.ID, t, func(t *tunnel) { t.state, t.err = StateFailed, "could not start ssh: "+err.Error() })
		return false, false
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	started := time.Now()
	tick := time.NewTicker(m.probeEvery)
	defer tick.Stop()
	for {
		select {
		case <-exited:
			if ctx.Err() != nil {
				return ok, true
			}
			msg := lastLine(errs.String())
			if msg == "" {
				msg = "ssh exited"
			}
			if h := sshHint(msg, mc.Target); h != "" {
				msg += " (" + h + ")"
			}
			m.set(mc.ID, t, func(t *tunnel) { t.state, t.err = StateFailed, msg })
			return ok, false
		case <-tick.C:
		}
		info, kind := probe(ctx, mc.LocalPort)
		switch {
		case kind == probeHobStack:
			if !ok {
				tick.Reset(5 * time.Second) // connected: keep checking it stays so
			}
			ok = true
			m.set(mc.ID, t, func(t *tunnel) {
				t.state, t.err, t.version, t.host = StateConnected, "", info.Version, info.Host
			})
		case kind == probeOther:
			m.set(mc.ID, t, func(t *tunnel) {
				t.state = StateFailed
				t.err = fmt.Sprintf("port %d on %s answers, but it is not HobStack: check the remote port", remotePort(*mc), mc.Target)
			})
			killTree(cmd)
			<-exited
			return ok, true
		case ok || time.Since(started) > m.patience:
			// the tunnel stands (ssh is still running) but nobody answers on the other side
			if time.Since(started) > m.patience {
				tick.Reset(5 * time.Second)
			}
			m.set(mc.ID, t, func(t *tunnel) {
				t.state, t.err = StateNoApp, fmt.Sprintf("connected to %s, but HobStack is not running there (port %d)", mc.Target, remotePort(*mc))
			})
		}
	}
}

// movePort gives the machine a free local port (its own is taken by another program) and saves it.
func (m *Manager) movePort(mc *appprefs.Machine) error {
	old := mc.LocalPort
	var port int
	var fail error
	err := appprefs.Update(m.root, func(p *appprefs.Prefs) {
		taken := map[int]bool{old: true}
		for _, x := range p.Machines {
			taken[x.LocalPort] = true
		}
		if port, fail = pickPort(taken, portFree); fail != nil {
			return
		}
		for i := range p.Machines {
			if p.Machines[i].ID == mc.ID {
				p.Machines[i].LocalPort = port
			}
		}
	})
	if err == nil {
		err = fail
	}
	if err != nil {
		return fmt.Errorf("local port %d is used by another program, and no other port is free: %v", old, err)
	}
	mc.LocalPort = port
	log.Printf("machine %s: local port %d is used by another program; the tunnel moves to %d", mc.ID, old, port)
	m.changed()
	return nil
}

// remoteInfo: what /api/info tells about the remote HobStack.
type remoteInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Host    string `json:"host"`
}

const (
	probeNone     = iota // no answer (the tunnel is not up yet, or nothing listens on the other side)
	probeHobStack        // a HobStack answered
	probeOther           // something else answered
)

var probeClient = &http.Client{Timeout: 3 * time.Second}

// probe asks the remote /api/info through the tunnel.
func probe(ctx context.Context, port int) (remoteInfo, int) {
	req, _ := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://127.0.0.1:%d/api/info", port), nil)
	resp, err := probeClient.Do(req)
	if err != nil {
		return remoteInfo{}, probeNone
	}
	defer resp.Body.Close()
	var info remoteInfo
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&info) != nil ||
		info.Name != config.DisplayName {
		return remoteInfo{}, probeOther
	}
	return info, probeHobStack
}

// tail keeps the last 4 KB written to it (ssh's stderr).
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > 4096 {
		t.buf = t.buf[len(t.buf)-4096:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}
