package team

import (
	"context"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"hobstack/internal/devstate"
	"hobstack/internal/gitwatch"
	"hobstack/internal/hooks"
	"hobstack/internal/store"
)

// remoteEvery: a checkout watched by a "New commits on remote" / "New version" rule is fetched at most this often.
const remoteEvery = 10 * time.Minute

// defaultGitFetch fetches a checkout's remotes (never held by the folder guard: it only moves remote refs).
func defaultGitFetch(dir string) error {
	_, err := devstate.Git(context.Background(), dir, time.Minute, "fetch", "--quiet", "--prune")
	return err
}

// SetDevChanged: called after HobStack's own fetch changed a folder's remote refs (web: the git bar's SSE).
func (t *Team) SetDevChanged(f func(projectID, folderID int64)) { t.devChanged = f }

// projectFoldersOn: every (project, folder) whose folder is on the checkout.
func (t *Team) projectFoldersOn(checkout string) []struct {
	p store.Project
	f store.Folder
} {
	var out []struct {
		p store.Project
		f store.Folder
	}
	projects, err := t.st.ListProjects()
	if err != nil {
		return nil
	}
	for _, p := range projects {
		for _, f := range p.Folders {
			if devstate.SameCheckout(f.Path, checkout) {
				out = append(out, struct {
					p store.Project
					f store.Folder
				}{p, f})
			}
		}
	}
	return out
}

// GitFetched compares a checkout's remote branches with the ones last seen and fires "New commits on remote"
// for each project / folder on it, then records them. The first look only records. Called after every fetch
// HobStack makes (its own loop, the git bar's Fetch and background fetch).
func (t *Team) GitFetched(checkout string) {
	checkout = devstate.Toplevel(checkout)
	t.gitSeenMu.Lock()
	defer t.gitSeenMu.Unlock()
	cur, err := gitwatch.Read(context.Background(), checkout)
	if err != nil {
		return
	}
	seen, recorded, err := t.st.GitSeen(checkout)
	if err != nil {
		log.Printf("git hooks: %s: %v", checkout, err)
		return
	}
	if err := t.st.SetGitSeen(checkout, cur.Remote); err != nil {
		log.Printf("git hooks: %s: %v", checkout, err)
		return
	}
	if !recorded || t.hooks == nil {
		return
	}
	changes := gitwatch.RemoteChanges(seen, cur.Remote,
		func(a, b string) bool { return gitwatch.IsAncestor(checkout, a, b) },
		func(from, to string) int { return gitwatch.NewCommits(checkout, from, to) })
	if len(changes) == 0 {
		return
	}
	for _, pf := range t.projectFoldersOn(checkout) {
		if t.devChanged != nil {
			t.devChanged(pf.p.ID, pf.f.ID)
		}
		for _, c := range changes {
			t.hooks.Git(hooks.GitEvent{ProjectID: pf.p.ID, Event: c.Event, Folder: pf.f.Path, FolderID: pf.f.ID,
				Branch: c.Branch, Remote: c.Remote, From: c.From, To: c.To, Commits: c.Commits})
		}
	}
}

// checkRemotes (every minute): fetches, in the background, the checkouts of projects that have an enabled
// remote rule and were not fetched for remoteEvery, then compares (GitFetched, checkTags).
func (t *Team) checkRemotes(now time.Time) {
	projects, err := t.st.ListProjects()
	if err != nil {
		return
	}
	for _, p := range projects {
		all, ids := t.gitRuleFolders(p.ID, store.HookGitRemoteCommits, store.HookGitNewVersion)
		if !all && len(ids) == 0 {
			continue
		}
		for _, f := range p.Folders {
			if !all && !ids[f.ID] {
				continue // no rule watches this folder: never fetched
			}
			key := devstate.Toplevel(f.Path)
			t.remoteMu.Lock()
			last, busy := t.remoteFetched[key], t.remoteBusy[key]
			due := !busy && (last.IsZero() || now.Sub(last) >= remoteEvery)
			if due {
				t.remoteFetched[key], t.remoteBusy[key] = now, true
			}
			t.remoteMu.Unlock()
			if !due {
				continue
			}
			go func(key string, pid int64) {
				defer func() {
					t.remoteMu.Lock()
					delete(t.remoteBusy, key)
					t.remoteMu.Unlock()
				}()
				if err := t.gitFetch(key); err != nil {
					log.Printf("git hooks: fetch %s: %v", key, firstLine(err.Error(), 200))
					return
				}
				t.GitFetched(key)
				t.checkTags(pid, key)
			}(key, p.ID)
		}
	}
}

// checkTags fires "New version" for the tags that appeared on the checkout's remote since the last look, for
// each project / folder on it. Only when a project on the checkout has an enabled New version rule (it costs
// a network call); the first look only records. The remote is the current branch's upstream's, else origin.
func (t *Team) checkTags(projectID int64, checkout string) {
	checkout = devstate.Toplevel(checkout)
	on := t.projectFoldersOn(checkout)
	wanted := false
	for _, pf := range on {
		if t.hasGitRules(pf.p.ID, store.HookGitNewVersion) {
			wanted = true
			break
		}
	}
	if !wanted || t.hooks == nil {
		return
	}
	// one look at a time per checkout, so an older ls-remote never lands after a newer one
	t.remoteMu.Lock()
	lock := t.tagLocks[checkout]
	if lock == nil {
		lock = &sync.Mutex{}
		t.tagLocks[checkout] = lock
	}
	t.remoteMu.Unlock()
	lock.Lock()
	defer lock.Unlock()
	remote := "origin"
	if up, err := devstate.Git(context.Background(), checkout, 10*time.Second, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); err == nil {
		if r, _, ok := strings.Cut(strings.TrimSpace(up), "/"); ok && r != "" {
			remote = r
		}
	}
	cur, err := gitwatch.RemoteTags(checkout, remote)
	if err != nil {
		log.Printf("git hooks: tags of %s: %v", checkout, firstLine(err.Error(), 200))
		return
	}
	key := checkout + "#tags"
	t.gitSeenMu.Lock()
	defer t.gitSeenMu.Unlock()
	seen, recorded, err := t.st.GitSeen(key)
	if err != nil {
		return
	}
	if err := t.st.SetGitSeen(key, cur); err != nil || !recorded {
		return
	}
	for _, c := range gitwatch.TagChanges(seen, cur) {
		for _, pf := range on {
			t.hooks.Git(hooks.GitEvent{ProjectID: pf.p.ID, Event: c.Event, Folder: pf.f.Path, FolderID: pf.f.ID,
				Branch: c.Branch, Remote: remote, To: c.To})
		}
	}
}

// gitRuleFolders: the folders the project's enabled rules of the events watch: all = a rule with any folder,
// else the ids of the rules' folders.
func (t *Team) gitRuleFolders(projectID int64, events ...string) (all bool, ids map[int64]bool) {
	ids = map[int64]bool{}
	rules, err := t.st.ListHooks(projectID)
	if err != nil {
		return false, ids
	}
	for _, h := range rules {
		if !h.Enabled || !slices.Contains(events, h.Event) {
			continue
		}
		if h.FolderID == nil {
			all = true
		} else {
			ids[*h.FolderID] = true
		}
	}
	return all, ids
}
