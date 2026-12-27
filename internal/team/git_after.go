package team

import (
	"context"
	"log"
	"sync"
	"time"

	"hobstack/internal/devstate"
	"hobstack/internal/gitcmd"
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

// gitBase is the refs last seen in one checkout, shared by every run watching it, so a ref change fires once
// (for the first run that sees it) even when several agents work in the same folder.
type gitBase struct {
	mu    sync.Mutex
	refs  gitwatch.Refs
	ok    bool // refs were read
	users int  // the watchers using it; dropped at 0
}

// gitBaseFor takes (or creates) the checkout's shared baseline; release it with dropGitBase.
func (t *Team) gitBaseFor(key string) *gitBase {
	t.gitBasesMu.Lock()
	defer t.gitBasesMu.Unlock()
	b := t.gitBases[key]
	if b == nil {
		b = &gitBase{}
		t.gitBases[key] = b
	}
	b.users++
	return b
}

func (t *Team) dropGitBase(key string) {
	t.gitBasesMu.Lock()
	defer t.gitBasesMu.Unlock()
	if b := t.gitBases[key]; b != nil {
		if b.users--; b.users <= 0 {
			delete(t.gitBases, key)
		}
	}
}

// gitHookPoll: how often a watcher looks whether the folder's After command ended
var gitHookPoll = 250 * time.Millisecond

// watchGit follows an agent's run on a task for After commit / After push: onBash (the runner's Spec.OnBash)
// asks for a check after each Bash result, and the check compares the folder's refs with the checkout's shared
// baseline; git's reflog tells a commit / push from a pull, checkout, merge or fetch. A Bash command that pushes
// also checks the remote's tags (New version), since a tag-only push moves no branch.
// stop ends the watcher (the run's end). Both are nil when the project has no such rule.
// While an After command of the folder runs, the check waits; the moment it ends the refs are read again
// without firing, so a commit made by the hook itself is never reported as the agent's.
func (t *Team) watchGit(projectID, taskID int64, dir string, folderID int64) (onBash func(string), stop func()) {
	if t.hooks == nil || dir == "" || !t.hasGitRules(projectID, store.HookGitAfterCommit, store.HookGitAfterPush, store.HookGitNewVersion) {
		return nil, nil
	}
	key := devstate.Toplevel(dir)
	base := t.gitBaseFor(key)
	kick := make(chan struct{}, 1)
	pushCmd := make(chan struct{}, 1) // a Bash command with git push in it
	done := make(chan struct{})
	ctx := context.Background()
	// reread sets the baseline to the folder's state now (no firing); false when the folder cannot be read
	reread := func() bool {
		cur, err := gitwatch.Read(ctx, dir)
		if err != nil {
			return false
		}
		base.refs, base.ok = cur, true
		return true
	}
	go func() {
		defer t.dropGitBase(key)
		base.mu.Lock()
		ok := base.ok || reread()
		base.mu.Unlock()
		if !ok {
			log.Printf("project %d: git hooks: %s is not readable as a git repo", projectID, dir)
			return
		}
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
				// wait for the folder's After command to end, then take its changes as the new baseline
				for t.hooks.GitAfterRunning(dir) {
					select {
					case <-done:
						return
					case <-time.After(gitHookPoll):
					}
				}
				base.mu.Lock()
				reread()
				base.mu.Unlock()
				select { // a push made meanwhile still gets its tag check
				case <-pushCmd:
					t.afterPush(projectID, dir)
				default:
				}
				continue
			}
			base.mu.Lock()
			cur, err := gitwatch.Read(ctx, dir)
			if err != nil {
				base.mu.Unlock()
				log.Printf("project %d: git hooks: reading %s: %v", projectID, dir, firstLine(err.Error(), 200))
				return
			}
			changes := gitwatch.AgentChangesLog(base.refs, cur,
				func(a, b string) bool { return gitwatch.IsAncestor(dir, a, b) },
				func(from, to string) int { return gitwatch.Count(dir, from, to) },
				func(ref string) []gitwatch.Entry { return gitwatch.Reflog(dir, ref) })
			base.refs = cur
			base.mu.Unlock()
			pushed := false
			select {
			case <-pushCmd:
				pushed = true
			default:
			}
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
	onBash = func(command string) {
		for _, inv := range gitcmd.Parse(command, dir) {
			if inv.Sub == "push" {
				select {
				case pushCmd <- struct{}{}:
				default:
				}
				break
			}
		}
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
