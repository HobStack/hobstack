package devstate

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// CloneTimeout: big repositories take long; the user can cancel at any time.
const CloneTimeout = time.Hour

var (
	shortRepo    = regexp.MustCompile(`^[A-Za-z0-9][\w.-]*/[\w.-]+$`)                 // owner/repo = GitHub
	webRepo      = regexp.MustCompile(`^(?:https?|ssh|git)://[^\s/]+/\S+$`)           // https://host/owner/repo
	scpRepo      = regexp.MustCompile(`^[A-Za-z0-9_][\w.-]*@[A-Za-z0-9][\w.-]*:\S+$`) // git@host:owner/repo
	plainCommand = regexp.MustCompile(`^[\w@:/.~+ -]*$`)
	urlUser      = regexp.MustCompile(`://[^/@\s]+@`)
)

// RepoURL: the address git gets for what the user typed (owner/repo is GitHub's) and the name of its folder.
// Only network addresses: no local paths and none of git's helper transports (ext::), which run commands.
func RepoURL(typed string) (url, name string, err error) {
	url = strings.TrimRight(strings.TrimSpace(typed), "/")
	switch {
	case url == "":
		return "", "", errors.New("write the repository's address")
	case shortRepo.MatchString(url):
		url = "https://github.com/" + url
	case !webRepo.MatchString(url) && !scpRepo.MatchString(url):
		return "", "", errors.New("this is not a git address; it looks like https://github.com/owner/repo or git@github.com:owner/repo.git")
	}
	name = strings.TrimSuffix(url[strings.LastIndexAny(url, "/:")+1:], ".git")
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `\?#%*"<>|`) {
		return "", "", errors.New("the address does not end in a repository's name")
	}
	return url, name, nil
}

// Clone brings the repository at repo into dst, which must be missing or empty. It works in a folder of its own next to dst,
// so what is at dst is never touched by a clone that fails or is cancelled. progress gets git's own lines ("Receiving objects: 45%").
func Clone(ctx context.Context, repo, dst string, progress func(string)) error {
	if entries, err := os.ReadDir(dst); err == nil && len(entries) > 0 {
		return fmt.Errorf("%s already has files in it; choose another place", dst)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("cannot use %s: %w", dst, err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("cannot create %s: %w", filepath.Dir(dst), err)
	}
	b := make([]byte, 4)
	rand.Read(b)
	part := dst + ".cloning-" + hex.EncodeToString(b)
	defer os.RemoveAll(part) // gone already after the rename

	ctx, cancel := context.WithTimeout(ctx, CloneTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "clone", "--progress", "--", repo, part)
	cmd.Dir = filepath.Dir(dst)
	cmd.Env = gitEnv("GIT_ALLOW_PROTOCOL=https:http:ssh:git" + testProtocol)
	bounded(cmd)
	pr, pw, err := os.Pipe()
	if err != nil {
		return err
	}
	defer pr.Close()
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		pw.Close()
		if errors.Is(err, exec.ErrNotFound) {
			return errors.New("git is not installed on this computer")
		}
		return err
	}
	pw.Close()
	read := make(chan []string)
	go func() {
		var said []string // what is not progress, for the error
		sc := bufio.NewScanner(pr)
		sc.Split(crLines)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			if strings.Contains(line, "%") {
				progress(line)
			} else if said = append(said, line); len(said) > 50 {
				said = said[1:]
			}
		}
		read <- said
	}()
	err = cmd.Wait()
	var said []string
	select {
	case said = <-read:
	case <-time.After(pipeGrace): // a child of git still holds the pipe
		pr.Close()
		said = <-read
	}
	if ctx.Err() == context.DeadlineExceeded {
		return errors.New("the clone took too long")
	} else if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		computer, _ := os.Hostname()
		if computer = strings.TrimSuffix(computer, ".local"); computer == "" {
			computer = "this computer"
		}
		return cloneError(computer, repo, said, err)
	}
	if err := os.Remove(dst); err != nil && !errors.Is(err, os.ErrNotExist) { // an empty folder; Remove refuses any other
		return fmt.Errorf("%s already has files in it; choose another place", dst)
	}
	return os.Rename(part, dst)
}

// testProtocol lets the tests clone from a local folder.
var testProtocol = ""

// crLines splits at \n and at \r: git rewrites its progress line with \r.
func crLines(data []byte, atEOF bool) (int, []byte, error) {
	for i, c := range data {
		if c == '\n' || c == '\r' {
			return i + 1, data[:i], nil
		}
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// CloneError: why git refused, in words the user can act on. No field ever holds a password from the address.
type CloneError struct {
	Msg     string
	Command string // to run once in a terminal on that computer; "" = none helps
	Git     string // git's own line
}

func (e *CloneError) Error() string { return e.Msg }

// cloneError reads what git said. computer = this machine's name: the page may be open on another one.
func cloneError(computer, repo string, said []string, err error) *CloneError {
	all := strings.ToLower(strings.Join(said, "\n"))
	line := ""
	for _, l := range said {
		if rest, ok := strings.CutPrefix(l, "fatal: "); ok && line == "" {
			line = rest
		}
	}
	if line == "" {
		if line = lastLine(strings.Join(said, "\n")); line == "" {
			line = err.Error()
		}
	}
	has := func(parts ...string) bool {
		return slices.ContainsFunc(parts, func(p string) bool { return strings.Contains(all, p) })
	}
	user, host, port := repoHost(repo)
	e := &CloneError{Git: urlUser.ReplaceAllString(line, "://")}
	switch {
	case has("could not resolve host", "unable to connect", "failed to connect", "could not connect", "couldn't connect", "connection refused", "timed out"):
		e.Msg = fmt.Sprintf("%s can't reach %s. Check the address and the internet connection.", computer, host)
	case has("host key verification failed"):
		e.Msg = fmt.Sprintf("%s has never connected to %s over SSH. Run this once in a terminal on %s and answer yes, then try again. Or use the https:// address.", computer, host, computer)
		if e.Command = "ssh -T "; port != "" {
			e.Command += "-p " + port + " "
		}
		e.Command += user + "@" + host
	case has("(publickey", "permission denied"):
		e.Msg = fmt.Sprintf("%s has no SSH key that %s accepts for this repository. Add its key to your account there, or use the https:// address.", computer, host)
	case has("could not read username", "could not read password", "authentication failed", "terminal prompts disabled", "interactivity has been disabled", "terminal prompts have been disabled"):
		e.Msg = fmt.Sprintf("Git on %s is not signed in to %s, and this repository is private (or the address is wrong). Run this once in a terminal on %s, sign in when it asks, then try again.", computer, host, computer)
		e.Command = "git ls-remote " + urlUser.ReplaceAllString(repo, "://")
	case has("not found", "does not exist", "could not read from remote", "access denied"):
		e.Msg = fmt.Sprintf("Git on %s can't see a repository at this address. Check the address; if it is private, the account git uses there needs access to it.", computer)
	default:
		e.Msg = "Git could not clone the repository."
	}
	if !plainCommand.MatchString(e.Command) {
		e.Command = "" // the address could do something else in a terminal
	}
	return e
}

// repoHost: the user, server and port of an address RepoURL let through (user "git" when it names none).
func repoHost(repo string) (user, host, port string) {
	user, host = "git", repo
	if u, err := url.Parse(repo); err == nil && u.Host != "" {
		if u.User != nil && u.User.Username() != "" {
			user = u.User.Username()
		}
		return user, u.Hostname(), u.Port()
	}
	if name, rest, ok := strings.Cut(repo, "@"); ok {
		user, host = name, rest
	}
	host, _, _ = strings.Cut(host, ":")
	return user, host, ""
}
