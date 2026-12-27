package web

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestOpenCodeModelsAPI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	e := setup(t)
	home := t.TempDir()
	bin := filepath.Join(home, "opencode")
	script := "#!/bin/sh\nif [ \"$1\" = models ]; then echo opencode/big-pickle; echo xai/grok-4; echo openai/gpt-6.1-sol; exit 0; fi\necho v2\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	e.srv.SetOpenCode(context.Background(), home)
	e.srv.runs.SetOpenCode(bin)

	start := time.Now()
	code, raw := e.do(t, "GET", "/api/info", nil)
	if code != http.StatusOK {
		t.Fatalf("/api/info: %d %s", code, raw)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("/api/info blocked on models: %s", time.Since(start))
	}

	code, raw = e.do(t, "GET", "/api/opencode/models", nil)
	if code != http.StatusOK {
		t.Fatalf("models: %d %s", code, raw)
	}
	var view struct {
		Models []struct {
			ID       string `json:"id"`
			Provider string `json:"provider"`
		} `json:"models"`
		Groups []struct {
			Provider string   `json:"provider"`
			Models   []string `json:"models"`
		} `json:"groups"`
		Cached bool `json:"cached"`
	}
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Models) != 3 || view.Models[0].ID != "opencode/big-pickle" || view.Cached {
		t.Fatalf("first list: %s", raw)
	}
	if len(view.Groups) != 3 || view.Groups[1].Provider != "xai" {
		t.Fatalf("groups: %s", raw)
	}

	code, raw = e.do(t, "GET", "/api/opencode/models", nil)
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatal(err)
	}
	if !view.Cached {
		t.Fatalf("second list should be cached: %s", raw)
	}

	code, raw = e.do(t, "GET", "/api/opencode/models?refresh=1", nil)
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatal(err)
	}
	if view.Cached {
		t.Fatalf("refresh should skip cache: %s", raw)
	}

	code, raw = e.do(t, "GET", "/api/info", nil)
	var info struct {
		OpenCodeModels []struct {
			ID string `json:"id"`
		} `json:"opencodeModels"`
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		t.Fatal(err)
	}
	if len(info.OpenCodeModels) != 3 {
		t.Fatalf("/api/info peek: %s", raw)
	}
}

func TestOpenCodeModelsUnavailable(t *testing.T) {
	e := setup(t)
	code, _ := e.do(t, "GET", "/api/opencode/models", nil)
	if code != http.StatusServiceUnavailable {
		t.Fatalf("without SetOpenCode: %d", code)
	}
}

func TestOpenCodeModelsNotInstalled(t *testing.T) {
	e := setup(t)
	e.srv.SetOpenCode(context.Background(), t.TempDir())
	e.srv.opencode.find = func(string) string { return "" }
	code, raw := e.do(t, "GET", "/api/opencode/models", nil)
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, raw)
	}
	var view struct {
		Models []any `json:"models"`
	}
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Models) != 0 {
		t.Fatalf("expected empty: %s", raw)
	}
}
