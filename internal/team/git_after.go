package team

import (
	"context"
	"log"
	"sync"

	"hobstack/internal/devstate"
	"hobstack/internal/gitwatch"
	"hobstack/internal/hooks"
	"hobstack/internal/store"
)

// hasGitRules: the project has an enabled rule of one of the events.
func (t *Team) hasGitRules(projectID int64, events ...string) bool {
	rules, err := t.st.ListHooks(projectID)
	if err != nil {
		return false
	}
	for _, h := range rules {
		if !h.Enabled {
			continue
		}
		for _, e := range events {
			if h.Event == e {
				return true
			}
		}
	}
	return false
}

// watchGit follows an agent's run on a task for After commit / After push: onBash (the runner's Spec.OnBash)
// asks for a check after each Bash result, and the check compares the folder's refs with the last read.
// stop ends the watcher (the run's end). Both are nil when the project has no such rule.
// While an After command of the folder runs, the check waits; when it ends, the refs are read again without
// firing, so a commit made by the hook itself is never reported as the agent's.
func (t *Team) watchGit(projectID, taskID int64, dir string, folderID int64) (onBash, stop func()) {
	if t.hooks == nil || dir == "" || !t.hasGitRules(projectID, store.HookGitAfterCommit, store.HookGitAfterPush, store.HookGitNewVersion) {
		return nil, nil
	}
	kick := make(chan struct{}, 1)
	done := make(chan struct{})
	ctx := context.Background()
	go func() {
		base, err := gitwatch.Read(ctx, dir)
		if err != nil {
			log.Printf("project %d: git hooks: %s is not readable as a git repo: %v", projectID, dir, firstLine(err.Error(), 200))
			return
		}
		paused := false
		for {
			select {
			case <-kick:
			case <-done:
				// the run ended: one last check when its last Bash result asked for one
				select {
				case <-kick:
				default:
					return
				}
			}
			if t.hooks.GitAfterRunning(dir) {
				paused = true
				continue
			}
			cur, err := gitwatch.Read(ctx, dir)
			if err != nil {
				log.Printf("project %d: git hooks: reading %s: %v", projectID, dir, firstLine(err.Error(), 200))
				return
			}
			if paused { // the hook's own changes are not the agent's
				paused, base = false, cur
				continue
			}
			changes := gitwatch.AgentChanges(base, cur,
				func(a, b string) bool { return gitwatch.IsAncestor(dir, a, b) },
				func(from, to string) int { return gitwatch.Count(dir, from, to) })
			base = cur
			pushed := false
			for _, c := range changes {
				pushed = pushed || c.Event == gitwatch.EventAfterPush
				t.hooks.Git(hooks.GitEvent{ProjectID: projectID, TaskID: taskID, Event: c.Event, Folder: dir, FolderID: folderID,
					Branch: c.Branch, Remote: c.Remote, From: c.From, To: c.To, Commits: c.Commits})
			}
			if pushed {
				t.afterPush(projectID, dir)
			}
		}
	}()
	onBash = func() {
		select {
		case kick <- struct{}{}:
		default: // a check is already asked for: it will see this command too
		}
	}
	var once sync.Once
	return onBash, func() { once.Do(func() { close(done) }) }
}

// afterPush: a push HobStack saw (an agent's or the git bar's); the tags on the remote are checked (New version).
func (t *Team) afterPush(projectID int64, dir string) {
	t.checkTags(projectID, devstate.Toplevel(dir))
}

// GitPushed: the git bar pushed in dir (New version check).
func (t *Team) GitPushed(projectID int64, dir string) { go t.afterPush(projectID, dir) }
