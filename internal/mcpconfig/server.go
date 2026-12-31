// Package mcpconfig reads the MCP servers from the user's Claude configurations into something Library can install:
// a local command or a remote URL, only with the variable names, never their values.
package mcpconfig

import (
	"regexp"
	"slices"
	"strings"
)

// The reasons shown in the UI when a server cannot be installed.
const (
	ReasonNeedsHeaders = "Needs headers; not supported yet"
	ReasonEnvNames     = "Uses environment variable names HobStack can't store"
	ReasonCredential   = "Has a credential in its arguments or URL; move it to env in your Claude config, then install"
)

// EnvVar is an environment variable (or a header) of a server; only the name and metadata, never the value.
type EnvVar struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required"`
	Secret      bool   `json:"secret"`
	// Stored: the variable becomes a Secret of the Library item (the value is asked for and saved per project).
	Stored bool `json:"stored"`
}

// Copy of the rule from library.ValidSecretName (internal/library/validate.go): the variable names become
// Secrets of the Library item, so they must pass the same validation. Copied so we do not tie
// the package to library (and store); keep them in sync.
var envNameRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)

var reservedEnv = []string{"PATH", "HOME", "SHELL", "LD_PRELOAD", "LD_LIBRARY_PATH", "BASH_ENV", "ENV", "IFS", "PS4"}

func validEnvName(n string) bool {
	return envNameRe.MatchString(n) && !slices.Contains(reservedEnv, n) && !strings.HasPrefix(n, "DYLD_")
}

func validEnvNames(env []EnvVar) bool {
	for _, v := range env {
		if !validEnvName(v.Name) {
			return false
		}
	}
	return true
}

var notNameChar = regexp.MustCompile(`[^a-z0-9-]+`)
var dashes = regexp.MustCompile(`-{2,}`)

// SuggestName makes a Library name from the server name: the segment after the last "/",
// lowercase, anything other than [a-z0-9-] becomes "-", no "-" at the ends, max 40.
// Library names must start with a letter, so we prefix "mcp-" when it starts with a digit.
func SuggestName(name string) string {
	n := strings.ToLower(name[strings.LastIndex(name, "/")+1:])
	n = notNameChar.ReplaceAllString(n, "-")
	n = dashes.ReplaceAllString(n, "-")
	n = strings.Trim(n, "-")
	if n == "" {
		return "mcp"
	}
	if n[0] >= '0' && n[0] <= '9' {
		n = "mcp-" + n
	}
	if len(n) > 40 {
		n = strings.TrimRight(n[:40], "-")
	}
	// Library names have at least 2 characters, and "team" is the app's MCP server
	if len(n) < 2 {
		n = "mcp-" + n
	}
	if n == "team" {
		n = "team-mcp"
	}
	return n
}
