package web

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/coder/websocket"

	"hobstack/internal/store"
	"hobstack/internal/term"
)

// The terminal panel (static/js/terminal.js, internal/term): the user's shell in a project's folder. The keys and the
// output go over a WebSocket, the only one in the app (the rest is SSE + POST): one request per key would lag.
//
// Only the app's own window may use it. The API has no sign-in, so whatever runs on this computer can call it, also an
// agent with curl, which would get a shell past the project's command rules. The window gives its page a key made at
// this start (cmd/hobstack); it is never in an HTTP answer, in a file or in an environment. No key = no terminal.

const (
	termKeyHeader = "X-HobStack-Terminal"
	termProtocol  = "hobstack-terminal" // the WebSocket cannot send headers: it offers this protocol and the key as a second one
)

// SetTerminalKey enables the terminal for the pages that know key ("" = nobody).
func (s *Server) SetTerminalKey(key string) { s.termKey = key }

func (s *Server) termKeyOK(key string) bool {
	return s.termKey != "" && subtle.ConstantTimeCompare([]byte(key), []byte(s.termKey)) == 1
}

// termGuard refuses a request without the window's key.
func (s *Server) termGuard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.termKeyOK(r.Header.Get(termKeyHeader)) {
			writeErr(w, http.StatusForbidden, "the terminal works only in the HobStack window")
			return
		}
		next(w, r)
	}
}

func (s *Server) termRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/projects/{id}/terminals", s.termGuard(s.listTerminals))
	mux.HandleFunc("POST /api/projects/{id}/terminals", s.termGuard(s.openTerminal))
	mux.HandleFunc("DELETE /api/projects/{id}/terminals/{term}", s.termGuard(s.closeTerminal))
	mux.HandleFunc("GET /api/projects/{id}/terminals/{term}/ws", s.attachTerminal)
}

// CloseTerminals ends the shells, at shutdown.
func (s *Server) CloseTerminals() { s.terms.CloseAll() }

// BusyTerminals: how many run a command now (the automatic update waits for them).
func (s *Server) BusyTerminals() int { return s.terms.Busy() }

func (s *Server) listTerminals(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"supported": term.Supported(), "windowsBuild": term.Build(), "terminals": s.terms.List(id)})
}

// termSize: a sane size, whatever the page sends.
func termSize(cols, rows int) (uint16, uint16) {
	return uint16(min(max(cols, 2), 1000)), uint16(min(max(rows, 1), 1000))
}

// openTerminal: POST {folderId, cols, rows}. It takes no command: the user types it.
func (s *Server) openTerminal(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		fail(w, err)
		return
	}
	p, err := s.st.GetProject(id)
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		FolderID   *int64 `json:"folderId"`
		Cols, Rows int
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	folder := store.HomeFolder(store.Agent{FolderID: in.FolderID}, p.Folders)
	if in.FolderID != nil && folder.ID != *in.FolderID {
		fail(w, badRequest("unknown folder"))
		return
	}
	if info, err := os.Stat(folder.Path); err != nil || !info.IsDir() {
		fail(w, badRequest("the folder does not exist: "+folder.Path))
		return
	}
	cols, rows := termSize(in.Cols, in.Rows)
	t, err := s.terms.Open(id, folder.ID, folder.Path, cols, rows)
	if errors.Is(err, term.ErrUnsupported) || errors.Is(err, term.ErrTooMany) {
		err = badRequest(err.Error())
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, term.Info{ID: t.ID, FolderID: t.FolderID})
}

func (s *Server) terminal(w http.ResponseWriter, r *http.Request) *term.Session {
	id, err := pathID(r)
	if err != nil {
		fail(w, err)
		return nil
	}
	t := s.terms.Get(id, r.PathValue("term"))
	if t == nil {
		writeErr(w, http.StatusNotFound, "this terminal is closed")
	}
	return t
}

func (s *Server) closeTerminal(w http.ResponseWriter, r *http.Request) {
	if t := s.terminal(w, r); t != nil {
		t.Close()
		w.WriteHeader(http.StatusNoContent)
	}
}

// attachTerminal: the WebSocket. From the server: binary = output (the first message is the replay, maybe empty),
// close code 1000 = the shell ended. From the page: binary = keys, text = {cols, rows}.
func (s *Server) attachTerminal(w http.ResponseWriter, r *http.Request) {
	// A WebSocket is not covered by the browser's same-origin policy, so any site could try this address. The library
	// refuses an Origin other than our Host by itself; a missing one is refused here (every browser sends it).
	if r.Header.Get("Origin") == "" {
		writeErr(w, http.StatusForbidden, "origin required")
		return
	}
	offered := strings.Split(r.Header.Get("Sec-WebSocket-Protocol"), ",")
	if len(offered) != 2 || !s.termKeyOK(strings.TrimSpace(offered[1])) {
		writeErr(w, http.StatusForbidden, "the terminal works only in the HobStack window")
		return
	}
	t := s.terminal(w, r)
	if t == nil {
		return
	}
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{termProtocol}})
	if err != nil {
		return // Accept has answered
	}
	defer c.CloseNow()
	c.SetReadLimit(4 << 20) // a large paste

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go func() { // keys and sizes; ends with the connection
		defer cancel()
		for {
			kind, data, err := c.Read(ctx)
			if err != nil {
				return
			}
			if kind == websocket.MessageBinary {
				if t.Input(data) != nil {
					return
				}
				continue
			}
			var size struct{ Cols, Rows int }
			if json.Unmarshal(data, &size) == nil && size.Cols > 0 && size.Rows > 0 {
				t.Resize(termSize(size.Cols, size.Rows))
			}
		}
	}()

	send := func(b []byte) error {
		wctx, done := context.WithTimeout(ctx, 10*time.Second)
		defer done()
		return c.Write(wctx, websocket.MessageBinary, b)
	}
	replay, live, detach := t.Attach()
	defer detach()
	if send(replay) != nil {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case b, ok := <-live:
			if !ok {
				select {
				case <-t.Done():
					c.Close(websocket.StatusNormalClosure, "ended")
				case <-time.After(time.Second): // dropped for being behind: the page attaches again
					c.Close(websocket.StatusTryAgainLater, "behind")
				}
				return
			}
			if send(b) != nil {
				return
			}
		}
	}
}
