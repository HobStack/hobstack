//go:build !windows

package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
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
	p := e.createProject(t, t.TempDir())
	base := fmt.Sprintf("/api/projects/%d/terminals", p.ID)

	if code, _ := e.do(t, "POST", base, map[string]any{"folderId": 9999}); code != 400 {
		t.Errorf("another project's folder: %d, want 400", code)
	}
	code, raw := e.do(t, "POST", base, map[string]any{"cols": 80, "rows": 24})
	if code != 201 {
		t.Fatalf("open: %d %s", code, raw)
	}
	var info struct{ ID string }
	json.Unmarshal(raw, &info)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	dial := func(origin string) (*websocket.Conn, int) {
		h := http.Header{}
		if origin != "" {
			h.Set("Origin", origin)
		}
		c, res, err := websocket.Dial(ctx, e.ts.URL+base+"/"+info.ID+"/ws", &websocket.DialOptions{HTTPHeader: h})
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
		if c, code := dial(origin); code != 403 {
			if c != nil {
				c.CloseNow()
			}
			t.Errorf("origin %q: %d, want 403", origin, code)
		}
	}

	c, code := dial(e.ts.URL)
	if code != 101 {
		t.Fatalf("own origin: %d", code)
	}
	defer c.CloseNow()
	c.Write(ctx, websocket.MessageText, []byte(`{"cols":101,"rows":31}`))
	c.Write(ctx, websocket.MessageBinary, []byte("stty size; exit\n"))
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
	if !strings.Contains(out.String(), "31 101") {
		t.Errorf("no size in %q", out.String())
	}
}
