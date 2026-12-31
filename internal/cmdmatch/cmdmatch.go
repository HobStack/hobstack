// Package cmdmatch says whether a command rule ("rm -rf", "git push --force") covers what a Bash command line does,
// however it is written: `rm -fr x`, `git -C dir push -f`, `docker compose -f a.yml down --volumes`, `bash -c "..."`.
// Pure logic. It is a safety net: a command hidden in a script is not seen.
package cmdmatch

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"hobstack/internal/gitcmd"
	"hobstack/internal/winpath"
)

// Cmd is one simple command of a command line, in one form: the program without its path, the global options of git and
// docker compose removed, `sail artisan` as `php artisan`.
type Cmd struct {
	words     []string
	container bool // runs inside a container (docker exec): only the artisan rules look at it
	// a recursive rm whose targets can all be made again (rebuilt or temporary)
	disposable bool
}

// Words: the program and its arguments, in that form.
func (c Cmd) Words() []string { return c.words }

// Split returns the simple commands of a command line, with the ones run by a wrapper (env, xargs, bash -c, sudo, find
// -exec, docker exec...) as well. roots: the project's folders, for judging what an rm deletes.
func Split(command string, roots []string) []Cmd {
	s := splitter{roots: roots, vars: map[string]string{"TMPDIR": "/tmp"}, subshell: strings.Contains(command, "(")}
	s.line(command, false, 0)
	return s.out
}

type splitter struct {
	roots    []string
	vars     map[string]string // the variables set earlier in the line
	dir      string            // where a `cd` went; "" = where the agent works, inside the project
	subshell bool              // a cd may have been undone by a closing parenthesis
	out      []Cmd
}

func (s *splitter) line(command string, container bool, depth int) {
	if depth > 4 {
		return
	}
	cmds := gitcmd.Commands(command)
	for i, words := range cmds {
		if len(words) == 1 {
			if name, value, ok := assignment(words[0]); ok {
				// D=$(mktemp -d): the parentheses made two commands of it
				if strings.HasPrefix(value, "$(mktemp") || value == "$" && i+1 < len(cmds) && cmds[i+1][0] == "mktemp" {
					value = "/tmp/mktemp"
				}
				s.vars[name] = s.expand(value)
				continue
			}
		}
		s.simple(words, container, depth)
	}
}

// prefixes: words that stand before a command and change nothing about it.
var prefixes = []string{"command", "builtin", "exec", "nohup", "time", "then", "do", "else", "elif", "if", "while", "until", "!"}

// simple records a command and what it runs, if it is a wrapper.
func (s *splitter) simple(words []string, container bool, depth int) {
	for len(words) > 0 {
		if _, _, ok := assignment(words[0]); !ok && !slices.Contains(prefixes, words[0]) {
			break
		}
		words = words[1:]
	}
	if len(words) == 0 || depth > 8 {
		return
	}
	name, args := program(words[0]), words[1:]
	inner := func(w []string, inContainer bool) { s.simple(w, container || inContainer, depth+1) }
	switch name {
	case "cd":
		if len(args) > 0 {
			s.dir = s.join(args[len(args)-1])
		}
		return
	case "export":
		for _, a := range args {
			if n, v, ok := assignment(a); ok {
				s.vars[n] = s.expand(v)
			}
		}
		return
	case "env":
		inner(skipOptions(args, "-u", "--unset", "-C", "--chdir"), false)
		return
	case "nice":
		inner(skipOptions(args, "-n", "--adjustment"), false)
		return
	case "timeout", "gtimeout":
		if rest := skipOptions(args, "-k", "--kill-after", "-s", "--signal"); len(rest) > 1 {
			inner(rest[1:], false) // after the duration
		}
		return
	case "xargs":
		inner(skipOptions(args, "-n", "-P", "-I", "-L", "-d", "-s", "-E", "-a", "-J", "-R"), false)
		return
	case "sudo", "doas":
		inner(skipOptions(args, "-u", "-g", "-h", "-p", "-U", "-C"), false)
	case "eval":
		s.line(strings.Join(args, " "), container, depth+1)
		return
	case "bash", "sh", "zsh", "dash", "fish":
		for i, a := range args {
			if shortFlag(a, 'c') && i+1 < len(args) {
				s.line(args[i+1], container, depth+1)
				return
			}
			if !strings.HasPrefix(a, "-") {
				break
			}
		}
	case "find":
		s.findExec(args, container, depth)
	}
	words = canon(append([]string{name}, args...))
	c := Cmd{words: words, container: container}
	if words[0] == "rm" {
		c.disposable = s.allDisposable(words[1:])
	}
	s.out = append(s.out, c)
	if rest, ok := containerCommand(words); ok {
		inner(rest, true)
	}
}

// findExec: find ... -exec CMD {} ; with {} read as the -name it looks for.
func (s *splitter) findExec(args []string, container bool, depth int) {
	found := "{}"
	for i, a := range args {
		if a == "-name" && i+1 < len(args) {
			found = args[i+1]
		}
		if a != "-exec" && a != "-execdir" {
			continue
		}
		var cmd []string
		for _, w := range args[i+1:] {
			if w == ";" || w == "+" {
				break
			}
			cmd = append(cmd, strings.ReplaceAll(w, "{}", found))
		}
		s.simple(cmd, container, depth+1)
	}
}

// containerCommand: the command that docker exec / docker compose exec | run runs in a container.
func containerCommand(w []string) ([]string, bool) {
	valued := []string{"-e", "--env", "--env-file", "-u", "--user", "-w", "--workdir", "--detach-keys", "--index", "-v", "--volume", "--name", "--entrypoint", "-p", "--publish"}
	var rest []string
	switch {
	case len(w) > 2 && w[0] == "docker" && w[1] == "exec":
		rest = skipOptions(w[2:], valued...)
	case len(w) > 3 && w[0] == "docker" && w[1] == "compose" && (w[2] == "exec" || w[2] == "run"):
		rest = skipOptions(w[3:], valued...)
	}
	if len(rest) < 2 {
		return nil, false
	}
	return rest[1:], true // after the container's name
}

// program: the program's name without its path.
func program(w string) string {
	if i := strings.LastIndexAny(w, `/\`); i >= 0 {
		w = w[i+1:]
	}
	return strings.TrimSuffix(w, ".exe")
}

var phpName = regexp.MustCompile(`^php[0-9.]*$`)

// canon: one form for the same command.
func canon(w []string) []string {
	switch {
	case w[0] == "git":
		return append([]string{"git"}, skipOptions(w[1:], "-C", "-c", "--git-dir", "--work-tree", "--namespace", "--exec-path", "--config-env")...)
	case w[0] == "docker-compose":
		return append([]string{"docker", "compose"}, composeArgs(w[1:])...)
	case w[0] == "docker":
		rest := skipOptions(w[1:], "-c", "--context", "-H", "--host", "-l", "--log-level", "--config")
		if len(rest) > 0 && rest[0] == "compose" {
			rest = append([]string{"compose"}, composeArgs(rest[1:])...)
		}
		return append([]string{"docker"}, rest...)
	case w[0] == "artisan":
		return append([]string{"php", "artisan"}, w[1:]...)
	case w[0] == "sail" && len(w) > 1 && (w[1] == "artisan" || w[1] == "art"):
		return append([]string{"php", "artisan"}, w[2:]...)
	case phpName.MatchString(w[0]):
		if rest := skipOptions(w[1:], "-d", "-c"); len(rest) > 0 && program(rest[0]) == "artisan" {
			return append([]string{"php", "artisan"}, rest[1:]...)
		}
	}
	return w
}

func composeArgs(w []string) []string {
	return skipOptions(w, "-f", "--file", "-p", "--project-name", "--profile", "--env-file", "--project-directory", "--ansi", "--progress", "--parallel")
}

// skipOptions drops the options at the start; valued: the ones whose value is the next word.
func skipOptions(w []string, valued ...string) []string {
	for len(w) > 0 && strings.HasPrefix(w[0], "-") && w[0] != "-" {
		if w[0] == "--" {
			return w[1:]
		}
		if slices.Contains(valued, w[0]) && len(w) > 1 {
			w = w[1:]
		}
		w = w[1:]
	}
	for len(w) > 0 { // env's NAME=value
		if _, _, ok := assignment(w[0]); !ok {
			break
		}
		w = w[1:]
	}
	return w
}

var assignRe = regexp.MustCompile(`(?s)^([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)

func assignment(w string) (name, value string, ok bool) {
	m := assignRe.FindStringSubmatch(w)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// Matches says whether the rule covers the command. strict (a Block rule): without the exceptions, which let through
// what cannot lose anything: an rm of files that can be made again, a local rsync, git clean --dry-run, migrate:fresh
// on the testing environment.
func (c Cmd) Matches(rule string, strict bool) bool {
	r := canon(strings.Fields(rule))
	if len(r) == 0 || c.container && r[0] != "php" {
		return false
	}
	lead := 0
	for lead < len(r) && !strings.HasPrefix(r[lead], "-") {
		lead++
	}
	if len(c.words) < lead || !slices.Equal(c.words[:lead], r[:lead]) {
		return false
	}
	args := c.words[lead:]
	switch {
	case r[0] == "rm" && recursive(r[1:]):
		return recursive(args) && (strict || !c.disposable)
	case r[0] == "git" && lead == 2 && r[1] == "push" && forced(r[2:]):
		return forced(args)
	}
	for _, f := range r[lead:] {
		if !hasFlag(args, f) {
			return false
		}
	}
	if strict {
		return true
	}
	switch {
	case r[0] == "rsync":
		return slices.ContainsFunc(args, remotePath)
	case r[0] == "git" && lead == 2 && r[1] == "clean":
		return !hasFlag(args, "-n") && !hasFlag(args, "--dry-run")
	case r[0] == "php" && lead == 3 && (strings.HasPrefix(r[2], "migrate:") || r[2] == "db:wipe"):
		for i, a := range args {
			if a == "--env=testing" || a == "--env" && i+1 < len(args) && args[i+1] == "testing" {
				return false
			}
		}
	}
	return true
}

// HasExceptions: Matches lets some commands of this rule through, so a plain prefix would refuse too much.
func HasExceptions(rule string) bool {
	r := canon(strings.Fields(rule))
	return len(r) > 0 && (r[0] == "rm" || r[0] == "rsync" || r[0] == "php" ||
		r[0] == "git" && len(r) > 1 && r[1] == "clean")
}

// longForms: the long names of the short flags people write in rules.
var longForms = map[string][]string{"-v": {"--volumes"}, "--volumes": {"-v"}, "-f": {"--force"}, "--force": {"-f"}}

// hasFlag: the flag is among the arguments, alone, in a cluster (-fdx has -d) or in its other form.
func hasFlag(args []string, flag string) bool {
	forms := append([]string{flag}, longForms[flag]...)
	for _, a := range args {
		if a == "--" {
			return false
		}
		for _, f := range forms {
			if a == f || strings.HasPrefix(f, "--") && strings.HasPrefix(a, f+"=") {
				return true
			}
			if len(f) > 1 && f[1] != '-' && strings.HasPrefix(f, "-") && !slices.ContainsFunc([]rune(f[1:]), func(r rune) bool { return !shortFlag(a, r) }) {
				return true
			}
		}
	}
	return false
}

var cluster = regexp.MustCompile(`^-[A-Za-z]+$`)

func shortFlag(arg string, letter rune) bool {
	return cluster.MatchString(arg) && strings.ContainsRune(arg[1:], letter)
}

func recursive(args []string) bool {
	if i := slices.Index(args, "--"); i >= 0 {
		args = args[:i]
	}
	return slices.ContainsFunc(args, func(a string) bool {
		return shortFlag(a, 'r') || shortFlag(a, 'R') || a == "--recursive"
	})
}

// forced: a git push that may rewrite the remote branch.
func forced(args []string) bool {
	return slices.ContainsFunc(args, func(a string) bool {
		return shortFlag(a, 'f') || a == "--force" || a == "--mirror" || strings.HasPrefix(a, "--force-with-lease") || strings.HasPrefix(a, "+")
	})
}

var remoteRe = regexp.MustCompile(`^([^/\\:]{2,}:|rsync://)`) // host:path; one letter before : is a Windows drive

func remotePath(a string) bool { return !strings.HasPrefix(a, "-") && remoteRe.MatchString(a) }

// rebuilt: folders made again by an install, a build or a test run, and the usual names for scratch files.
var rebuilt = []string{"node_modules", "dist", "build", "coverage", ".next", ".nuxt", ".output", ".svelte-kit", ".turbo", ".parcel-cache",
	".vite", ".cache", "__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache", ".phpunit.cache", "tmp", ".tmp", "scratch"}

var tempDirs = []string{"/tmp/", "/private/tmp/", "/var/folders/", "/private/var/folders/"}

func (s *splitter) allDisposable(args []string) bool {
	n, options := 0, true
	for _, a := range args {
		if options && a == "--" {
			options = false
			continue
		}
		if options && strings.HasPrefix(a, "-") {
			continue
		}
		n++
		if !s.disposable(a) {
			return false
		}
	}
	return n > 0
}

func (s *splitter) disposable(target string) bool {
	target = s.expand(target)
	if target == "" || strings.HasPrefix(target, "~") || hasParent(target) {
		return false
	}
	if s.subshell && s.dir != "" && !isAbs(target) && !rebuiltPath(target) {
		return false // the cd may be over: the path itself must say it
	}
	full := s.join(target)
	if !isAbs(full) {
		return !hasParent(full) && rebuiltPath(full)
	}
	for _, t := range tempDirs {
		if rest, ok := strings.CutPrefix(full, t); ok {
			return rest != "" && !strings.ContainsAny(rest[:1], "*?[$`/") // its own entry, not everything there
		}
	}
	for _, root := range s.roots {
		if rest, ok := strings.CutPrefix(full, strings.TrimSuffix(filepath.ToSlash(root), "/")+"/"); ok {
			return rebuiltPath(rest)
		}
	}
	return false
}

func rebuiltPath(rel string) bool {
	return slices.ContainsFunc(strings.Split(rel, "/"), func(c string) bool {
		return slices.Contains(rebuilt, c) || strings.HasPrefix(c, ".scratch") || strings.HasPrefix(c, "scratch-")
	})
}

func hasParent(p string) bool { return slices.Contains(strings.Split(p, "/"), "..") }

func isAbs(p string) bool { return strings.HasPrefix(p, "/") || filepath.IsAbs(p) }

// join: p from where the last cd went, with / on every system.
func (s *splitter) join(p string) string {
	p = filepath.ToSlash(winpath.Native(s.expand(p)))
	if isAbs(p) || strings.HasPrefix(p, "~") || strings.HasPrefix(p, "$") {
		return p
	}
	return path.Join(s.dir, p)
}

var varRe = regexp.MustCompile(`\$(?:([A-Za-z_][A-Za-z0-9_]*)|\{([A-Za-z_][A-Za-z0-9_]*)(?::\?[^}]*)?\})`)

// expand puts in the variables set earlier in the line; an unknown one stays as it is written.
func (s *splitter) expand(p string) string {
	return varRe.ReplaceAllStringFunc(p, func(m string) string {
		g := varRe.FindStringSubmatch(m)
		if v, ok := s.vars[g[1]+g[2]]; ok {
			return v
		}
		return m
	})
}
