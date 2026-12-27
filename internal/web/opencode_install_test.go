package web

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestOpenCodeInstallAPI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	e := setup(t)
	home := t.TempDir()
	e.srv.SetOpenCode(context.Background(), home)
	e.srv.opencode.find = func(h string) string {
		p := filepath.Join(h, ".opencode", "bin", "opencode")
		if _, err := os.Stat(p); err == nil {
			return p
		}
		return ""
	}
	bin := filepath.Join(home, ".opencode", "bin", "opencode")
	e.srv.opencode.install.SetCommand(func(ctx context.Context) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c",
			"mkdir -p '"+filepath.Dir(bin)+"' && printf '#!/bin/sh\\necho 0.0.0-test\\n' > '"+bin+"' && chmod +x '"+bin+"' && echo installed")
	})

	code, raw := e.do(t, "GET", "/api/opencode", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/opencode: %d %s", code, raw)
	}
	var st map[string]any
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	if st["found"] != false {
		t.Fatalf("before install: %s", raw)
	}
	cmd, _ := st["installCommand"].([]any)
	if len(cmd) == 0 {
		t.Fatalf("installCommand missing: %s", raw)
	}

	code, raw = e.do(t, "POST", "/api/opencode/install", nil)
	if code != http.StatusAccepted {
		t.Fatalf("POST install: %d %s", code, raw)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		code, raw = e.do(t, "GET", "/api/opencode", nil)
		if err := json.Unmarshal(raw, &st); err != nil {
			t.Fatal(err)
		}
		inst, _ := st["install"].(map[string]any)
		if inst != nil && inst["running"] == false && inst["done"] == true {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if st["found"] != true {
		t.Fatalf("after install: %s", raw)
	}
	if e.srv.runs.OpenCode() == "" {
		t.Fatal("manager did not receive the new opencode binary")
	}

	code, raw = e.do(t, "GET", "/api/info", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/info: %d %s", code, raw)
	}
	var info struct {
		Runners []struct {
			ID        string `json:"id"`
			Installed bool   `json:"installed"`
		} `json:"runners"`
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		t.Fatal(err)
	}
	ok := false
	for _, r := range info.Runners {
		if r.ID == "opencode" && r.Installed {
			ok = true
		}
	}
	if !ok {
		t.Fatalf("/api/info did not report opencode installed: %s", raw)
	}
}

func TestOpenCodeInstallUnavailable(t *testing.T) {
	e := setup(t)
	code, _ := e.do(t, "GET", "/api/opencode", nil)
	if code != http.StatusServiceUnavailable {
		t.Fatalf("without SetOpenCode: %d", code)
	}
}

func TestOpenCodeCheckRefinds(t *testing.T) {
	e := setup(t)
	home := t.TempDir()
	e.srv.SetOpenCode(context.Background(), home)
	bin := filepath.Join(home, "opencode")
	if err := os.WriteFile(bin, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	found := ""
	e.srv.opencode.find = func(string) string { return found }
	code, raw := e.do(t, "GET", "/api/opencode", nil)
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, raw)
	}
	found = bin
	code, raw = e.do(t, "POST", "/api/opencode/check", nil)
	if code != http.StatusOK {
		t.Fatalf("check: %d %s", code, raw)
	}
	var st struct {
		Found bool   `json:"found"`
		Path  string `json:"path"`
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	if !st.Found || st.Path != bin {
		t.Fatalf("check: %+v %s", st, raw)
	}
	if e.srv.runs.OpenCode() != bin {
		t.Fatalf("manager path %q", e.srv.runs.OpenCode())
	}
}
