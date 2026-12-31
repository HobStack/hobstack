package web

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hobstack/internal/devstate"
)

// A project started in an empty folder is a repository; its first address gets everything, a wrong one leaves no trace.
func TestNewProjectConnectsToARemote(t *testing.T) {
	servers := t.TempDir()
	config := filepath.Join(t.TempDir(), "gitconfig")
	os.WriteFile(config, []byte("[user]\nname = Ana\nemail = a@x\n[url \"file://"+filepath.ToSlash(servers)+"/\"]\ninsteadOf = https://git.test/\n"), 0o644)
	gitIn(t, servers, "init", "-q", "--bare", "-b", "main", "o/new.git")
	full := gitRepo(t)
	gitIn(t, servers, "clone", "-q", "--bare", full, "o/full.git")
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	e := setup(t)
	e.srv.SetStartRepos(true)
	mine := t.TempDir()
	os.WriteFile(filepath.Join(mine, "a.txt"), []byte("a"), 0o644)
	e.createProject(t, mine)
	if _, err := os.Stat(filepath.Join(mine, ".git")); err == nil {
		t.Error("a folder with files was made a repository")
	}

	dir := t.TempDir()
	p := e.createProject(t, dir)
	if st := devstate.ReadGit(t.Context(), dir); !st.Repo || st.HasRemote || st.Branch != "main" || st.Changed != 0 {
		t.Fatalf("%+v", st)
	}
	os.WriteFile(filepath.Join(dir, "main.go"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, ".env"), []byte("KEY=1"), 0o644)
	connect := func(url string, commit bool) (int, actionResult) {
		return e.action(t, gitPath(p, "connect"), map[string]any{"url": url, "commit": commit})
	}
	if code, _ := connect("/etc", true); code != http.StatusBadRequest {
		t.Errorf("a local path: %d", code)
	}
	for url, want := range map[string]string{"https://git.test/o/none.git": "can't see a repository", "https://git.test/o/full.git": "already has commits"} {
		code, r := connect(url, false)
		if code != http.StatusOK || r.OK || !strings.Contains(r.Output, want) {
			t.Errorf("%s: %d %+v", url, code, r)
		}
		if got := gitIn(t, dir, "remote"); got != "" {
			t.Errorf("%s: the remote stayed: %q", url, got)
		}
	}
	if code, r := connect("https://git.test/o/new.git", true); code != http.StatusOK || !r.OK {
		t.Fatalf("%d %+v", code, r)
	}
	if got := gitIn(t, filepath.Join(servers, "o/new.git"), "ls-tree", "-r", "--name-only", "main"); got != ".gitignore\nmain.go" {
		t.Errorf("on the server: %q", got)
	}
	if st := devstate.ReadGit(t.Context(), dir); st.Upstream != "origin/main" || st.Ahead != 0 || st.Changed != 0 {
		t.Errorf("%+v", st)
	}
	if code, r := connect("https://git.test/o/new.git", true); code != http.StatusBadRequest || !strings.Contains(r.Error, "already has a remote") {
		t.Errorf("twice: %d %+v", code, r)
	}
}
