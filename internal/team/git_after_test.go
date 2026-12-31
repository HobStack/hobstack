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
	time.Sleep(500 * time.Millisecond) // the baseline is read first, also on a busy computer
	gitT(t, repo, "commit", "-q", "--allow-empty", "-m", "two")
	onBash("git commit -m two")
	waitGits(t, s, 1)
	ev := s.gitEvents()[0]
	if ev.Event != store.HookGitAfterCommit || ev.Branch != "main" || ev.TaskID != 77 || ev.FolderID != 5 || ev.Commits != 1 || ev.Folder != repo {
		t.Fatalf("commit event %+v", ev)
	}
	gitT(t, repo, "push", "-q")
	onBash("git push")
	waitGits(t, s, 2)
	if ev := s.gitEvents()[1]; ev.Event != store.HookGitAfterPush || ev.Branch != "main" || ev.Remote != "origin" {
		t.Fatalf("push event %+v", ev)
	}
	onBash("ls") // nothing changed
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
	onBash("git push")
	time.Sleep(100 * time.Millisecond)
	s.gitMu.Lock()
	s.gitBusy[repo] = false
	s.gitMu.Unlock()
	onBash("ls") // re-reads the baseline: the hook's commit is not reported
	time.Sleep(600 * time.Millisecond) // the watcher sees the hook end (it looks every gitHookPoll)
	if n := len(s.gitEvents()); n != 0 {
		t.Fatalf("events %+v", s.gitEvents())
	}
	gitT(t, repo, "commit", "-q", "--allow-empty", "-m", "by the agent")
	onBash("git push")
	waitGits(t, s, 1)
}

func TestWatchGitNoRules(t *testing.T) {
	f := setup(t)
	f.tm.SetHooks(&sink{})
	if onBash, _ := f.tm.watchGit(f.p.ID, 1, t.TempDir(), 0); onBash != nil {
		t.Fatal("a watcher without After rules")
	}
}

// afterRules: a project with After commit / After push rules and a watched clone (a second clone pushes)
func afterRules(t *testing.T, events ...string) (*fixture, *sink, string, string) {
	t.Helper()
	f := setup(t)
	s := &sink{gitBusy: map[string]bool{}}
	f.tm.SetHooks(s)
	repo, bare := gitClone(t)
	other := filepath.Join(t.TempDir(), "other")
	gitT(t, filepath.Dir(other), "clone", "-q", bare, other)
	p, _ := f.st.GetProject(f.p.ID)
	p.Folders[0].Path = repo
	if err := f.st.UpdateProject(p); err != nil {
		t.Fatal(err)
	}
	f.p, _ = f.st.GetProject(f.p.ID)
	if len(events) == 0 {
		events = []string{store.HookGitAfterCommit, store.HookGitAfterPush}
	}
	for _, ev := range events {
		h := store.Hook{ProjectID: f.p.ID, Name: ev, Event: ev, Action: store.HookActionCommand, Text: "true", Enabled: true}
		if err := f.st.CreateHook(&h); err != nil {
			t.Fatal(err)
		}
	}
	return f, s, repo, other
}

func settle() { time.Sleep(150 * time.Millisecond) }

// a pull brings commits onto the branch and moves origin/main: neither a commit nor a push of the agent
func TestWatchGitPullIsNotCommit(t *testing.T) {
	f, s, repo, other := afterRules(t)
	onBash, stop := f.tm.watchGit(f.p.ID, 1, repo, 0)
	defer stop()
	settle()
	gitT(t, other, "commit", "-q", "--allow-empty", "-m", "elsewhere")
	gitT(t, other, "push", "-q")
	gitT(t, repo, "pull", "-q", "--ff-only")
	onBash("git pull --ff-only")
	settle()
	if evs := s.gitEvents(); len(evs) != 0 {
		t.Fatalf("pull fired %+v", evs)
	}
}

// switching to a branch that is ahead is not a commit
func TestWatchGitCheckoutIsNotCommit(t *testing.T) {
	f, s, repo, _ := afterRules(t)
	gitT(t, repo, "switch", "-q", "-c", "feat")
	gitT(t, repo, "commit", "-q", "--allow-empty", "-m", "feat work")
	gitT(t, repo, "switch", "-q", "main")
	onBash, stop := f.tm.watchGit(f.p.ID, 1, repo, 0)
	defer stop()
	settle()
	gitT(t, repo, "switch", "-q", "feat")
	onBash("git switch feat")
	settle()
	gitT(t, repo, "switch", "-q", "main")
	gitT(t, repo, "merge", "-q", "--ff-only", "feat")
	onBash("git merge --ff-only feat")
	settle()
	if evs := s.gitEvents(); len(evs) != 0 {
		t.Fatalf("checkout / merge fired %+v", evs)
	}
}

// when the folder's After command ends, the baseline is read again at once: the agent's next commit fires
// even when no Bash call came after the hook ended
func TestWatchGitRereadsWhenHookEnds(t *testing.T) {
	f, s, repo, _ := afterRules(t, store.HookGitAfterCommit)
	onBash, stop := f.tm.watchGit(f.p.ID, 1, repo, 0)
	defer stop()
	settle()
	s.gitMu.Lock()
	s.gitBusy[repo] = true
	s.gitMu.Unlock()
	gitT(t, repo, "commit", "-q", "--allow-empty", "-m", "by the hook")
	onBash("ls") // lands while the hook runs
	settle()
	s.gitMu.Lock()
	s.gitBusy[repo] = false
	s.gitMu.Unlock()
	time.Sleep(time.Second) // the watcher notices the end by itself
	gitT(t, repo, "commit", "-q", "--allow-empty", "-m", "by the agent")
	onBash("git commit -m x")
	waitGits(t, s, 1)
	if ev := s.gitEvents()[0]; ev.Commits != 1 {
		t.Fatalf("%+v", ev)
	}
}

// two runs in one folder: a commit fires once
func TestWatchGitTwoRunsOneFolder(t *testing.T) {
	f, s, repo, _ := afterRules(t, store.HookGitAfterCommit)
	a, stopA := f.tm.watchGit(f.p.ID, 1, repo, 0)
	defer stopA()
	b, stopB := f.tm.watchGit(f.p.ID, 2, repo, 0)
	defer stopB()
	settle()
	gitT(t, repo, "commit", "-q", "--allow-empty", "-m", "by A")
	a("git commit -m x")
	settle()
	b("ls")
	settle()
	waitGits(t, s, 1)
	if ev := s.gitEvents()[0]; ev.TaskID != 1 {
		t.Fatalf("%+v", ev)
	}
}

// a push of only a tag moves no branch, yet the New version check runs right away
func TestWatchGitTagPush(t *testing.T) {
	f, s, repo, _ := afterRules(t, store.HookGitNewVersion)
	f.tm.checkTags(f.p.ID, repo) // the first look records
	onBash, stop := f.tm.watchGit(f.p.ID, 1, repo, 0)
	defer stop()
	settle()
	gitT(t, repo, "tag", "v2.0.0")
	gitT(t, repo, "push", "-q", "origin", "v2.0.0")
	onBash("git push origin v2.0.0 2>&1")
	waitGits(t, s, 1)
	if ev := s.gitEvents()[0]; ev.Event != store.HookGitNewVersion || ev.Branch != "v2.0.0" {
		t.Fatalf("%+v", ev)
	}
}
