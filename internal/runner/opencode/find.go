package opencode

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func exeName() string {
	if runtime.GOOS == "windows" {
		return "opencode.exe"
	}
	return "opencode"
}

// LocalBin: where the official installer puts opencode (~/.opencode/bin).
func LocalBin(home string) string { return filepath.Join(home, ".opencode", "bin") }

// Candidates lists the install places Find checks after PATH. Tests use it to lock the Windows paths.
func Candidates(home string) []string {
	if runtime.GOOS == "windows" {
		return windowsCandidates(home, os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA"))
	}
	return unixCandidates(home)
}

func unixCandidates(home string) []string {
	return []string{
		filepath.Join(LocalBin(home), "opencode"),
		filepath.Join(home, ".local", "bin", "opencode"),
		"/opt/homebrew/bin/opencode",
		"/usr/local/bin/opencode",
		filepath.Join(home, ".npm-global", "bin", "opencode"),
	}
}

// windowsCandidates: the official script (~/.opencode/bin), npm global, and the user-local folders
// Windows installers use. HobStack looks here so a fresh install is found without restarting the terminal.
func windowsCandidates(home, appdata, localAppData string) []string {
	out := []string{
		filepath.Join(home, ".opencode", "bin", "opencode.exe"),
		filepath.Join(home, ".opencode", "bin", "opencode.cmd"),
		filepath.Join(home, ".local", "bin", "opencode.exe"),
		filepath.Join(home, ".local", "bin", "opencode.cmd"),
	}
	if localAppData != "" {
		out = append(out,
			filepath.Join(localAppData, "opencode", "opencode.exe"),
			filepath.Join(localAppData, "opencode", "bin", "opencode.exe"),
			filepath.Join(localAppData, "Programs", "opencode", "opencode.exe"),
		)
	}
	if appdata != "" {
		out = append(out,
			filepath.Join(appdata, "npm", "opencode.cmd"),
			filepath.Join(appdata, "npm", "opencode.exe"),
			filepath.Join(appdata, "npm", "opencode"),
			filepath.Join(appdata, "npm", "node_modules", "@opencode", "cli", "bin", "opencode.exe"),
			filepath.Join(appdata, "npm", "node_modules", "opencode-ai", "bin", "opencode.exe"),
		)
	}
	return out
}

// Find looks for opencode: PATH, then the usual install places. "" = not installed.
func Find(home string) string {
	for _, name := range lookNames() {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	for _, c := range Candidates(home) {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return ""
}

func lookNames() []string {
	if runtime.GOOS == "windows" {
		return []string{"opencode.exe", "opencode.cmd", "opencode"}
	}
	return []string{"opencode"}
}

// Check reports whether the binary runs (`opencode --version`).
func Check(ctx context.Context, bin string) error {
	if bin == "" {
		return errNoBin
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--version").CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return err
		}
		return &checkError{msg: msg, err: err}
	}
	return nil
}

// Version runs `opencode --version`.
func Version(ctx context.Context, bin string) (string, error) {
	if bin == "" {
		return "", errNoBin
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--version").CombinedOutput()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

var errNoBin = errString("OpenCode (opencode) is not installed")

type errString string

func (e errString) Error() string { return string(e) }

type checkError struct {
	msg string
	err error
}

func (e *checkError) Error() string { return e.msg }
func (e *checkError) Unwrap() error { return e.err }
