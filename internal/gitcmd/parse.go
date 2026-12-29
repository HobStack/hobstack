// Package gitcmd reads git commands out of a shell command line (what an agent's Bash call runs):
// which git subcommands run, in which folder, and where a push goes. Pure logic, no git calls.
package gitcmd

import (
	"path/filepath"
	"strings"
	"unicode"

	"hobstack/internal/winpath"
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
	cmds, _ := simpleCommands(command)
	for _, words := range cmds {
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
	p = winpath.Native(p) // cd /c/repo in Git Bash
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

// simpleCommands splits a command line into simple commands (on unquoted && || ; | &, ( ) and new lines)
// and each one into words, with quotes and backslashes removed. Redirections (> >> < 2> &> 2>&1 ...) and their
// targets are dropped, the words { and } of a group too, and a heredoc's body (<<EOF ... EOF) is skipped.
// nested: the command lines inside "$(...)" and backticks (an unquoted $(...) is already split at its parentheses).
func simpleCommands(s string) (cmds [][]string, nested []string) {
	var words []string
	var cur strings.Builder
	inWord := false
	dropNext := false      // the next word is a redirection's target
	var heredocs []heredoc // delimiters waiting for the end of the line
	endWord := func() {
		if inWord {
			w := cur.String()
			cur.Reset()
			inWord = false
			switch {
			case dropNext:
				dropNext = false
			case w == "{" || w == "}":
			default:
				words = append(words, w)
			}
		}
	}
	endCmd := func() {
		endWord()
		dropNext = false
		if len(words) > 0 {
			cmds = append(cmds, words)
		}
		words = nil
	}
	rs := []rune(s)
	// redirect: at rs[i] ('>' or '<'), with the word so far an fd number (2>) or empty: consume the operator and
	// mark its target (unless it is >&N / >&-) to be dropped. Returns the last index used.
	redirect := func(i int) int {
		if inWord && isDigits(cur.String()) {
			cur.Reset()
			inWord = false
		} else {
			endWord()
		}
		op := rs[i]
		if op == '<' && i+1 < len(rs) && rs[i+1] == '<' { // heredoc / here-string
			i++
			if i+1 < len(rs) && rs[i+1] == '<' { // <<< word: a here-string
				dropNext = true
				return i + 1
			}
			strip := false
			if i+1 < len(rs) && rs[i+1] == '-' {
				strip = true
				i++
			}
			j := i + 1
			for j < len(rs) && (rs[j] == ' ' || rs[j] == '\t') {
				j++
			}
			var d strings.Builder
			for ; j < len(rs) && !strings.ContainsRune(" \t\n;|&<>()", rs[j]); j++ {
				if rs[j] != '\'' && rs[j] != '"' && rs[j] != '\\' {
					d.WriteRune(rs[j])
				}
			}
			if d.Len() > 0 {
				heredocs = append(heredocs, heredoc{d.String(), strip})
			}
			return j - 1
		}
		if i+1 < len(rs) && (rs[i+1] == '>' || rs[i+1] == '|') { // >> or >|
			i++
		}
		if i+1 < len(rs) && rs[i+1] == '&' { // >&N, >&-
			i += 2
			for i < len(rs) && (unicode.IsDigit(rs[i]) || rs[i] == '-') {
				i++
			}
			return i - 1
		}
		dropNext = true
		return i
	}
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
				} else if in, end, ok := substitution(rs, i); ok {
					nested = append(nested, in)
					cur.WriteString(string(rs[i:end]))
					i = end
				}
				cur.WriteRune(rs[i])
			}
		case r == '`':
			inWord = true
			if in, end, ok := substitution(rs, i); ok {
				nested = append(nested, in)
				cur.WriteString(string(rs[i:end]))
				i = end
			}
			cur.WriteRune(rs[i])
		case r == '\\':
			if i+1 < len(rs) {
				i++
				if rs[i] == '\n' {
					continue // a line continuation
				}
				inWord = true
				cur.WriteRune(rs[i])
			}
		case r == '>' || r == '<':
			i = redirect(i)
		case r == '&' && i+1 < len(rs) && rs[i+1] == '>': // &> file, &>> file
			endWord()
			i++
			if i+1 < len(rs) && rs[i+1] == '>' {
				i++
			}
			dropNext = true
		case r == '\n':
			endCmd()
			// the heredocs opened on this line: skip their bodies
			for _, h := range heredocs {
				for i+1 < len(rs) {
					end := i + 1
					for end < len(rs) && rs[end] != '\n' {
						end++
					}
					line := string(rs[i+1 : end])
					i = end
					if h.strip {
						line = strings.TrimLeft(line, "\t")
					}
					if line == h.delim {
						break
					}
				}
			}
			heredocs = nil
		case r == ';' || r == '|' || r == '&' || r == '(' || r == ')':
			endCmd()
		case r == ' ' || r == '\t' || r == '\r':
			endWord()
		default:
			inWord = true
			cur.WriteRune(r)
		}
	}
	endCmd()
	return cmds, nested
}

// Commands returns the simple commands of a Bash command line as words, those inside "$(...)" and backticks too.
func Commands(command string) [][]string {
	cmds, nested := simpleCommands(command)
	for _, n := range nested {
		cmds = append(cmds, Commands(n)...)
	}
	return cmds
}

// substitution: at rs[i] a $( or a backtick: the command line inside it and the index of its closing character.
func substitution(rs []rune, i int) (inside string, end int, ok bool) {
	if rs[i] == '`' {
		for j := i + 1; j < len(rs); j++ {
			if rs[j] == '\\' {
				j++
			} else if rs[j] == '`' {
				return string(rs[i+1 : j]), j, true
			}
		}
		return "", 0, false
	}
	if rs[i] != '$' || i+1 >= len(rs) || rs[i+1] != '(' {
		return "", 0, false
	}
	depth := 0
	for j := i + 1; j < len(rs); j++ {
		switch rs[j] {
		case '\\':
			j++
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return string(rs[i+2 : j]), j, true
			}
		}
	}
	return "", 0, false
}

type heredoc struct {
	delim string
	strip bool // <<- : leading tabs are removed
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}
