package runner_test

import (
	"os"
	"path/filepath"
	"testing"

	"hobstack/internal/runner"
	"hobstack/internal/runner/claude"
)

// A claude that cannot start leaves no run log behind (it used to leave an empty one per attempt).
func TestFailedStartLeavesNoLog(t *testing.T) {
	dir := t.TempDir()
	m := runner.NewManager(filepath.Join(dir, "no-such-claude"), dir)
	claude.Attach(m)
	if _, err := m.Start(runner.Request{ID: "rx", Key: "agent-x", Dir: dir, Prompt: "x"}, func(runner.Outcome) {}); err == nil {
		t.Fatal("start should fail")
	}
	if _, err := os.Stat(filepath.Join(dir, "rx.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("run log left behind: %v", err)
	}
}

func TestRemoveEmptyLogs(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "empty.jsonl"), nil, 0o644)
	os.WriteFile(filepath.Join(dir, "full.jsonl"), []byte("{}\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "other.txt"), nil, 0o644)
	if n := runner.RemoveEmptyLogs(dir); n != 1 {
		t.Fatalf("removed %d, want 1", n)
	}
	for name, want := range map[string]bool{"empty.jsonl": false, "full.jsonl": true, "other.txt": true} {
		if _, err := os.Stat(filepath.Join(dir, name)); (err == nil) != want {
			t.Errorf("%s exists = %v, want %v", name, err == nil, want)
		}
	}
	if runner.RemoveEmptyLogs(filepath.Join(dir, "missing")) != 0 {
		t.Error("a missing folder removes nothing")
	}
}
