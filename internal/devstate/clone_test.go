package devstate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepoURL(t *testing.T) {
	for typed, want := range map[string][2]string{
		"owner/repo":                            {"https://github.com/owner/repo", "repo"},
		" https://github.com/owner/my.app.git ": {"https://github.com/owner/my.app.git", "my.app"},
		"https://gitlab.com/group/sub/app/":     {"https://gitlab.com/group/sub/app", "app"},
		"git@github.com:owner/repo.git":         {"git@github.com:owner/repo.git", "repo"},
		"git@host:repo.git":                     {"git@host:repo.git", "repo"},
		"ssh://git@host:2222/owner/repo":        {"ssh://git@host:2222/owner/repo", "repo"},
	} {
		if url, name, err := RepoURL(typed); err != nil || url != want[0] || name != want[1] {
			t.Errorf("%q: %q %q %v", typed, url, name, err)
		}
	}
	for _, bad := range []string{"", "repo", "/tmp/repo", "../a", "file:///tmp/repo", "ext::sh -c id", "--upload-pack=x/y", "-u/x", "https://host", "https://host/..", "git@-oProxyCommand=x:y", "https://h/a?b=c"} {
		if url, _, err := RepoURL(bad); err == nil {
			t.Errorf("%q was accepted as %q", bad, url)
		}
	}
}

func cloneFrom(t *testing.T) string {
	t.Helper()
	testProtocol = ":file"
	t.Cleanup(func() { testProtocol = "" })
	src := t.TempDir()
	run(t, src, "init", "-q")
	return src
}

func leftovers(t *testing.T, dir string) (names []string) {
	t.Helper()
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestClone(t *testing.T) {
	src := cloneFrom(t)
	write(t, src, "README.md", "hello")
	run(t, src, "add", ".")
	run(t, src, "commit", "-qm", "first")
	home := t.TempDir()
	dst := filepath.Join(home, "new", "app") // the parent is made too
	if err := Clone(context.Background(), src, dst, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "README.md")); string(b) != "hello" {
		t.Fatalf("README = %q", b)
	}
	if l := leftovers(t, filepath.Dir(dst)); len(l) != 1 {
		t.Errorf("left behind: %v", l)
	}
	// a folder with files stays as it is
	if err := Clone(context.Background(), src, dst, func(string) {}); err == nil || !strings.Contains(err.Error(), "already has files") {
		t.Errorf("over a full folder: %v", err)
	}
	// an empty one is used
	empty := filepath.Join(home, "empty")
	os.Mkdir(empty, 0o755)
	if err := Clone(context.Background(), src, empty, func(string) {}); err != nil {
		t.Error(err)
	}
}

func TestCloneFailsClean(t *testing.T) {
	src := cloneFrom(t)
	home := t.TempDir()
	if err := Clone(context.Background(), filepath.Join(src, "missing"), filepath.Join(home, "app"), func(string) {}); err == nil || !strings.Contains(err.Error(), "a repository at this address") {
		t.Errorf("missing repo: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Clone(ctx, src, filepath.Join(home, "app"), func(string) {}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
	if l := leftovers(t, home); len(l) != 0 {
		t.Errorf("left behind: %v", l)
	}
}

func TestCloneErrorSaysWhatToDo(t *testing.T) {
	exit := errors.New("exit 128")
	for _, c := range []struct {
		name, url string
		said      []string
		msg, cmd  string
	}{
		{"the credential manager may not ask (Windows)", "https://github.com/o/r", []string{"Cloning into 'x'...", "fatal: Cannot prompt because user interactivity has been disabled.",
			"fatal: could not read Username for 'https://github.com': terminal prompts disabled"}, "Git on PC is not signed in to github.com", "git ls-remote https://github.com/o/r"},
		{"a password in the address", "https://me:secret@github.com/o/r", []string{"fatal: Authentication failed for 'https://me:secret@github.com/o/r/'"}, "not signed in to github.com", "git ls-remote https://github.com/o/r"},
		{"an address that is not safe in a terminal", "https://github.com/o/$(id)/r", []string{"fatal: could not read Username"}, "not signed in to github.com", ""},
		{"no ssh key", "git@github.com:o/r.git", []string{"git@github.com: Permission denied (publickey).", "fatal: Could not read from remote repository."}, "no SSH key that github.com accepts", ""},
		{"a new ssh server", "git@host:o/r.git", []string{"Host key verification failed.", "fatal: Could not read from remote repository."}, "never connected to host over SSH", "ssh -T git@host"},
		{"a new ssh server with a port", "ssh://git@host:2222/o/r", []string{"Host key verification failed."}, "never connected to host over SSH", "ssh -T -p 2222 git@host"},
		{"no such repository", "https://github.com/o/r", []string{"remote: Repository not found.", "fatal: repository 'https://github.com/o/r/' not found"}, "can't see a repository at this address", ""},
		{"no network", "git@h:o/r", []string{"ssh: connect to host h port 22: Connection refused", "fatal: Could not read from remote repository."}, "PC can't reach h", ""},
		{"anything else", "https://h/o/r", []string{"fatal: the disk is full"}, "Git could not clone the repository", ""},
	} {
		e := cloneError("PC", c.url, c.said, exit)
		if !strings.Contains(e.Msg, c.msg) || e.Command != c.cmd || e.Git == "" {
			t.Errorf("%s: %+v", c.name, e)
		}
		if strings.Contains(e.Msg+e.Command+e.Git, "secret") {
			t.Errorf("%s: shows the password: %+v", c.name, e)
		}
	}
}
