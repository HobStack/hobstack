package devstate

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestWorktrees(t *testing.T) {
	ctx := context.Background()
	gitUser(t, "[user]\nname = Ana\nemail = a@x\n")
	dir := t.TempDir()
	if err := StartRepo(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if n := ReadGit(ctx, dir).Worktrees; n != 0 {
		t.Errorf("%d other worktrees", n)
	}
	root := t.TempDir()
	login, gone := filepath.Join(root, "log in"), filepath.Join(root, "gone")
	for _, args := range [][]string{{"worktree", "add", "-q", "-b", "feat/login", login}, {"worktree", "add", "-q", "--detach", gone}} {
		if _, err := git(ctx, dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	os.RemoveAll(gone)
	os.WriteFile(filepath.Join(login, "a.txt"), []byte("a"), 0o644)
	os.WriteFile(filepath.Join(login, "b.txt"), []byte("b"), 0o644)
	if n := ReadGit(ctx, dir).Worktrees; n != 1 { // the gone one does not count
		t.Errorf("%d other worktrees", n)
	}
	list, err := Worktrees(ctx, dir)
	if err != nil || len(list) != 3 {
		t.Fatalf("%+v %v", list, err)
	}
	if m := list[0]; !m.Main || !m.Current || m.Branch != "main" || m.Changed != 0 || m.When.IsZero() {
		t.Errorf("main: %+v", m)
	}
	byGone := map[bool]Worktree{list[1].Missing: list[1], list[2].Missing: list[2]}
	if w := byGone[false]; w.Main || w.Current || w.Branch != "feat/login" || w.Changed != 2 || filepath.Base(w.Path) != "log in" {
		t.Errorf("login: %+v", w)
	}
	if w := byGone[true]; !w.Detached || len(w.Branch) != 7 {
		t.Errorf("gone: %+v", w)
	}
	if list, _ := Worktrees(ctx, login); len(list) != 3 || list[0].Current {
		t.Errorf("seen from the other one: %+v", list)
	}
}
