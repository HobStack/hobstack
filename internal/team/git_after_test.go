package team

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"hobstack/internal/store"
)

func gitT(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

// gitClone: a bare remote and a clone on main with one pushed commit.
func gitClone(t *testing.T) (repo, bare string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	bare, repo = filepath.Join(root, "remote.git"), filepath.Join(root, "repo")
	gitT(t, root, "init", "-q", "--bare", "-b", "main", bare)
	os.MkdirAll(repo, 0o755)
	gitT(t, repo, "init", "-q", "-b", "main")
	gitT(t, repo, "commit", "-q", "--allow-empty", "-m", "one")
	gitT(t, repo, "remote", "add", "origin", bare)
	gitT(t, repo, "push", "-q", "-u", "origin", "main")
	return repo, bare
}

func waitGits(t *testing.T, s *sink, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(s.gitEvents()) < n && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := len(s.gitEvents()); got != n {
		t.Fatalf("git events = %d, want %d: %+v", got, n, s.gitEvents())
	}
}

func TestWatchGitEndToEnd(t *testing.T) {
	f := setup(t)
	s := &sink{}
	f.tm.SetHooks(s)
	repo, _ := gitClone(t)
	p := f.p
	for _, ev := range []string{store.HookGitAfterCommit, store.HookGitAfterPush} {
		h := store.Hook{ProjectID: p.ID, Name: ev, Event: ev, Action: store.HookActionCommand, Text: "true", Enabled: true}
		if err := f.st.CreateHook(&h); err != nil {
			t.Fatal(err)
		}
	}
	onBash, stop := f.tm.watchGit(p.ID, 77, repo, 5)
	if onBash == nil {
		t.Fatal("no watcher with After rules")
	}
	defer stop()
	gitT(t, repo, "commit", "-q", "--allow-empty", "-m", "two")
	onBash()
	waitGits(t, s, 1)
	ev := s.gitEvents()[0]
	if ev.Event != store.HookGitAfterCommit || ev.Branch != "main" || ev.TaskID != 77 || ev.FolderID != 5 || ev.Commits != 1 || ev.Folder != repo {
		t.Fatalf("commit event %+v", ev)
	}
	gitT(t, repo, "push", "-q")
	onBash()
	waitGits(t, s, 2)
	if ev := s.gitEvents()[1]; ev.Event != store.HookGitAfterPush || ev.Branch != "main" || ev.Remote != "origin" {
		t.Fatalf("push event %+v", ev)
	}
	onBash() // nothing changed
	time.Sleep(100 * time.Millisecond)
	waitGits(t, s, 2)
}

func TestWatchGitPausesWhileHookRuns(t *testing.T) {
	f := setup(t)
	s := &sink{gitBusy: map[string]bool{}}
	f.tm.SetHooks(s)
	repo, _ := gitClone(t)
	h := store.Hook{ProjectID: f.p.ID, Name: "c", Event: store.HookGitAfterCommit, Action: store.HookActionCommand, Text: "true", Enabled: true}
	f.st.CreateHook(&h)
	onBash, stop := f.tm.watchGit(f.p.ID, 1, repo, 0)
	defer stop()
	time.Sleep(100 * time.Millisecond) // the baseline is read
	s.gitMu.Lock()
	s.gitBusy[repo] = true
	s.gitMu.Unlock()
	gitT(t, repo, "commit", "-q", "--allow-empty", "-m", "by the hook")
	onBash()
	time.Sleep(100 * time.Millisecond)
	s.gitMu.Lock()
	s.gitBusy[repo] = false
	s.gitMu.Unlock()
	onBash() // re-reads the baseline: the hook's commit is not reported
	time.Sleep(100 * time.Millisecond)
	if n := len(s.gitEvents()); n != 0 {
		t.Fatalf("events %+v", s.gitEvents())
	}
	gitT(t, repo, "commit", "-q", "--allow-empty", "-m", "by the agent")
	onBash()
	waitGits(t, s, 1)
}

func TestWatchGitNoRules(t *testing.T) {
	f := setup(t)
	f.tm.SetHooks(&sink{})
	if onBash, _ := f.tm.watchGit(f.p.ID, 1, t.TempDir(), 0); onBash != nil {
		t.Fatal("a watcher without After rules")
	}
}
