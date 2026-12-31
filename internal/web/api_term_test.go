//go:build !windows

package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestTerminal(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("HOME", t.TempDir())
	e := setup(t)
	t.Cleanup(e.srv.CloseTerminals)
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	p := e.createProject(t, dir)
	base := fmt.Sprintf("/api/projects/%d/terminals", p.ID)
	const key = "WINDOWKEY"
	do := func(method, path, k string, body any) (int, []byte) {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, e.ts.URL+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if k != "" {
			req.Header.Set("X-HobStack-Terminal", k)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res.StatusCode, raw
	}

	// without a window nobody has a terminal; with one, only who knows its key (not an agent's curl)
	if code, _ := do("POST", base, "", map[string]any{}); code != 403 {
		t.Errorf("no key set: %d, want 403", code)
	}
	e.srv.SetTerminalKey(key)
	for _, k := range []string{"", "wrong"} {
		for _, method := range []string{"GET", "POST"} {
			if code, _ := do(method, base, k, map[string]any{}); code != 403 {
				t.Errorf("%s with key %q: %d, want 403", method, k, code)
			}
		}
	}

	code, raw := do("POST", base, key, map[string]any{"cols": 80, "rows": 24})
	if code != 201 {
		t.Fatalf("open: %d %s", code, raw)
	}
	var info struct{ ID string }
	json.Unmarshal(raw, &info)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	dial := func(origin, k string) (*websocket.Conn, int) {
		h := http.Header{}
		if origin != "" {
			h.Set("Origin", origin)
		}
		c, res, err := websocket.Dial(ctx, e.ts.URL+base+"/"+info.ID+"/ws", &websocket.DialOptions{HTTPHeader: h, Subprotocols: []string{"hobstack-terminal", k}})
		if err != nil {
			if res == nil {
				t.Fatal(err)
			}
			return nil, res.StatusCode
		}
		return c, 101
	}
	// a site in the user's browser must not reach the shell
	for _, origin := range []string{"", "https://evil.example", "http://127.0.0.1:1", "null"} {
		if c, code := dial(origin, key); code != 403 {
			if c != nil {
				c.CloseNow()
			}
			t.Errorf("origin %q: %d, want 403", origin, code)
		}
	}

	if _, code := dial(e.ts.URL, "wrong"); code != 403 {
		t.Errorf("wrong key: %d, want 403", code)
	}

	c, code := dial(e.ts.URL, key)
	if code != 101 {
		t.Fatalf("own origin: %d", code)
	}
	defer c.CloseNow()
	c.Write(ctx, websocket.MessageText, []byte(`{"cols":101,"rows":31}`))
	c.Write(ctx, websocket.MessageBinary, []byte("pwd; stty size; exit\n"))
	var out strings.Builder
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			if websocket.CloseStatus(err) != websocket.StatusNormalClosure {
				t.Errorf("closed with %v, want a normal closure", err)
			}
			break
		}
		out.Write(b)
	}
	if !strings.Contains(out.String(), dir+"\r\n") {
		t.Errorf("not in the project's path %s: %q", dir, out.String())
	}
	if !strings.Contains(out.String(), "31 101") {
		t.Errorf("no size in %q", out.String())
	}
}
