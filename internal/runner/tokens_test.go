package runner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLogTokens(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "r.jsonl")
	os.WriteFile(path, []byte(`{"type":"system"}`+"\n"+`{"type":"result","usage":{"input_tokens":1,"output_tokens":2}}`+"\n"), 0o644)
	if n, ok := LogTokens(path); !ok || n != 3 {
		t.Fatalf("%d %v", n, ok)
	}
	os.WriteFile(path, []byte(`{"type":"assistant"}`+"\n"), 0o644)
	if _, ok := LogTokens(path); ok {
		t.Fatal("log without a result")
	}
	if _, ok := LogTokens(filepath.Join(dir, "missing.jsonl")); ok {
		t.Fatal("log missing")
	}
}
