package web

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestOpenCodeProvidersAPI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	e := setup(t)
	home := t.TempDir()
	bin := filepath.Join(home, "opencode")
	state := filepath.Join(home, "connected")
	script := `#!/bin/sh
if [ "$1" = auth ] && [ "$2" = list ]; then
  if [ -f "` + state + `" ]; then
    echo '[{"id":"xai","name":"xAI","connections":[{"id":"cred_1","label":"API key","method":"key"}]}]'
  else
    echo '[]'
  fi
  exit 0
fi
if [ "$1" = auth ] && [ "$2" = import ]; then
  cat > "` + home + `/imported.json"
  echo connected > "` + state + `"
  echo Imported 1 credential
  exit 0
fi
if [ "$1" = auth ] && [ "$2" = logout ]; then rm -f "` + state + `"; exit 0; fi
if [ "$1" = models ]; then
  if [ -f "` + state + `" ]; then echo xai/grok-4; else echo opencode/big-pickle; fi
  exit 0
fi
exit 1
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	e.srv.SetOpenCode(context.Background(), home)
	e.srv.runs.SetOpenCode(bin)

	code, raw := e.do(t, "GET", "/api/opencode/providers", nil)
	if code != http.StatusOK {
		t.Fatalf("GET providers: %d %s", code, raw)
	}
	if strings.Contains(string(raw), "sk-") {
		t.Fatalf("secret leaked: %s", raw)
	}
	var view struct {
		Installed bool `json:"installed"`
		Providers []struct {
			ID        string `json:"id"`
			Connected bool   `json:"connected"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatal(err)
	}
	if !view.Installed || len(view.Providers) < 6 {
		t.Fatalf("%s", raw)
	}

	secret := "sk-live-must-not-return"
	code, raw = e.do(t, "POST", "/api/opencode/providers/xai/connect", map[string]any{"key": secret})
	if code != http.StatusOK {
		t.Fatalf("connect: %d %s", code, raw)
	}
	if strings.Contains(string(raw), secret) {
		t.Fatalf("connect response leaked the key: %s", raw)
	}
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatal(err)
	}
	ok := false
	for _, p := range view.Providers {
		if p.ID == "xai" && p.Connected {
			ok = true
		}
	}
	if !ok {
		t.Fatalf("xai not connected: %s", raw)
	}
	imported, _ := os.ReadFile(filepath.Join(home, "imported.json"))
	if !strings.Contains(string(imported), secret) {
		t.Fatalf("import stdin: %s", imported)
	}

	code, raw = e.do(t, "GET", "/api/opencode/models", nil)
	if code != http.StatusOK || !strings.Contains(string(raw), "xai/grok-4") {
		t.Fatalf("models after connect: %d %s", code, raw)
	}

	code, raw = e.do(t, "POST", "/api/opencode/providers/xai/disconnect", map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("disconnect: %d %s", code, raw)
	}
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatal(err)
	}
	for _, p := range view.Providers {
		if p.ID == "xai" && p.Connected {
			t.Fatalf("xai still connected: %s", raw)
		}
	}
}

func TestOpenCodeProvidersNeedInstall(t *testing.T) {
	e := setup(t)
	e.srv.SetOpenCode(context.Background(), t.TempDir())
	e.srv.opencode.find = func(string) string { return "" }
	code, raw := e.do(t, "POST", "/api/opencode/providers/xai/connect", map[string]any{"key": "x"})
	if code != http.StatusBadRequest || !strings.Contains(string(raw), "Install OpenCode") {
		t.Fatalf("%d %s", code, raw)
	}
}
