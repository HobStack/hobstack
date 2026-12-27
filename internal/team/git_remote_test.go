package team

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"hobstack/internal/devstate"
	"hobstack/internal/store"
)

// remoteFixture: a project whose first folder is a clone of a bare remote, with a git_remote_commits rule on main;
// other is a second clone that pushes.
func remoteFixture(t *testing.T) (f *fixture, s *sink, repo, other string) {
	t.Helper()
	f = setup(t)
	s = &sink{}
	f.tm.SetHooks(s)
	repo, bare := gitClone(t)
	other = filepath.Join(t.TempDir(), "other")
	gitT(t, filepath.Dir(other), "clone", "-q", bare, other)
	p, _ := f.st.GetProject(f.p.ID)
	p.Folders[0].Path = repo
	if err := f.st.UpdateProject(p); err != nil {
		t.Fatal(err)
	}
	f.p, _ = f.st.GetProject(f.p.ID)
	h := store.Hook{ProjectID: f.p.ID, Name: "pull", Event: store.HookGitRemoteCommits, Branch: "main", Action: store.HookActionCommand, Text: "true", Enabled: true}
	if err := f.st.CreateHook(&h); err != nil {
		t.Fatal(err)
	}
	return f, s, repo, other
}

func TestGitFetchedFirstTime(t *testing.T) {
	f, s, repo, _ := remoteFixture(t)
	f.tm.GitFetched(repo)
	if len(s.gitEvents()) != 0 {
		t.Fatalf("events on the first look: %+v", s.gitEvents())
	}
	if _, ok, _ := f.st.GitSeen(devstate.Toplevel(repo)); !ok {
		t.Fatal("not recorded")
	}
}

func TestGitFetchedEndToEnd(t *testing.T) {
	f, s, repo, other := remoteFixture(t)
	f.tm.GitFetched(repo)
	os.WriteFile(filepath.Join(other, "a.txt"), []byte("a"), 0o644)
	gitT(t, other, "add", "a.txt")
	gitT(t, other, "commit", "-q", "-m", "from elsewhere")
	gitT(t, other, "push", "-q")
	gitT(t, repo, "fetch", "-q")
	f.tm.GitFetched(repo)
	evs := s.gitEvents()
	if len(evs) != 1 || evs[0].Event != store.HookGitRemoteCommits || evs[0].Branch != "main" || evs[0].Commits != 1 ||
		evs[0].FolderID != f.p.Folders[0].ID || evs[0].TaskID != 0 {
		t.Fatalf("events %+v", evs)
	}
	f.tm.GitFetched(repo)
	if len(s.gitEvents()) != 1 {
		t.Fatalf("fired twice: %+v", s.gitEvents())
	}
	// our own push (commits we have locally) does not fire
	gitT(t, repo, "pull", "-q")
	gitT(t, repo, "commit", "-q", "--allow-empty", "-m", "ours")
	gitT(t, repo, "push", "-q")
	f.tm.GitFetched(repo)
	if len(s.gitEvents()) != 1 {
		t.Fatalf("own push fired: %+v", s.gitEvents())
	}
}

func TestCheckRemotesOnlyWithRules(t *testing.T) {
	f, _, repo, _ := remoteFixture(t)
	var fetches atomic.Int32
	f.tm.gitFetch = func(dir string) error { fetches.Add(1); return nil }
	f.tm.checkRemotes(time.Now())
	deadline := time.Now().Add(3 * time.Second)
	for fetches.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if fetches.Load() != 1 {
		t.Fatalf("fetches = %d", fetches.Load())
	}
	f.tm.checkRemotes(time.Now().Add(5 * time.Minute)) // not due yet
	time.Sleep(100 * time.Millisecond)
	if fetches.Load() != 1 {
		t.Fatalf("fetched again before 10 minutes: %d", fetches.Load())
	}
	// a project without a remote rule is never fetched
	hs, _ := f.st.ListHooks(f.p.ID)
	for _, h := range hs {
		f.st.DeleteHook(h.ID)
	}
	f.tm.checkRemotes(time.Now().Add(time.Hour))
	time.Sleep(100 * time.Millisecond)
	if fetches.Load() != 1 {
		t.Fatalf("fetched without rules: %d", fetches.Load())
	}
	_ = repo
}

// the team loop's remote step never waits for a comparison in progress
func TestCheckRemotesDoesNotWaitOnComparison(t *testing.T) {
	f, _, _, _ := remoteFixture(t)
	f.tm.gitFetch = func(dir string) error { return nil }
	f.tm.gitSeenMu.Lock() // a long comparison
	defer f.tm.gitSeenMu.Unlock()
	done := make(chan struct{})
	go func() { f.tm.checkRemotes(time.Now()); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("checkRemotes waited for gitSeenMu")
	}
}

// a rule limited to one folder fetches only that folder
func TestCheckRemotesOnlyRuleFolders(t *testing.T) {
	f, _, repo, _ := remoteFixture(t)
	second, _ := gitClone(t)
	p, _ := f.st.GetProject(f.p.ID)
	p.Folders = append(p.Folders, store.Folder{Name: "second", Path: second})
	if err := f.st.UpdateProject(p); err != nil {
		t.Fatal(err)
	}
	f.p, _ = f.st.GetProject(f.p.ID)
	hs, _ := f.st.ListHooks(f.p.ID)
	h := hs[0]
	h.FolderID = &f.p.Folders[1].ID
	if err := f.st.UpdateHook(&h); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var dirs []string
	f.tm.gitFetch = func(dir string) error { mu.Lock(); dirs = append(dirs, dir); mu.Unlock(); return nil }
	f.tm.checkRemotes(time.Now())
	time.Sleep(300 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(dirs) != 1 || !devstate.SameCheckout(dirs[0], second) || devstate.SameCheckout(dirs[0], repo) {
		t.Fatalf("fetched %v", dirs)
	}
}
