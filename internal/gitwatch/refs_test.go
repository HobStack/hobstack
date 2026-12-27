package gitwatch

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestAgentChangesCommit(t *testing.T) {
	old := Refs{Head: "a", Branch: "main"}
	cur := Refs{Head: "b", Branch: "main"}
	got := AgentChanges(old, cur, func(x, y string) bool { return x == "a" && y == "b" }, func(f, to string) int { return 1 })
	want := []Change{{Event: "git_after_commit", Branch: "main", From: "a", To: "b", Commits: 1}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestAgentChangesReset(t *testing.T) {
	got := AgentChanges(Refs{Head: "a", Branch: "main"}, Refs{Head: "c", Branch: "main"},
		func(x, y string) bool { return false }, func(f, to string) int { return 1 })
	if len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestAgentChangesPush(t *testing.T) {
	old := Refs{Head: "b", Branch: "main", Local: map[string]string{"main": "b"},
		Remote: map[string]string{"origin/main": "x", "origin/dev": "x", "origin/gone": "q"}}
	cur := Refs{Head: "b", Branch: "main", Local: map[string]string{"main": "b"},
		Remote: map[string]string{"origin/main": "b", "origin/dev": "z"}}
	got := AgentChanges(old, cur, func(x, y string) bool { return true }, func(f, to string) int { return 3 })
	want := []Change{{Event: "git_after_push", Branch: "main", Remote: "origin", From: "x", To: "b", Commits: 3}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestAgentChangesNewRemoteBranch(t *testing.T) {
	// a first push of a new branch: the remote ref did not exist before
	old := Refs{Head: "b", Branch: "dev", Local: map[string]string{"dev": "b"}, Remote: map[string]string{}}
	cur := Refs{Head: "b", Branch: "dev", Local: map[string]string{"dev": "b"}, Remote: map[string]string{"origin/dev": "b"}}
	got := AgentChanges(old, cur, func(x, y string) bool { return true }, func(f, to string) int { return 0 })
	if len(got) != 1 || got[0].Event != "git_after_push" || got[0].Branch != "dev" || got[0].From != "" {
		t.Fatalf("got %+v", got)
	}
}

func repoWithRemote(t *testing.T) (repo, bare string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	bare, repo = filepath.Join(root, "remote.git"), filepath.Join(root, "repo")
	git(t, root, "init", "-q", "--bare", bare)
	os.MkdirAll(repo, 0o755)
	git(t, repo, "init", "-q", "-b", "main")
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "one")
	git(t, repo, "remote", "add", "origin", bare)
	git(t, repo, "push", "-q", "-u", "origin", "main")
	return repo, bare
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return string(out)
}

func TestReadRefs(t *testing.T) {
	repo, _ := repoWithRemote(t)
	r, err := Read(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if r.Branch != "main" || r.Head == "" || r.Local["main"] != r.Head || r.Remote["origin/main"] != r.Head {
		t.Fatalf("refs %+v", r)
	}
	if _, ok := r.Remote["origin/HEAD"]; ok {
		t.Fatal("origin/HEAD kept")
	}
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "two")
	r2, _ := Read(context.Background(), repo)
	if !IsAncestor(repo, r.Head, r2.Head) || IsAncestor(repo, r2.Head, r.Head) || Count(repo, r.Head, r2.Head) != 1 {
		t.Fatal("ancestry helpers")
	}
}

func TestWatchNotARepo(t *testing.T) {
	if _, err := Read(context.Background(), t.TempDir()); err == nil {
		t.Fatal("no error outside a repo")
	}
}

// with the reflog: HEAD moved by a pull / checkout / merge is not a commit; a tracking ref moved by a fetch is not a push
func TestAgentChangesReflog(t *testing.T) {
	old := Refs{Head: "a", Branch: "main", Local: map[string]string{"main": "a"}, Remote: map[string]string{"origin/main": "a"}}
	cur := Refs{Head: "b", Branch: "main", Local: map[string]string{"main": "b"}, Remote: map[string]string{"origin/main": "b"}}
	yes := func(x, y string) bool { return true }
	one := func(f, to string) int { return 1 }
	pull := func(ref string) []Entry {
		if ref == "HEAD" {
			return []Entry{{"b", "pull --ff-only: Fast-forward"}, {"a", "commit: one"}}
		}
		return []Entry{{"b", "pull --ff-only: fast-forward"}, {"a", "update by push"}}
	}
	if got := AgentChangesLog(old, cur, yes, one, pull); len(got) != 0 {
		t.Fatalf("pull: %+v", got)
	}
	commitPush := func(ref string) []Entry {
		if ref == "HEAD" {
			return []Entry{{"b", "commit: two"}, {"a", "commit: one"}}
		}
		return []Entry{{"b", "update by push"}}
	}
	got := AgentChangesLog(old, cur, yes, one, commitPush)
	if len(got) != 2 || got[0].Event != EventAfterCommit || got[1].Event != EventAfterPush {
		t.Fatalf("commit + push: %+v", got)
	}
	// no reflog (logging off): the refs alone decide, as before
	if got := AgentChangesLog(old, cur, yes, one, func(string) []Entry { return nil }); len(got) != 2 {
		t.Fatalf("no reflog: %+v", got)
	}
}
