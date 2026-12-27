// Package gitwatch reads a checkout's git refs and tells what changed between two reads: the commits and
// pushes of an agent (after its Bash commands), new commits and new tags on the remote. The comparisons are
// pure functions; Read and the ancestry helpers call git (GIT_OPTIONAL_LOCKS=0, through devstate).
package gitwatch

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"hobstack/internal/devstate"
)

// The git hook events a Change can be (the same keys as store.HookGit*; this package does not import store).
const (
	EventAfterCommit   = "git_after_commit"
	EventAfterPush     = "git_after_push"
	EventRemoteCommits = "git_remote_commits"
	EventNewVersion    = "git_new_version"
)

// Refs is a checkout's state: HEAD, the current branch, the local branches and the remote-tracking branches.
type Refs struct {
	Head   string            // HEAD's commit
	Branch string            // the current branch ("" when detached)
	Local  map[string]string // branch -> commit
	Remote map[string]string // "origin/main" -> commit (without origin/HEAD)
}

// Change is one thing that happened: an event with its branch (or tag) and commits.
type Change struct {
	Event    string
	Branch   string // the branch; for EventNewVersion, the tag
	Remote   string
	From, To string
	Commits  int
}

const gitTimeout = 20 * time.Second

// Read reads the checkout's refs (an error when dir is not a git repo).
func Read(ctx context.Context, dir string) (Refs, error) {
	head, err := devstate.Git(ctx, dir, gitTimeout, "rev-parse", "HEAD")
	if err != nil {
		return Refs{}, err
	}
	r := Refs{Head: strings.TrimSpace(head), Local: map[string]string{}, Remote: map[string]string{}}
	br, _ := devstate.Git(ctx, dir, gitTimeout, "symbolic-ref", "--short", "-q", "HEAD")
	r.Branch = strings.TrimSpace(br)
	out, err := devstate.Git(ctx, dir, gitTimeout, "for-each-ref", "--format=%(refname) %(objectname)", "refs/heads", "refs/remotes")
	if err != nil {
		return Refs{}, err
	}
	for _, line := range strings.Split(out, "\n") {
		ref, sha, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok {
			continue
		}
		switch {
		case strings.HasPrefix(ref, "refs/heads/"):
			r.Local[strings.TrimPrefix(ref, "refs/heads/")] = sha
		case strings.HasPrefix(ref, "refs/remotes/"):
			name := strings.TrimPrefix(ref, "refs/remotes/")
			if !strings.HasSuffix(name, "/HEAD") {
				r.Remote[name] = sha
			}
		}
	}
	return r, nil
}

// IsAncestor: commit a is an ancestor of (or equal to) b.
func IsAncestor(dir, a, b string) bool {
	_, err := devstate.Git(context.Background(), dir, gitTimeout, "merge-base", "--is-ancestor", a, b)
	return err == nil
}

// Count: how many commits are in from..to ("" from = every commit reachable from to).
func Count(dir, from, to string) int {
	rng := to
	if from != "" {
		rng = from + ".." + to
	}
	out, err := devstate.Git(context.Background(), dir, gitTimeout, "rev-list", "--count", rng)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(out))
	return n
}

// AgentChanges compares two reads around an agent's Bash command. HEAD moved forward = a commit on the current
// branch; a remote-tracking branch moved to a commit that a local branch (or HEAD) has = a push of that branch.
// Anything else (a reset, a checkout, a fetch, a deleted ref) gives nothing: the caller just keeps cur as the
// new baseline.
func AgentChanges(old, cur Refs, isAncestor func(a, b string) bool, count func(from, to string) int) []Change {
	return AgentChangesLog(old, cur, isAncestor, count, nil)
}

// Entry is one reflog line: the commit the ref moved to and why ("commit: msg", "update by push", "pull: ...").
type Entry struct{ Hash, Subject string }

// AgentChangesLog is AgentChanges with the reflog (reflog(ref) = its entries, newest first; nil or empty = not
// known, the refs alone decide). HEAD's move is a commit only when its reflog since the old HEAD has a commit
// entry (not a pull, checkout, merge or reset); a tracking ref's move is a push only when its newest entry is
// "update by push" (not a fetch or a pull).
func AgentChangesLog(old, cur Refs, isAncestor func(a, b string) bool, count func(from, to string) int, reflog func(ref string) []Entry) []Change {
	var out []Change
	if cur.Head != old.Head && old.Head != "" && cur.Head != "" && cur.Branch != "" && isAncestor(old.Head, cur.Head) &&
		headCommitted(reflog, old.Head) {
		out = append(out, Change{Event: EventAfterCommit, Branch: cur.Branch, From: old.Head, To: cur.Head, Commits: count(old.Head, cur.Head)})
	}
	tips := map[string]bool{cur.Head: true}
	for _, sha := range cur.Local {
		tips[sha] = true
	}
	names := make([]string, 0, len(cur.Remote))
	for name := range cur.Remote {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		sha := cur.Remote[name]
		was := old.Remote[name]
		if sha == was || !tips[sha] || !pushed(reflog, "refs/remotes/"+name) {
			continue
		}
		remote, branch, ok := strings.Cut(name, "/")
		if !ok {
			continue
		}
		c := Change{Event: EventAfterPush, Branch: branch, Remote: remote, From: was, To: sha}
		if was != "" && isAncestor(was, sha) {
			c.Commits = count(was, sha)
		}
		out = append(out, c)
	}
	return out
}

// RemoteChanges compares the remote branches last seen with the current ones (both "origin/main" -> commit).
// A branch that moved (or appeared) and brought commits no local branch has fires; our own pushes bring none
// (newCommits = 0). A force-push fires with the new commits only; a deleted branch gives nothing.
func RemoteChanges(seen, cur map[string]string, isAncestor func(a, b string) bool, newCommits func(from, to string) int) []Change {
	names := make([]string, 0, len(cur))
	for name := range cur {
		names = append(names, name)
	}
	sort.Strings(names)
	var out []Change
	for _, name := range names {
		sha, was := cur[name], seen[name]
		if sha == was {
			continue
		}
		remote, branch, ok := strings.Cut(name, "/")
		if !ok {
			continue
		}
		n := newCommits(was, sha)
		if n == 0 {
			continue
		}
		out = append(out, Change{Event: EventRemoteCommits, Branch: branch, Remote: remote, From: was, To: sha, Commits: n})
	}
	return out
}

// NewCommits: how many commits reachable from to are on no local branch (and not in from, when it still exists).
func NewCommits(dir, from, to string) int {
	args := []string{"rev-list", "--count", to, "--not", "--branches"}
	if from != "" {
		if out, err := devstate.Git(context.Background(), dir, gitTimeout, append(args, from)...); err == nil {
			n, _ := strconv.Atoi(strings.TrimSpace(out))
			return n
		}
	}
	out, err := devstate.Git(context.Background(), dir, gitTimeout, args...)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(out))
	return n
}

// ParseLsRemoteTags reads `git ls-remote --tags` output: tag -> commit (an annotated tag's peeled ^{} line wins).
func ParseLsRemoteTags(out string) map[string]string {
	tags := map[string]string{}
	peeled := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		sha, ref, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok || !strings.HasPrefix(ref, "refs/tags/") {
			continue
		}
		name := strings.TrimPrefix(ref, "refs/tags/")
		if strings.HasSuffix(name, "^{}") {
			name = strings.TrimSuffix(name, "^{}")
			tags[name], peeled[name] = sha, true
		} else if !peeled[name] {
			tags[name] = sha
		}
	}
	return tags
}

// TagChanges: the tags that are new, or point to another commit, since the last look (deleted ones give nothing).
func TagChanges(seen, cur map[string]string) []Change {
	names := make([]string, 0, len(cur))
	for name := range cur {
		names = append(names, name)
	}
	sort.Strings(names)
	var out []Change
	for _, name := range names {
		if cur[name] != seen[name] {
			out = append(out, Change{Event: EventNewVersion, Branch: name, To: cur[name]})
		}
	}
	return out
}

// RemoteTags lists the tags on a remote (a network call, 1 minute at most).
func RemoteTags(dir, remote string) (map[string]string, error) {
	out, err := devstate.Git(context.Background(), dir, time.Minute, "ls-remote", "--tags", remote)
	if err != nil {
		return nil, err
	}
	return ParseLsRemoteTags(out), nil
}

// headCommitted: HEAD's reflog entries newer than old include a commit ("commit", "commit (amend)", "commit
// (merge)"...). True when the reflog is not known.
func headCommitted(reflog func(string) []Entry, old string) bool {
	if reflog == nil {
		return true
	}
	es := reflog("HEAD")
	if len(es) == 0 {
		return true
	}
	for _, e := range es {
		if e.Hash == old {
			break
		}
		if strings.HasPrefix(e.Subject, "commit") {
			return true
		}
	}
	return false
}

// pushed: the tracking ref's newest reflog entry is a push. True when the reflog is not known.
func pushed(reflog func(string) []Entry, ref string) bool {
	if reflog == nil {
		return true
	}
	es := reflog(ref)
	return len(es) == 0 || strings.HasPrefix(es[0].Subject, "update by push")
}

// Reflog reads a ref's reflog, newest first (at most 50 entries; nil when there is none).
func Reflog(dir, ref string) []Entry {
	out, err := devstate.Git(context.Background(), dir, gitTimeout, "reflog", "show", "-n", "50", "--format=%H %gs", ref, "--")
	if err != nil {
		return nil
	}
	var es []Entry
	for _, line := range strings.Split(out, "\n") {
		h, subj, ok := strings.Cut(strings.TrimSpace(line), " ")
		if ok {
			es = append(es, Entry{h, subj})
		}
	}
	return es
}
