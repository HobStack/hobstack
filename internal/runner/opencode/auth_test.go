package opencode

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseAuthList(t *testing.T) {
	empty, err := ParseAuthList("No authenticated integrations\n")
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty: %v %v", empty, err)
	}
	got, err := ParseAuthList(`[{"id":"xai","name":"xAI","connections":[{"type":"credential","id":"cred_1","label":"API key","method":"key"}]}]`)
	if err != nil || len(got) != 1 || got[0].ID != "xai" || got[0].Connections[0].ID != "cred_1" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestConnectImportKeepsKeyOffArgv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "opencode")
	log := filepath.Join(dir, "argv.log")
	stdin := filepath.Join(dir, "stdin.log")
	script := `#!/bin/sh
echo "$@" >> "` + log + `"
if [ "$1" = auth ] && [ "$2" = list ]; then echo '[]'; exit 0; fi
if [ "$1" = auth ] && [ "$2" = import ]; then cat > "` + stdin + `"; echo Imported 1 credential; exit 0; fi
if [ "$1" = auth ] && [ "$2" = logout ]; then exit 0; fi
exit 1
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	secret := "sk-secret-must-not-appear-on-argv"
	if err := Connect(context.Background(), bin, dir, "xai", ConnectInput{Key: secret}); err != nil {
		t.Fatal(err)
	}
	argv, _ := os.ReadFile(log)
	if strings.Contains(string(argv), secret) {
		t.Fatalf("secret appeared on argv: %s", argv)
	}
	body, _ := os.ReadFile(stdin)
	if !strings.Contains(string(body), secret) || !strings.Contains(string(body), `"integrationID":"xai"`) {
		t.Fatalf("stdin import: %s", body)
	}
	if !strings.Contains(string(argv), "auth import --standalone") {
		t.Fatalf("import argv: %s", argv)
	}
}

func TestConnectCustomWritesConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "opencode")
	script := `#!/bin/sh
if [ "$1" = auth ] && [ "$2" = list ]; then echo '[]'; exit 0; fi
if [ "$1" = auth ] && [ "$2" = import ]; then cat >/dev/null; exit 0; fi
if [ "$1" = auth ] && [ "$2" = logout ]; then exit 0; fi
exit 1
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	err := Connect(context.Background(), bin, dir, "custom", ConnectInput{
		ID: "acme", Name: "Acme", BaseURL: "https://llm.acme.example/v1", Model: "qwen3-coder", Key: "k",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(ConfigPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"acme"`) || !strings.Contains(string(raw), "https://llm.acme.example/v1") {
		t.Fatalf("config: %s", raw)
	}
	if strings.Contains(string(raw), `"k"`) {
		t.Fatal("API key must not be written into the OpenCode config")
	}
	st := Status(dir, nil)
	found := false
	for _, p := range st {
		if p.ID == "acme" && p.Connected && p.BaseURL == "https://llm.acme.example/v1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("status: %+v", st)
	}
}

func TestConnectRejectsEmptyKey(t *testing.T) {
	err := Connect(context.Background(), "opencode", t.TempDir(), "openai", ConnectInput{})
	if err == nil || !strings.Contains(err.Error(), "API key") {
		t.Fatalf("%v", err)
	}
}

func TestStatusMasksSecrets(t *testing.T) {
	list := []Integration{{ID: "openai", Name: "OpenAI", Connections: []Connection{{ID: "cred_1", Label: "API key", Method: "key"}}}}
	st := Status(t.TempDir(), list)
	raw := ""
	for _, p := range st {
		raw += p.ID + p.Label + p.Method
		if p.ID == "openai" && !p.Connected {
			t.Fatal("openai should be connected")
		}
	}
	if strings.Contains(raw, "sk-") {
		t.Fatal(raw)
	}
}
