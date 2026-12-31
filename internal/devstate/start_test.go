package devstate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// gitUser: the user's own git settings for a test, and nothing else.
func gitUser(t *testing.T, config string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "gitconfig")
	os.WriteFile(file, []byte(config), 0o644)
	t.Setenv("GIT_CONFIG_GLOBAL", file)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

func TestStartRepo(t *testing.T) {
	ctx := context.Background()
	who := "[user]\nname = Ana\nemail = a@x\n"
	for want, config := range map[string]string{"main": who + "[commit]\ngpgsign = true\n", "trunk": who + "[init]\ndefaultBranch = trunk\n"} {
		gitUser(t, config)
		dir := t.TempDir()
		if err := StartRepo(ctx, dir); err != nil {
			t.Fatal(err)
		}
		st := ReadGit(ctx, dir)
		if !st.Repo || st.Branch != want || st.Changed != 0 || st.HasRemote {
			t.Errorf("%s: %+v", want, st)
		}
		if out, err := git(ctx, dir, "log", "--format=%an %s"); err != nil || out != "Ana First commit" {
			t.Errorf("%q %v", out, err)
		}
		if err := StartRepo(ctx, dir); err != nil { // already one: left alone
			t.Error(err)
		}
		if n, _ := git(ctx, dir, "rev-list", "--count", "HEAD"); n != "1" {
			t.Errorf("%s commits", n)
		}
		sub := filepath.Join(dir, "sub")
		os.Mkdir(sub, 0o755)
		if err := StartRepo(ctx, sub); err != nil {
			t.Error(err)
		}
		if _, err := os.Stat(filepath.Join(sub, ".git")); err == nil {
			t.Error("a repository inside another one")
		}
	}
}

func TestStartRepoUnknownUser(t *testing.T) {
	gitUser(t, "[user]\nuseConfigOnly = true\n")
	dir := t.TempDir()
	if err := StartRepo(context.Background(), dir); err == nil {
		t.Fatal("no error")
	}
	if st := ReadGit(context.Background(), dir); !st.Repo || st.Changed != 1 {
		t.Errorf("%+v", st)
	}
}

func TestConnectError(t *testing.T) {
	for out, want := range map[string]string{
		" ! [rejected] main -> main (fetch first)\nerror: failed to push some refs":               "already has commits",
		"error: src refspec main does not match any":                                              "Nothing is committed",
		"fatal: unable to auto-detect email address (got 'a@b.(none)')":                           "does not know your name",
		"fatal: could not read Username for 'https://github.com': terminal prompts disabled":      "git ls-remote https://github.com/o/r",
		"remote: Repository not found.\nfatal: repository 'https://tok@github.com/o/r' not found": "can't see a repository",
		"fatal: something new": "could not push to this address",
	} {
		got := connectError("mac", "https://github.com/o/r", out, errors.New("exit status 1"))
		if !strings.Contains(got, want) || strings.Contains(got, "clone") || strings.Contains(got, "tok@") {
			t.Errorf("%q: %q", out, got)
		}
	}
}
