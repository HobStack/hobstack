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

// Find looks for opencode: PATH, then the usual install places. "" = not installed.
func Find(home string) string {
	if p, err := exec.LookPath("opencode"); err == nil {
		return p
	}
	candidates := []string{
		filepath.Join(home, ".opencode", "bin", exeName()),
		filepath.Join(home, ".local", "bin", exeName()),
	}
	if runtime.GOOS == "windows" {
		if appdata := os.Getenv("APPDATA"); appdata != "" {
			candidates = append(candidates, filepath.Join(appdata, "npm", "opencode.cmd"))
		}
	} else {
		candidates = append(candidates,
			"/opt/homebrew/bin/opencode",
			"/usr/local/bin/opencode",
			filepath.Join(home, ".npm-global", "bin", "opencode"),
		)
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return ""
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

var errNoBin = errString("OpenCode (opencode) is not installed")

type errString string

func (e errString) Error() string { return string(e) }

type checkError struct {
	msg string
	err error
}

func (e *checkError) Error() string { return e.msg }
func (e *checkError) Unwrap() error { return e.err }
