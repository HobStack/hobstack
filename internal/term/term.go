// Package term runs the user's own shell in pseudo-terminals for the terminal panel (static/js/terminal.js).
// A session belongs to the app, not to a page: it keeps running while the user moves between pages, and a page
// that attaches gets the recent output first, then the live one. The sessions end with HobStack.
package term

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	maxSessions = 20
	keepOutput  = 256 << 10 // the output replayed to a page that attaches
	subBuffer   = 1024      // chunks waiting for a page; a page further behind is dropped and attaches again
	killAfter   = 2 * time.Second
)

var (
	ErrUnsupported = errors.New("the terminal is not available on this system yet")
	ErrTooMany     = errors.New("too many terminals are open; close one first")
)

// Info is what the UI sees of a session.
type Info struct {
	ID       string `json:"id"` // random: it is also what a page needs to attach
	FolderID int64  `json:"folderId"`
	Busy     bool   `json:"busy"` // a command runs in it (not only the shell waiting)
}

type Manager struct {
	mu       sync.Mutex
	sessions []*Session // in the order they were opened
	closed   bool
}

func NewManager() *Manager { return &Manager{} }

// Session is one shell in its pseudo-terminal.
type Session struct {
	ID        string
	ProjectID int64
	FolderID  int64

	pty  ptyProc
	done chan struct{} // closed when the shell ended

	mu    sync.Mutex
	out   []byte                   // the last keepOutput bytes
	subs  map[chan []byte]struct{} // the pages attached now
	ended bool
}

// ptyProc is the system's part: a shell and its pseudo-terminal (term_unix.go).
type ptyProc interface {
	Read(p []byte) (int, error)
	Write(p []byte) (int, error)
	Resize(cols, rows uint16) error
	Busy() bool
	Wait()   // until the shell ends
	Hangup() // what closing a terminal window does
	Kill()
	Close() error
}

// Open starts the user's shell in dir.
func (m *Manager) Open(projectID, folderID int64, dir string, cols, rows uint16) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, errors.New("HobStack is closing")
	}
	if len(m.sessions) >= maxSessions {
		return nil, ErrTooMany
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return nil, err
	}
	p, err := startShell(dir, cols, rows)
	if err != nil {
		return nil, err
	}
	s := &Session{ID: hex.EncodeToString(id), ProjectID: projectID, FolderID: folderID, pty: p,
		done: make(chan struct{}), subs: map[chan []byte]struct{}{}}
	m.sessions = append(m.sessions, s)
	go s.run(m)
	return s, nil
}

// run copies the shell's output until it ends, then takes the session out of the list.
func (s *Session) run(m *Manager) {
	read := make(chan struct{})
	go func() {
		defer close(read)
		buf := make([]byte, 32<<10)
		for {
			n, err := s.pty.Read(buf)
			if n > 0 {
				s.publish(bytes.Clone(buf[:n]))
			}
			if err != nil {
				return
			}
		}
	}()
	s.pty.Wait()
	// the last output; a background command may still hold the terminal, so we do not wait for it
	select {
	case <-read:
	case <-time.After(200 * time.Millisecond):
	}
	m.remove(s) // first: List and Busy must not ask a closed terminal
	s.pty.Close()
	s.mu.Lock()
	s.ended = true
	for c := range s.subs {
		close(c)
	}
	s.subs = nil
	s.mu.Unlock()
	close(s.done)
}

func (s *Session) publish(b []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	s.out = append(s.out, b...)
	if over := len(s.out) - keepOutput; over > 0 {
		// cut at a line's end, so the replay does not start in the middle of a color code
		if i := bytes.IndexByte(s.out[over:], '\n'); i >= 0 {
			over += i + 1
		}
		s.out = bytes.Clone(s.out[over:])
	}
	for c := range s.subs {
		select {
		case c <- b:
		default: // too far behind: its channel closes, the page attaches again and gets the replay
			delete(s.subs, c)
			close(c)
		}
	}
}

// Attach returns the recent output and a channel with what follows. The channel closes when the shell ends or
// the page is too far behind (Done tells them apart); detach is always called.
func (s *Session) Attach() (replay []byte, live <-chan []byte, detach func()) {
	c := make(chan []byte, subBuffer)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		close(c)
		return bytes.Clone(s.out), c, func() {}
	}
	s.subs[c] = struct{}{}
	return bytes.Clone(s.out), c, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, ok := s.subs[c]; ok {
			delete(s.subs, c)
			close(c)
		}
	}
}

func (s *Session) Done() <-chan struct{}          { return s.done }
func (s *Session) Input(b []byte) error           { _, err := s.pty.Write(b); return err }
func (s *Session) Resize(cols, rows uint16) error { return s.pty.Resize(cols, rows) }

// Close ends the shell and what runs in it: hang up, then kill if it is still there.
func (s *Session) Close() {
	s.pty.Hangup()
	select {
	case <-s.done:
	case <-time.After(killAfter):
		s.pty.Kill()
		<-s.done
	}
}

func (m *Manager) Get(projectID int64, id string) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sessions {
		if s.ID == id && s.ProjectID == projectID {
			return s
		}
	}
	return nil
}

func (m *Manager) List(projectID int64) []Info {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := []Info{}
	for _, s := range m.sessions {
		if s.ProjectID == projectID {
			list = append(list, Info{ID: s.ID, FolderID: s.FolderID, Busy: s.pty.Busy()})
		}
	}
	return list
}

// Busy counts the terminals with a command running, in every project: a restart would stop them.
func (m *Manager) Busy() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, s := range m.sessions {
		if s.pty.Busy() {
			n++
		}
	}
	return n
}

func (m *Manager) remove(s *Session) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, x := range m.sessions {
		if x == s {
			m.sessions = append(m.sessions[:i:i], m.sessions[i+1:]...)
			return
		}
	}
}

// CloseAll ends every session, at HobStack's shutdown; none can be opened after it.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	m.closed = true
	all := append([]*Session(nil), m.sessions...)
	m.mu.Unlock()
	var wg sync.WaitGroup
	for _, s := range all {
		wg.Go(s.Close)
	}
	wg.Wait()
}

// shellEnv is HobStack's environment plus what a terminal program sets.
func shellEnv() []string {
	set := []string{"COLORTERM=truecolor", "TERM_PROGRAM=HobStack"}
	if runtime.GOOS != "windows" {
		set = append(set, "TERM=xterm-256color")
		// started from Finder there is no locale, and the shell would break non-ASCII text
		if os.Getenv("LC_ALL") == "" && os.Getenv("LC_CTYPE") == "" && os.Getenv("LANG") == "" {
			set = append(set, "LANG=en_US.UTF-8")
		}
	}
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.ContainsFunc(set, func(s string) bool { n, _, _ := strings.Cut(s, "="); return strings.EqualFold(n, name) })
	})
	return append(env, set...)
}
