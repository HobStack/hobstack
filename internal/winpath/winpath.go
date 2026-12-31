// Package winpath reads the paths that commands and tools write on Windows the way Git Bash does (/c/Users/x).
package winpath

import (
	"path/filepath"
	"runtime"
	"strings"
)

// Native: on Windows, /c/Users/x is C:\Users\x and any other path is returned as it is; elsewhere nothing changes.
func Native(p string) string {
	if runtime.GOOS == "windows" {
		return fromBash(p)
	}
	return p
}

func fromBash(p string) string {
	if len(p) < 2 || p[0] != '/' || !letter(p[1]) || len(p) > 2 && p[2] != '/' {
		return p
	}
	return filepath.FromSlash(strings.ToUpper(p[1:2]) + ":/" + strings.TrimPrefix(p[2:], "/"))
}

func letter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }
