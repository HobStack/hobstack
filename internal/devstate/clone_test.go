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
	if err := Clone(context.Background(), filepath.Join(src, "missing"), filepath.Join(home, "app"), func(string) {}); err == nil || !strings.Contains(err.Error(), "no repository") {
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

func TestCloneErrorHidesPassword(t *testing.T) {
	err := cloneError([]string{"Cloning into 'x'...", "fatal: Authentication failed for 'https://me:secret@github.com/o/r/'"}, errors.New("exit 128"))
	if strings.Contains(err.Error(), "secret") || !strings.Contains(err.Error(), "no access") {
		t.Error(err)
	}
	err = cloneError([]string{"ssh: connect to host h port 22: Connection refused", "fatal: Could not read from remote repository."}, errors.New("exit 128"))
	if !strings.Contains(err.Error(), "cannot be reached") {
		t.Error(err)
	}
}
