package opencode

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFindInOfficialBin(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	home := t.TempDir()
	if got := Find(home); got != "" && !strings.HasPrefix(got, "/opt/homebrew") && !strings.HasPrefix(got, "/usr/local") {
		t.Fatalf("empty home: %q", got)
	}
	bin := filepath.Join(LocalBin(home), exeName())
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := Find(home); got != bin {
		t.Fatalf("Find = %q, want %q", got, bin)
	}
}

func TestUnixCandidatesIncludeOfficialBin(t *testing.T) {
	home := filepath.Join("Users", "me")
	got := unixCandidates(home)
	want := filepath.Join(home, ".opencode", "bin", "opencode")
	if got[0] != want {
		t.Fatalf("first candidate %q, want %q", got[0], want)
	}
}

func TestWindowsCandidatesCoverUserLocalPaths(t *testing.T) {
	home := filepath.Join("C:", "Users", "me")
	appdata := filepath.Join(home, "AppData", "Roaming")
	local := filepath.Join(home, "AppData", "Local")
	got := windowsCandidates(home, appdata, local)
	need := []string{
		filepath.Join(home, ".opencode", "bin", "opencode.exe"),
		filepath.Join(local, "opencode", "opencode.exe"),
		filepath.Join(local, "opencode", "bin", "opencode.exe"),
		filepath.Join(appdata, "npm", "opencode.cmd"),
		filepath.Join(appdata, "npm", "opencode.exe"),
	}
	have := map[string]bool{}
	for _, c := range got {
		have[c] = true
	}
	for _, n := range need {
		if !have[n] {
			t.Errorf("missing Windows candidate %q in %v", n, got)
		}
	}
}

func TestFindWindowsNpmShim(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows PATH and APPDATA")
	}
	t.Setenv("PATH", t.TempDir())
	home := t.TempDir()
	appdata := t.TempDir()
	t.Setenv("APPDATA", appdata)
	t.Setenv("LOCALAPPDATA", t.TempDir())
	shim := filepath.Join(appdata, "npm", "opencode.cmd")
	if err := os.MkdirAll(filepath.Dir(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shim, []byte("@echo off\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := Find(home); got != shim {
		t.Fatalf("Find = %q, want npm shim %q", got, shim)
	}
}

func TestFindLocalAppData(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows LOCALAPPDATA")
	}
	t.Setenv("PATH", t.TempDir())
	home := t.TempDir()
	local := t.TempDir()
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("LOCALAPPDATA", local)
	bin := filepath.Join(local, "opencode", "bin", "opencode.exe")
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := Find(home); got != bin {
		t.Fatalf("Find = %q, want %q", got, bin)
	}
}
