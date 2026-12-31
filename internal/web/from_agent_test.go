//go:build !windows

package web

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hobstack/internal/runner"
)

// A run's claude (and what it starts) can read the API, but cannot change anything through it; the user's pages can,
// also while the run works.
func TestRunsCannotChangeThroughTheAPI(t *testing.T) {
	e := setup(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "claude")
	script := `#!/bin/sh
call() { curl -s -o "$OUT/body-$1" -w '%{http_code}' -X "$2" -H 'Content-Type: application/json' -d "$4" "$URL$3" > "$OUT/$1.tmp"; mv "$OUT/$1.tmp" "$OUT/$1"; }
call put POST /api/settings/commands/reset '{}'
sh -c "curl -s -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' '$URL/api/access/1/allow-task'; true" > "$OUT/script"
curl -s -o /dev/null -w '%{http_code}' "$URL/api/info" > "$OUT/get"
call hook POST /api/hook-report/nope/start '{}'
sleep 30
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	e.srv.runs = runner.NewManager(bin, t.TempDir())
	ts := httptest.NewServer(e.srv.Handler())
	defer ts.Close()
	t.Setenv("OUT", dir)
	t.Setenv("URL", ts.URL)
	done := make(chan runner.Outcome, 1)
	run, err := e.srv.runs.Start(runner.Spec{Key: "a", Dir: dir}, func(o runner.Outcome) { done <- o })
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		b, _ := os.ReadFile(filepath.Join(dir, name))
		return string(b)
	}
	for end := time.Now().Add(20 * time.Second); read("hook") == "" && time.Now().Before(end); {
		time.Sleep(20 * time.Millisecond)
	}
	if read("put") != "403" || !strings.Contains(read("body-put"), "agent's run") {
		t.Errorf("curl: %s %s", read("put"), read("body-put"))
	}
	if read("script") != "403" {
		t.Errorf("from a script: %s", read("script"))
	}
	if read("get") != "200" {
		t.Errorf("reading: %s", read("get"))
	}
	if got := read("hook"); got == "403" || got == "" {
		t.Errorf("the hooks' report: %q", got)
	}
	e.ts = ts
	if code, body := e.do(t, "POST", "/api/access/1/dismiss", nil); code == 403 {
		t.Errorf("the user's own request while the run works: %d %s", code, body)
	}
	if len(e.srv.runs.PIDs()) != 1 {
		t.Error("the run's process is not listed")
	}
	e.srv.runs.Stop(run.ID)
	<-done
	if len(e.srv.runs.PIDs()) != 0 {
		t.Error("a run that ended is still listed")
	}
}
