package devstate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// MaxWorktrees caps the list the panel shows.
const MaxWorktrees = 30

// Worktree is one checkout of the repository: the main one or one made with git worktree add.
type Worktree struct {
	Path     string    `json:"path"`
	Branch   string    `json:"branch"` // the short hash when Detached
	Detached bool      `json:"detached"`
	Main     bool      `json:"main"`
	Current  bool      `json:"current"` // the folder is in this one
	Missing  bool      `json:"missing"` // its folder is gone, git still lists it
	Changed  int       `json:"changed"`
	When     time.Time `json:"when"` // its last commit
}

// listWorktrees: what git knows of the repository's worktrees, the main one first; nothing is read in them.
func listWorktrees(ctx context.Context, dir string) ([]Worktree, error) {
	out, err := git(ctx, dir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var list []Worktree
	for _, block := range strings.Split(out, "\n\n") {
		var w Worktree
		bare := false
		for _, line := range strings.Split(block, "\n") {
			key, val, _ := strings.Cut(strings.TrimRight(line, "\r"), " ")
			switch key {
			case "worktree":
				w.Path = filepath.Clean(val)
			case "HEAD":
				w.Branch = val[:min(7, len(val))]
			case "branch":
				w.Branch = strings.TrimPrefix(val, "refs/heads/")
			case "detached":
				w.Detached = true
			case "bare":
				bare = true
			}
		}
		if w.Path == "" || bare {
			continue
		}
		_, err := os.Stat(w.Path)
		w.Missing = err != nil
		w.Main = len(list) == 0
		list = append(list, w)
	}
	return list, nil
}

// Worktrees lists the repository's worktrees with their changed files and last commit.
func Worktrees(ctx context.Context, dir string) ([]Worktree, error) {
	list, err := listWorktrees(ctx, dir)
	if err != nil {
		return nil, err
	}
	list = list[:min(MaxWorktrees, len(list))]
	top := Toplevel(dir)
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4) // a status reads the whole folder: a few at a time
	for i := range list {
		w := &list[i]
		w.Current = samePath(w.Path, top)
		if w.Missing {
			continue
		}
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			if out, err := git(ctx, w.Path, "status", "--porcelain"); err == nil && out != "" {
				w.Changed = strings.Count(out, "\n") + 1
			}
			if out, err := git(ctx, w.Path, "log", "-1", "--format=%cI"); err == nil {
				w.When, _ = time.Parse(time.RFC3339, out)
			}
		})
	}
	wg.Wait()
	return list, nil
}
