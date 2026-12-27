// Package gitcmd reads git commands out of a shell command line (what an agent's Bash call runs):
// which git subcommands run, in which folder, and where a push goes. Pure logic, no git calls.
package gitcmd

import (
	"path/filepath"
	"strings"
)

// Invocation is one git command found in a command line.
type Invocation struct {
	Sub  string   // the subcommand: "commit", "push", ...
	Dir  string   // the folder git runs in (cwd, changed by an earlier `cd` and by -C)
	Args []string // the arguments after the subcommand, unquoted
}

// Parse returns every git invocation in a Bash command line run in cwd. It is a best effort reader
// of the common shapes (chains with && || ; | &, quotes, VAR=value prefixes, cd, git -C); a git call
// hidden in a script, a function or $(...) is not seen.
func Parse(command, cwd string) []Invocation {
	var out []Invocation
	dir := cwd
	for _, words := range simpleCommands(command) {
		// leading NAME=value assignments
		for len(words) > 0 && isAssignment(words[0]) {
			words = words[1:]
		}
		if len(words) == 0 {
			continue
		}
		switch {
		case words[0] == "cd":
			if len(words) > 1 {
				dir = join(dir, words[1])
			}
		case isGit(words[0]):
			if inv, ok := gitInvocation(words[1:], dir); ok {
				out = append(out, inv)
			}
		}
	}
	return out
}

// join: p relative to dir (an absolute p stays as it is)
func join(dir, p string) string {
	if filepath.IsAbs(p) || strings.HasPrefix(p, "/") {
		return filepath.Clean(p)
	}
	return filepath.Join(dir, p)
}

func isAssignment(w string) bool {
	i := strings.IndexByte(w, '=')
	if i <= 0 {
		return false
	}
	for j, r := range w[:i] {
		if !(r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || j > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func isGit(w string) bool {
	base := w
	if i := strings.LastIndexAny(w, `/\`); i >= 0 {
		base = w[i+1:]
	}
	return base == "git" || strings.EqualFold(base, "git.exe")
}

// gitInvocation reads git's global options, then the subcommand.
func gitInvocation(words []string, dir string) (Invocation, bool) {
	for i := 0; i < len(words); i++ {
		w := words[i]
		switch {
		case w == "-C":
			if i+1 < len(words) {
				dir = join(dir, words[i+1])
				i++
			}
		case w == "-c" || w == "--git-dir" || w == "--work-tree" || w == "--namespace" || w == "--exec-path" || w == "--config-env":
			i++ // the option's value
		case strings.HasPrefix(w, "-"):
			// --no-pager, -p, --bare, --git-dir=..., --work-tree=...: no separate value
		default:
			return Invocation{Sub: w, Dir: dir, Args: words[i+1:]}, true
		}
	}
	return Invocation{}, false
}

// simpleCommands splits a command line into simple commands (on unquoted && || ; | & and new lines)
// and each one into words, with quotes and backslashes removed.
func simpleCommands(s string) [][]string {
	var cmds [][]string
	var words []string
	var cur strings.Builder
	inWord := false
	endWord := func() {
		if inWord {
			words = append(words, cur.String())
			cur.Reset()
			inWord = false
		}
	}
	endCmd := func() {
		endWord()
		if len(words) > 0 {
			cmds = append(cmds, words)
		}
		words = nil
	}
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case r == '\'':
			inWord = true
			for i++; i < len(rs) && rs[i] != '\''; i++ {
				cur.WriteRune(rs[i])
			}
		case r == '"':
			inWord = true
			for i++; i < len(rs) && rs[i] != '"'; i++ {
				if rs[i] == '\\' && i+1 < len(rs) && strings.ContainsRune(`"\$`+"`", rs[i+1]) {
					i++
				}
				cur.WriteRune(rs[i])
			}
		case r == '\\':
			if i+1 < len(rs) {
				i++
				if rs[i] == '\n' {
					continue // a line continuation
				}
				inWord = true
				cur.WriteRune(rs[i])
			}
		case r == ';' || r == '|' || r == '&' || r == '\n':
			endCmd()
		case r == ' ' || r == '\t' || r == '\r':
			endWord()
		default:
			inWord = true
			cur.WriteRune(r)
		}
	}
	endCmd()
	return cmds
}
