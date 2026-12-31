package runner

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRemoveOldLogs(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	for name, days := range map[string]int{"old.jsonl": 31, "recent.jsonl": 29, "old.txt": 90} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("12345"), 0o644); err != nil {
			t.Fatal(err)
		}
		at := now.AddDate(0, 0, -days)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	if n, size := RemoveOldLogs(dir, now.AddDate(0, 0, -30)); n != 1 || size != 5 {
		t.Errorf("removed %d, %d bytes", n, size)
	}
	for name, want := range map[string]bool{"old.jsonl": false, "recent.jsonl": true, "old.txt": true} {
		if _, err := os.Stat(filepath.Join(dir, name)); (err == nil) != want {
			t.Errorf("%s: %v", name, err)
		}
	}
	if n, _ := RemoveOldLogs(filepath.Join(dir, "missing"), now); n != 0 {
		t.Error("a missing folder")
	}
}
