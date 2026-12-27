# Git events in project hooks Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Six new project hook events: Before / After commit, Before / After push, New commits on remote, New version (a new tag on the remote), with branch (tag) and folder filters.

**Architecture:** A pure package `internal/gitcmd` parses Bash commands and push destinations and matches branch globs. A pure
package `internal/gitwatch` reads and compares git refs. Before rules compile into claude's --settings as PreToolUse on Bash and
are filtered by `hobstack hook-run`. After rules are fired by team when a Bash tool result changes the refs. Remote rules come from
a team loop that fetches. The git bar's push runs the rules itself. Runs with no task go through the existing hooks.Manager.

**Tech Stack:** Go (stdlib, modernc sqlite), vanilla JS modules, `node --test`.

**Spec:** docs/superpowers/specs/2026-12-27-hobstack-git-hooks-design.md

## Global Constraints

- Event keys: `git_before_commit`, `git_after_commit`, `git_before_push`, `git_after_push`, `git_remote_commits`,
  `git_new_version`. UI labels: Before commit, After commit, Before push, After push, New commits on remote, New version.
  UI group: "Git". For New version the branch field is the tag pattern, labelled "Tag" (placeholder `v*`).
- Push rules match the **destination** branch. Commit rules match the current branch. Remote rules match the remote branch
  without the remote (`main`). Tags never match. Deletions never match.
- Branch filter: "" = any; `*` within a path segment, `**` across segments. Folder filter: NULL = any folder of the project.
- Env added to commands: `HOBSTACK_GIT_FOLDER`, `HOBSTACK_GIT_BRANCH`, `HOBSTACK_GIT_REMOTE`, `HOBSTACK_GIT_FROM`,
  `HOBSTACK_GIT_TO`, `HOBSTACK_GIT_COMMITS` (FROM / TO / COMMITS empty on Before events), and `HOBSTACK_GIT_TAG` on New version.
- Before rules: `timeout` 1800 in the compiled settings; the wrapper kills the command at 1780 s and exits 2 with
  `Hook <name> took too long`. Any non-zero exit of a Before command becomes exit 2.
- Remote fetch at most every 10 minutes per checkout, only for checkouts of projects with an enabled `git_remote_commits` rule;
  the loop ticks every minute.
- Every git call sets GIT_OPTIONAL_LOCKS=0 (use `devstate.Git` / `devstate.GitOutput`, which do).
- An MCP tool keeps one schema for every caller (CLAUDE.md conventions).
- Everything in English. `go vet ./...`, `go build -race ./...`, `go test ./...`, `node --test scripts/jstest/*.test.mjs`,
  `GOOS=windows go build ./cmd/hobstack` and `GOOS=darwin GOARCH=arm64 go build ./cmd/hobstack` pass at the end of each task
  that touches their code.
- Do not commit other agents' uncommitted changes (today: CLAUDE.md, internal/web/static/app.css, internal/web/static/js/projects.js
  have foreign hunks). Stage only your own hunks (`git add -p`, or the hash-object method for whole files).

## Review Focus

1. `cd sub && git push`, `git -C ../other push`, `FOO=1 git commit -m "a && b"`: the `&&` inside quotes must not split the
   command, and the folder must follow `cd` / `-C`. (Task 1: tests `TestParseQuoted`, `TestParseCdAndC`.)
2. A detached HEAD, or a branch with no upstream: a plain `git push` with no upstream goes to the same-name branch; a detached
   HEAD with no refspec matches only an empty filter. (Task 1: `TestPushDestsNoUpstream`, `TestPushDestsDetached`.)
3. A folder that is not a git repo, or git missing: refs reading returns an error, nothing fires, no log spam per Bash call
   (one log line per run). (Task 5: `TestWatchNotARepo`.)
4. A rule edited or deleted while its run is going, and a rule whose folder was removed from the project: runs keep the name
   they started with; a missing folder makes the rule match nothing. (Task 2: `TestHookFolderGone`.)
5. A force-push on the remote (non fast-forward) and a remote branch deleted: force-push fires with only the new commits,
   deletion fires nothing and is forgotten. (Task 6: `TestRemoteForcePush`, `TestRemoteDeleted`.)

---

### Task 1: `internal/gitcmd`: parse git invocations, push destinations, branch globs

**Files:**
- Create: `internal/gitcmd/parse.go`, `internal/gitcmd/push.go`, `internal/gitcmd/glob.go`
- Test: `internal/gitcmd/parse_test.go`, `internal/gitcmd/push_test.go`, `internal/gitcmd/glob_test.go`

**Interfaces:**
- Produces:
  - `type Invocation struct { Sub string; Dir string; Args []string }`: Sub is `commit` / `push` / anything; Dir is the
    folder the git process runs in, relative paths already joined onto cwd (from `cd <dir>` earlier in the same chain and
    `-C <path>`); Args are the arguments after the subcommand, unquoted.
  - `func Parse(command, cwd string) []Invocation`: every git invocation in a Bash command line.
  - `type PushTarget struct { Remote string; Branch string }`
  - `type BranchInfo struct { Current string; Detached bool; Upstream string /* "origin/main" or "" */; Local []string }`
  - `func PushDests(args []string, info BranchInfo) []PushTarget`
  - `func MatchBranch(pattern, branch string) bool` and `func ValidPattern(pattern string) error`.

- [ ] **Step 1: Write the failing tests**

```go
func TestParseChain(t *testing.T) {
	got := Parse(`npm test && git commit -m x; git push`, "/r")
	want := []Invocation{{Sub: "commit", Dir: "/r", Args: []string{"-m", "x"}}, {Sub: "push", Dir: "/r"}}
	// compare Sub, Dir, Args (nil == empty)
}
func TestParseQuoted(t *testing.T) {
	got := Parse(`FOO=1 git commit -m "a && b"`, "/r")
	// one invocation, Args == ["-m", "a && b"]
}
func TestParseCdAndC(t *testing.T) {
	// `cd sub && git push` -> Dir "/r/sub"; `git -C ../o push` -> Dir "/o"; `git -c a=b --no-pager push` -> Sub "push"
}
func TestParseNotGit(t *testing.T) { /* "echo git push", "gitk", "grep git x" -> no invocations */ }
func TestPushDests(t *testing.T) {
	info := BranchInfo{Current: "feature-x", Upstream: "origin/feature-x", Local: []string{"main", "feature-x"}}
	cases := []struct{ args []string; want []PushTarget }{
		{nil, {{"origin", "feature-x"}}},
		{[]string{"origin", "HEAD:main"}, {{"origin", "main"}}},
		{[]string{"origin", "+dev:refs/heads/release/1"}, {{"origin", "release/1"}}},
		{[]string{"origin", "main"}, {{"origin", "main"}}},
		{[]string{"-u", "origin", "feature-x"}, {{"origin", "feature-x"}}},
		{[]string{"origin", ":old"}, nil},
		{[]string{"--delete", "origin", "old"}, nil},
		{[]string{"--tags"}, nil},
		{[]string{"origin", "v1.0"}, {{"origin", "v1.0"}}}, // a bare name is a branch name; tags only via refs/tags/
		{[]string{"origin", "refs/tags/v1"}, nil},
		{[]string{"--all", "origin"}, {{"origin", "main"}, {"origin", "feature-x"}}},
		{[]string{"-o", "ci.skip", "origin", "main"}, {{"origin", "main"}}},
		{[]string{"--repo=up"}, {{"up", "feature-x"}}},
	}
}
func TestPushDestsNoUpstream(t *testing.T) { /* Upstream "" -> [{origin, Current}] */ }
func TestPushDestsDetached(t *testing.T) { /* Detached, no refspec -> nil */ }
func TestMatchBranch(t *testing.T) {
	// ("", "x") true; ("main","main") true; ("main","mainx") false; ("release/*","release/1") true;
	// ("release/*","release/1/a") false; ("release/**","release/1/a") true; ("*","feature/x") false
}
func TestValidPattern(t *testing.T) { /* "[" -> error; "release/**" ok; longer than 200 chars -> error */ }
```

- [ ] **Step 2: Run them to see them fail**

Run: `go test ./internal/gitcmd/`
Expected: FAIL (package does not compile: undefined Parse, PushDests, MatchBranch).

- [ ] **Step 3: Implement**

`Parse`: a small shell tokenizer (single quotes, double quotes with backslash escapes, backslash outside quotes) that splits
on unquoted `&&`, `||`, `;`, `|`, `&` and new lines into simple commands. In each one, skip leading `NAME=value` words; a
`cd <dir>` command changes the running cwd for the rest of the chain; `git` is the word itself or a path ending in `/git`
(or `git.exe`). Global options before the subcommand: `-C <p>` (joins onto the dir), `-c <k=v>`, `--git-dir=..`,
`--work-tree=..`, `--no-pager`, `-p`, `--bare`, `--namespace=..`, `--exec-path=..`. Remote defaults to `origin` when no remote
argument and no upstream. `PushDests` follows the spec's push-destination list. `MatchBranch`: split pattern and branch on `/`;
`**` matches zero or more segments, other segments use `path.Match`. Pattern max 200 characters.

- [ ] **Step 4: Run the tests**

Run: `go test ./internal/gitcmd/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/gitcmd
git commit -m "gitcmd: parse git commands, push destinations and branch globs"
```

### Task 2: Store: git events, branch / folder filters, runs without a task, git_seen

**Files:**
- Create: `internal/store/migrations/070_git_hooks.sql`, `internal/store/git_seen.go`
- Modify: `internal/store/hooks.go`, `internal/store/hook_requests.go` (the copy of the rule in the request JSON gets the new fields automatically through `Hook`; check ApplyHookRequest writes them)
- Test: `internal/store/hooks_git_test.go`

**Interfaces:**
- Consumes: `gitcmd.ValidPattern`.
- Produces:
  - Constants `HookGitBeforeCommit = "git_before_commit"`, `HookGitAfterCommit`, `HookGitBeforePush`, `HookGitAfterPush`,
    `HookGitRemoteCommits`, `HookGitNewVersion = "git_new_version"`.
  - `func IsGitHookEvent(event string) bool`, `func IsGitBeforeEvent(event string) bool`.
  - `func IsCompiledHookEvent(event string) bool`: claude events plus the two git Before events (what goes into --settings).
  - `Hook.Branch string` (json `branch`) and `Hook.FolderID *int64` (json `folderId`).
  - `HookRun.TaskID` stays `int64`; 0 is stored as NULL and read back as 0. New `HookRun.Folder string` (json `folder`) and
    `HookRun.Branch string` (json `branch`) for git runs.
  - `func (s *Store) ListHookRunsByHook(hookID int64, limit int) ([]HookRun, error)`: newest first.
  - `func (s *Store) GitSeen(checkout string) (map[string]string, bool, error)`: ref -> sha; bool false = never recorded.
  - `func (s *Store) SetGitSeen(checkout string, refs map[string]string) error`: replaces every row of the checkout.

- [ ] **Step 1: Write the failing tests**

```go
func TestCheckHookGit(t *testing.T) {
	ok := Hook{Name: "T", Event: HookGitBeforePush, Action: HookActionCommand, Text: "make test", Branch: "release/*"}
	// CheckHook(ok, nil) == nil
	// Branch on PostToolUse -> error contains "branch is only for git events"
	// Matcher on a git event -> error contains "matcher is only for PreToolUse and PostToolUse"
	// Branch "[" -> error contains "branch"
}
func TestHookGitRoundTrip(t *testing.T) {
	// CreateHook with Branch "main", FolderID = &folder.ID; GetHook returns both
	// CreateHook with a FolderID of another project's folder -> error "folder is not a folder of this project"
}
func TestHookFolderGone(t *testing.T) {
	// remove the folder from the project: the rule keeps its FolderID (no FK), GetHook still works,
	// and the folder is no longer among the project's folders (so the rule matches nothing: Task 3 / Task 4 skip it).
}
func TestHookRunWithoutTask(t *testing.T) {
	// CreateHookRun(&HookRun{ProjectID: p, TaskID: 0, HookID: h, Folder: "/r", Branch: "main", ...}) ok;
	// ListHookRunsByHook(h, 5) returns it with TaskID 0; ListHookRuns(taskID) of any task does not.
	// InterruptHookRuns marks a running no-task run interrupted.
}
func TestGitSeen(t *testing.T) {
	// GitSeen("/r") -> _, false; SetGitSeen("/r", {"origin/main":"a"}); GitSeen -> {"origin/main":"a"}, true;
	// SetGitSeen("/r", {}) -> GitSeen returns empty map, true (recorded, nothing there)
}
```

- [ ] **Step 2: Run them to see them fail**

Run: `go test ./internal/store/ -run 'Git|HookRunWithoutTask|HookFolderGone'`
Expected: FAIL (undefined constants / fields).

- [ ] **Step 3: Implement**

Migration 070:
- `ALTER TABLE project_hooks ADD COLUMN branch TEXT NOT NULL DEFAULT ''` and
  `ADD COLUMN folder_id INTEGER` (no FK: a removed folder leaves the id; the rule then matches nothing).
- Rebuild hook_runs with `task_id INTEGER REFERENCES tasks(id) ON DELETE CASCADE` (nullable), plus `folder TEXT NOT NULL
  DEFAULT ''` and `branch TEXT NOT NULL DEFAULT ''`; copy the rows; recreate `hook_runs_task`; add
  `CREATE INDEX hook_runs_hook ON hook_runs(hook_id, id)`.
- `CREATE TABLE git_seen (checkout TEXT NOT NULL, ref TEXT NOT NULL, sha TEXT NOT NULL, PRIMARY KEY (checkout, ref))` and a
  `git_seen_checkouts (checkout TEXT PRIMARY KEY)` row per recorded checkout (so "recorded, empty" differs from "never").

CheckHook: Branch only on git events; ValidPattern on it; FolderID only on git events. Create/UpdateHook check that a non-nil
FolderID is in `project_folders` of the project. hookCols / scanHook / CreateHook / UpdateHook carry branch and folder_id.

- [ ] **Step 4: Run the store tests**

Run: `go test ./internal/store/`
Expected: PASS (the old hook tests too).

- [ ] **Step 5: Commit**

```bash
git add internal/store/migrations/070_git_hooks.sql internal/store/git_seen.go internal/store/hooks.go internal/store/hook_requests.go internal/store/hooks_git_test.go
git commit -m "store: git hook events, branch and folder filters, runs without a task, git_seen"
```

### Task 3: Before rules for agents: compiled settings and the wrapper

**Files:**
- Modify: `internal/prompt/settings.go` (HookCmd.Timeout), `internal/hooks/claude.go`, `internal/hooks/wrapper.go`
- Create: `internal/hooks/gitbefore.go`
- Test: `internal/prompt/settings_hooks_test.go`, `internal/hooks/gitbefore_test.go`

**Interfaces:**
- Consumes: `gitcmd.Parse`, `gitcmd.PushDests`, `gitcmd.MatchBranch`, `store.IsCompiledHookEvent`, `store.IsGitBeforeEvent`.
- Produces:
  - `prompt.HookCmd{Event, Matcher, Command string; Timeout int}`; hooksJSON writes `"timeout": n` only when n > 0.
  - `ruleData` gains `Branch string` and `Folder string` (the folder's absolute path; "" = any). `ClaudeHooks(dir, exe string,
    rules []store.Hook, folders map[int64]string)`: a git Before rule compiles as Event `PreToolUse`, Matcher `Bash`,
    Timeout `1800`; a rule whose FolderID is not in folders is skipped.
  - `const gitBeforeLimit = 1780 * time.Second` (a var in tests).
  - `func gitMatches(rule ruleData, command, cwd string, info func(dir string) (gitcmd.BranchInfo, error)) []gitTarget` where
    `type gitTarget struct { Folder, Branch, Remote string }`.

- [ ] **Step 1: Write the failing tests**

```go
func TestHooksJSONTimeout(t *testing.T) { /* HookCmd{Timeout:1800} -> "timeout":1800; Timeout 0 -> no key */ }
func TestClaudeHooksGitBefore(t *testing.T) {
	// a git_before_push rule -> HookCmd{Event:"PreToolUse", Matcher:"Bash", Timeout:1800}; rule file has event git_before_push,
	// branch, folder path; a git_after_push rule -> no HookCmd
}
func TestGitMatches(t *testing.T) {
	// rule {Event: git_before_push, Branch: "main"}; command "git push origin HEAD:main", info Current "feature-x" -> one target main
	// command "git push" on feature-x (upstream origin/feature-x) -> none
	// rule {Event: git_before_commit, Branch: ""}; "git commit -m x" -> one target with Branch = Current
	// rule Folder "/r/a"; command run in "/r/b" -> none
}
func TestWrapperGitBeforeBlocks(t *testing.T) {
	// RunWrapper with a rule file {event git_before_push, action command, text "exit 3"} and claude input
	// {"tool_input":{"command":"git push"},"cwd":<temp repo>} -> returns 2; stderr has the command's stderr
}
func TestWrapperGitBeforeIgnoresOther(t *testing.T) { /* command "ls" -> returns 0, the command never ran (marker file absent) */ }
func TestWrapperGitBeforeTimeout(t *testing.T) { /* gitBeforeLimit = 200ms, text "sleep 5" -> 2 and stderr has "took too long" */ }
func TestWrapperGitBeforeInstruction(t *testing.T) { /* instruction rule, matching push -> stdout additionalContext; non-matching -> empty */ }
```

The temp repo helper: `git init -q -b feature-x`, one commit, `git remote add origin <bare repo path>`.

- [ ] **Step 2: Run them to see them fail**

Run: `go test ./internal/prompt/ ./internal/hooks/ -run 'Timeout|GitBefore|GitMatches'`
Expected: FAIL.

- [ ] **Step 3: Implement**

In RunWrapper, when `store.IsGitBeforeEvent(rule.Event)`: decode `{"tool_input":{"command":..},"cwd":..}` from the input; no
targets = exit 0 silently. Command action: run once per target with the HOBSTACK_GIT_* variables appended to env (FROM / TO /
COMMITS empty), under a timer of gitBeforeLimit (kill the process, write `Hook <name> took too long` to stderr); the first
non-zero exit returns 2. Instruction action: print the additionalContext once when there is at least one target. `info` reads
the branch with `git symbolic-ref --short -q HEAD`, the upstream with `git rev-parse --abbrev-ref @{u}`, the local branches
with `git for-each-ref --format=%(refname:short) refs/heads`. Update team.claudeHooks to pass the project's folders (id -> path).

- [ ] **Step 4: Run the tests**

Run: `go test ./internal/prompt/ ./internal/hooks/ ./internal/team/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/prompt/settings.go internal/prompt/settings_hooks_test.go internal/hooks/claude.go internal/hooks/wrapper.go internal/hooks/gitbefore.go internal/hooks/gitbefore_test.go internal/team/claude_hooks.go
git commit -m "hooks: Before commit / Before push rules for agents"
```

### Task 4: hooks.Manager: git runs with or without a task

**Files:**
- Create: `internal/hooks/git.go`
- Modify: `internal/hooks/manager.go` (Notifier), `internal/hooks/runs.go` (finish / commandEnv skip task-only parts at TaskID 0), `internal/team/hooks.go` (HookSink, Notifier impl)
- Test: `internal/hooks/git_test.go`

**Interfaces:**
- Consumes: `store.Hook.Branch / FolderID`, `store.HookRun.Folder / Branch`, `gitcmd.MatchBranch`.
- Produces:
  - `type GitEvent struct { ProjectID, TaskID int64; Event, Folder string; FolderID int64; Branch, Remote, From, To string; Commits int }`
    (for git_new_version, Branch holds the tag and the env gets `HOBSTACK_GIT_TAG` instead of `HOBSTACK_GIT_BRANCH`)
  - `func (m *Manager) Git(ev GitEvent)`: picks the project's enabled rules of ev.Event whose folder (nil or ev.FolderID) and
    branch match; runs the commands one after another in the background (one chain), and sends the instructions: TaskID != 0
    -> `Notifier.NoteOnTask`, else `Notifier.NoteToRoot(projectID int64, text string) error` (new Notifier method; text
    `Project hook "<name>": <text>` as today).
  - `func (m *Manager) GitBlocking(ctx context.Context, ev GitEvent) (blockedBy, output string)`: only commands, synchronous,
    in order; the first non-zero exit returns its rule name and output tail; ctx cancel kills the running command and returns
    `blockedBy = "(stopped)"`.
  - `func (m *Manager) GitAfterRunning(dir string) bool`: an After or remote command runs in that folder now.
  - SSE `hook_run` {projectId, hookId, runId} on every no-task run's start and end; `HookSink` in team gains `Git(ev hooks.GitEvent)` and `GitAfterRunning(dir string) bool`.
- Runs with TaskID 0: no task event, no hook_failed label, no hold, no statusChanged for a task; they still take a project slot
  and are stopped by `Stop(runID)` and recovered by `Recover`.

- [ ] **Step 1: Write the failing tests**

```go
func TestGitRunsNoTask(t *testing.T) {
	// a git_after_push rule "echo $HOBSTACK_GIT_BRANCH" Branch "main"; m.Git(GitEvent{ProjectID:p, Event:"git_after_push", Folder:dir, Branch:"main", ...})
	// -> one hook_runs row with TaskID 0, Folder dir, Branch "main", status done, output "main\n"; no task_events row
}
func TestGitBranchFilter(t *testing.T) { /* Branch "release/*", event Branch "main" -> no run */ }
func TestGitFolderFilter(t *testing.T) { /* FolderID set to another folder -> no run */ }
func TestGitInstructionToRoot(t *testing.T) { /* TaskID 0 -> fake Notifier got NoteToRoot(p, `Project hook "N": text`) */ }
func TestGitInstructionOnTask(t *testing.T) { /* TaskID t -> NoteOnTask */ }
func TestGitBlocking(t *testing.T) {
	// two before rules "true" then "echo no; exit 1" -> blockedBy = second's name, output contains "no"
	// cancelled ctx while "sleep 5" runs -> blockedBy "(stopped)" within 1 s
}
func TestGitAfterRunning(t *testing.T) { /* true while a "sleep" After run is going in dir, false after */ }
```

- [ ] **Step 2: Run them to see them fail**

Run: `go test ./internal/hooks/ -run Git`
Expected: FAIL.

- [ ] **Step 3: Implement** in `git.go`, reusing liveRun / acquire / execute / finish. The env is built like commandEnv plus
the HOBSTACK_GIT_* variables (and the task variables when TaskID != 0). The dir is ev.Folder.

- [ ] **Step 4: Run the tests**

Run: `go test -race ./internal/hooks/ ./internal/team/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/hooks/git.go internal/hooks/git_test.go internal/hooks/manager.go internal/hooks/runs.go internal/team/hooks.go
git commit -m "hooks: git event runs, with or without a task"
```

### Task 5: After commit / After push from agents' Bash results

**Files:**
- Create: `internal/gitwatch/refs.go`, `internal/team/git_after.go`
- Modify: `internal/runner/runner.go` (Spec.OnBash), `internal/runner/changes.go` (call it), `internal/team/run.go` (wire it)
- Test: `internal/gitwatch/refs_test.go`, `internal/team/git_after_test.go`, `internal/runner/changes_test.go`

**Interfaces:**
- Consumes: `hooks.GitEvent`, `HookSink.Git`, `HookSink.GitAfterRunning`.
- Produces:
  - `runner.Spec.OnBash func()`: called (from the pump goroutine, must not block) after each Bash tool_result, failed or not.
  - `type gitwatch.Refs struct { Head string; Branch string; Remote map[string]string /* "origin/main" -> sha */; Local map[string]string }`
  - `func gitwatch.Read(ctx context.Context, dir string) (Refs, error)`: `git rev-parse HEAD`, `git symbolic-ref --short -q HEAD`,
    `git for-each-ref --format=%(refname) %(objectname) refs/heads refs/remotes` (skip `*/HEAD`).
  - `type gitwatch.Change struct { Event string; Branch, Remote, From, To string; Commits int }`
  - `func gitwatch.AgentChanges(old, cur Refs, isAncestor func(a, b string) bool, count func(from, to string) int) []Change`:
    the spec's rules (HEAD moved forward = git_after_commit; a remote-tracking ref moved to a sha that is a local branch tip or
    HEAD = git_after_push per branch; anything else only moves the baseline).
  - `func (t *Team) watchGit(runID string, projectID, taskID int64, dir string, folderID int64) func()`: returns the OnBash
    callback; nil when the project has no enabled After rule. One goroutine per run, fed by a 1-slot channel (coalesces calls).
    While `t.hooks.GitAfterRunning(dir)` it skips; when that turns false it re-reads the baseline. On a Read error it logs once
    per run and stops watching.

- [ ] **Step 1: Write the failing tests**

```go
func TestAgentChangesCommit(t *testing.T) { /* Head a->b, isAncestor(a,b) -> [{git_after_commit, Branch: cur.Branch, From a, To b, Commits 1}] */ }
func TestAgentChangesReset(t *testing.T) { /* Head a->c, not ancestor -> nothing */ }
func TestAgentChangesPush(t *testing.T) {
	// Remote origin/main x->b, Local main=b -> [{git_after_push, Branch main, Remote origin, From x, To b}]
	// Remote origin/dev x->z, no local tip z (a fetch) -> nothing
	// Remote ref deleted -> nothing
}
func TestWatchNotARepo(t *testing.T) { /* gitwatch.Read on a temp non-repo dir -> error; watchGit logs once, fires nothing */ }
func TestOnBashCalled(t *testing.T) { /* feed tracker a Bash tool_use + tool_result: OnBash called once; an Edit result: not */ }
func TestWatchGitEndToEnd(t *testing.T) {
	// temp repo + bare remote; fake HookSink records Git events; baseline; commit in the repo; call the callback ->
	// one git_after_commit; push; callback -> one git_after_push for the branch
}
```

- [ ] **Step 2: Run them to see them fail**

Run: `go test ./internal/gitwatch/ ./internal/runner/ ./internal/team/ -run 'AgentChanges|Watch|OnBash'`
Expected: FAIL.

- [ ] **Step 3: Implement.** Wire it only for runs on a task (`taskID != 0`) and only when `card == nil` (no brainstorm runs),
in run.go next to the hook commands. isAncestor = `git merge-base --is-ancestor`; count = `git rev-list --count from..to`.

- [ ] **Step 4: Run the tests**

Run: `go test -race ./internal/gitwatch/ ./internal/runner/ ./internal/team/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/gitwatch internal/team/git_after.go internal/team/git_after_test.go internal/runner/runner.go internal/runner/changes.go internal/runner/changes_test.go internal/team/run.go
git commit -m "team: After commit / After push from the agents' git commands"
```

### Task 6: New commits on remote

**Files:**
- Create: `internal/team/git_remote.go`
- Modify: `internal/gitwatch/refs.go` (RemoteChanges), `internal/team/team.go` (start the loop from Run's ticker), `internal/web/devstate.go` + `internal/web/devstate_actions.go` (the bar's fetches call `t.GitFetched`)
- Test: `internal/gitwatch/remote_test.go`, `internal/team/git_remote_test.go`

**Interfaces:**
- Consumes: `store.GitSeen / SetGitSeen`, `hooks.GitEvent`, `devstate.Toplevel`, `devstate.Git`.
- Produces:
  - `func gitwatch.RemoteChanges(seen, cur map[string]string, isAncestor func(a, b string) bool, newCommits func(from, to string) int) []Change`:
    a ref moved with newCommits(from, to) > 0 (commits in from..to not reachable from any local branch:
    `git rev-list --count <to> --not <from> --branches`; for a force-push, from = merge-base) -> git_remote_commits; a new ref
    (absent from seen) -> fires with From "" and Commits = newCommits("", to); a deleted ref -> nothing.
  - `func (t *Team) GitFetched(checkout string)`: compare + fire + SetGitSeen, for every project / folder on that checkout
    (devstate.SameCheckout). Never recorded before -> SetGitSeen only.
  - `func (t *Team) checkRemotes()`: called every minute from team.Run's ticker; fetches due checkouts in a goroutine (one at a
    time per checkout, at most every 10 minutes), then GitFetched; publishes SSE devstate for the folders that changed.

- [ ] **Step 1: Write the failing tests**

```go
func TestRemoteFastForward(t *testing.T) { /* seen origin/main a, cur b, newCommits 2 -> one change Branch "main", Remote "origin", Commits 2 */ }
func TestRemoteOwnPush(t *testing.T) { /* moved, newCommits 0 -> nothing */ }
func TestRemoteForcePush(t *testing.T) { /* not ancestor, newCommits 1 -> one change Commits 1 */ }
func TestRemoteDeleted(t *testing.T) { /* in seen, not in cur -> nothing */ }
func TestGitFetchedFirstTime(t *testing.T) { /* never recorded -> no event, GitSeen recorded */ }
func TestGitFetchedEndToEnd(t *testing.T) {
	// clone of a bare remote; a rule git_remote_commits Branch "main"; GitFetched (records); push a new commit from a second clone;
	// git fetch in the first; GitFetched -> one Git event with Commits 1; GitFetched again -> nothing
}
func TestCheckRemotesOnlyWithRules(t *testing.T) { /* a project without an enabled remote rule is never fetched (fake fetch counter) */ }
```

- [ ] **Step 2: Run them to see them fail**

Run: `go test ./internal/gitwatch/ ./internal/team/ -run 'Remote|GitFetched'`
Expected: FAIL.

- [ ] **Step 3: Implement.** Instruction rules of this event go to the root lead (Manager.Git with TaskID 0). Team gets a
`gitFetch func(dir string) error` field (default devstate.Git fetch --quiet --prune, 1 min timeout) so tests can count calls.

- [ ] **Step 4: Run the tests**

Run: `go test -race ./internal/gitwatch/ ./internal/team/ ./internal/web/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/gitwatch internal/team/git_remote.go internal/team/git_remote_test.go internal/team/team.go internal/web/devstate.go internal/web/devstate_actions.go
git commit -m "team: New commits on remote"
```

### Task 6b: New version (new tags on the remote)

**Files:**
- Modify: `internal/gitwatch/refs.go` (ParseLsRemoteTags, TagChanges), `internal/team/git_remote.go` (checkTags), `internal/team/git_after.go` (after a Bash result whose command runs `git push`, call checkTags for the folder)
- Test: `internal/gitwatch/tags_test.go`, `internal/team/git_tags_test.go`

**Interfaces:**
- Consumes: `store.GitSeen / SetGitSeen` (refs stored as `tags/<name>` under the key `<checkout>#tags`, so branches and tags
  are recorded separately), `gitcmd.Parse`, `hooks.GitEvent`.
- Produces:
  - `func gitwatch.ParseLsRemoteTags(out string) map[string]string`: tag -> commit (the peeled `^{}` sha wins over the tag object).
  - `func gitwatch.TagChanges(seen, cur map[string]string) []Change`: new tags, and tags whose sha changed; Event
    `git_new_version`, Branch = tag, To = commit.
  - `func (t *Team) checkTags(projectID int64, checkout string)`: only when a project on that checkout has an enabled
    git_new_version rule; `git ls-remote --tags <remote of the current upstream, else origin>` (1 min timeout); first time =
    record only. Called by checkRemotes (with the fetch), by watchGit after a `git push` result, and by the git bar's push (Task 7).

- [ ] **Step 1: Write the failing tests**

```go
func TestParseLsRemoteTags(t *testing.T) {
	out := "aaa	refs/tags/v1.0
bbb	refs/tags/v1.1
ccc	refs/tags/v1.1^{}
"
	// -> {"v1.0":"aaa", "v1.1":"ccc"}
}
func TestTagChanges(t *testing.T) {
	// seen {v1.0:a}; cur {v1.0:a, v1.1:c} -> one change Branch "v1.1", To "c"
	// seen {v1:a}; cur {v1:b} -> one change (moved); seen {v1:a}; cur {} -> nothing
}
func TestCheckTagsEndToEnd(t *testing.T) {
	// bare remote + clone; rule git_new_version Branch "v*"; checkTags records; tag v1.2 pushed from a second clone;
	// checkTags -> one Git event with Branch "v1.2"; again -> nothing; tag "nightly" -> no event (pattern)
}
```

- [ ] **Step 2: Run them to see them fail**

Run: `go test ./internal/gitwatch/ ./internal/team/ -run 'Tag'`
Expected: FAIL.

- [ ] **Step 3: Implement.** The tag pattern uses `gitcmd.MatchBranch` (tags with `/` work like branches).

- [ ] **Step 4: Run the tests**

Run: `go test -race ./internal/gitwatch/ ./internal/team/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/gitwatch internal/team/git_remote.go internal/team/git_after.go internal/team/git_tags_test.go
git commit -m "team: New version hook event (new tags on the remote)"
```

### Task 7: The git bar's Push runs the rules

**Files:**
- Modify: `internal/web/devstate_actions.go`, `internal/web/server.go` (route), `internal/web/static/js/devbar.js`
- Test: `internal/web/devstate_push_hooks_test.go`

**Interfaces:**
- Consumes: `HookSink.GitBlocking`, `HookSink.Git` (through the team: `t.GitBefore(ctx, ev) (blockedBy, output string)` and
  `t.GitAfter(ev)` thin wrappers), `gitcmd.PushDests` (destination = upstream branch, or the current branch for a first push).
- Produces:
  - POST `/api/projects/{id}/git/{folder}/push` runs the Before push rules first (after the folder guard). Blocked ->
    `200 {ok: false, blockedBy, output, command: ""}`. Success -> After push fired with FROM / TO = the remote-tracking ref
    before / after, then `checkTags` (Task 6b) for the checkout.
  - POST `/api/projects/{id}/git/{folder}/push/stop`: cancels the Before rules of a push in flight on that checkout (404 when
    none).
  - devbar.js: while the push request is pending, the Git panel shows "Running hooks…" with a Stop button (calls push/stop).
    A blocked answer shows "Push stopped by hook <name>" and the output in a `<pre>`, like other action outputs.

- [ ] **Step 1: Write the failing test**

```go
func TestPushBlockedByHook(t *testing.T) {
	// repo with a bare remote; rule git_before_push "exit 1" Branch "" -> POST push -> ok false, blockedBy rule name;
	// the remote's ref did not move
}
func TestPushRunsAfterHook(t *testing.T) { /* rule git_after_push "echo $HOBSTACK_GIT_TO" -> after push a no-task hook run exists with output = new sha */ }
func TestPushStop(t *testing.T) { /* rule "sleep 5"; push in a goroutine; POST push/stop -> push answers blockedBy "(stopped)" fast */ }
```

- [ ] **Step 2: Run it to see it fail**

Run: `go test ./internal/web/ -run Push`
Expected: FAIL.

- [ ] **Step 3: Implement**; the in-flight cancel funcs live in devCache keyed by `devstate.Toplevel(folder)`.

- [ ] **Step 4: Run the tests and check the JS**

Run: `go test ./internal/web/ && cp internal/web/static/js/devbar.js /tmp/devbar.mjs && node --check /tmp/devbar.mjs`
Expected: PASS, no syntax error.

- [ ] **Step 5: Commit**

```bash
git add internal/web/devstate_actions.go internal/web/server.go internal/web/static/js/devbar.js internal/web/devstate_push_hooks_test.go
git commit -m "git bar: Push runs the Before / After push rules"
```

### Task 8: Agents' hook tools and approvals

**Files:**
- Modify: `internal/mcp/server.go` (HookFields + create_hook / update_hook schemas), `internal/team/hook_tools.go`, `internal/team/hook_requests.go`
- Test: `internal/team/hook_tools_git_test.go`, `internal/mcp/server_test.go`

**Interfaces:**
- Produces:
  - `mcp.HookFields` gains `Branch, Folder *string` (Folder = a folder name of the project, "" = any). Schema: `branch`
    ("Git events only: the branch, e.g. main or release/*; empty = any"), `folder` ("Git events only: one of the project's
    folders by name; empty = any"); the `event` description lists the five git events.
  - hookApply maps folder names to ids (unknown name -> error listing the folder names); hookDescription prints `branch X`
    and `folder Y` when set.
  - needsApproval: a change of Branch or FolderID on a command rule needs approval.

- [ ] **Step 1: Write the failing tests**

```go
func TestCreateHookGit(t *testing.T) { /* create_hook event git_before_push, branch main, folder "api", action instruction -> stored with FolderID of "api" */ }
func TestCreateHookGitUnknownFolder(t *testing.T) { /* folder "nope" -> error containing the folder names */ }
func TestNeedsApprovalBranch(t *testing.T) { /* old command rule Branch "" -> new Branch "main" -> true */ }
func TestHookSchemaStable(t *testing.T) { /* create_hook's inputSchema is identical for a project with and without git rules */ }
```

- [ ] **Step 2: Run them to see them fail**

Run: `go test ./internal/team/ ./internal/mcp/ -run 'HookGit|NeedsApprovalBranch|HookSchema'`
Expected: FAIL.

- [ ] **Step 3: Implement.**

- [ ] **Step 4: Run the tests**

Run: `go test ./internal/team/ ./internal/mcp/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/mcp/server.go internal/mcp/server_test.go internal/team/hook_tools.go internal/team/hook_requests.go internal/team/hook_tools_git_test.go
git commit -m "hook tools: git events, branch and folder"
```

### Task 9: Hooks tab: the Git group, filters and Last runs

**Files:**
- Modify: `internal/web/static/js/hooks-logic.js`, `internal/web/static/js/hooks.js`, `internal/web/api_hooks.go` (branch / folderId in the body; GET runs), `internal/web/server.go`, `internal/web/static/app.css` (only new `.hook-runs*` rules; stage only your hunk)
- Test: `scripts/jstest/hooks.test.mjs`, `internal/web/api_hooks_test.go`

**Interfaces:**
- Produces:
  - `GROUP_GIT = "Git"` in hooks-logic.js; EVENTS gains the six git events (New version has `tag: true`: the branch field
    is labelled "Tag", placeholder `v*`, hint "Runs when a new tag (a version) appears on the remote: pushed by an agent, the
    git bar or anyone else.") with `git: true`, `instruction: true`, and hints:
    Before commit "Runs before an agent commits. A failing command stops the commit.", After commit "Runs after an agent
    made a commit.", Before push "Runs before a push to the branch, by an agent or the git bar. A failing command stops the
    push.", After push "Runs after a push to the branch.", New commits on remote "Runs when the remote branch got commits from
    somewhere else (checked every 10 minutes)."
  - `groups()` returns `[GROUP_A, GROUP_B, GROUP_GIT]`; `ruleSummary` adds the branch (or "any branch") and the folder name;
    `validate(rule)` refuses branch / folderId on non-git events and a branch longer than 200; `normalize` drops them there.
  - GET `/api/hooks/{id}/runs` -> `{runs: [HookRun]}` (latest 5, ListHookRunsByHook).
  - The form shows Branch (placeholder `main, release/*`) for git events and Folder (select "Any folder" + the folders)
    when the project has more than one folder. Each git rule's row has "Last runs" (when, exit, duration, a folded output,
    Stop on a running one) refreshed on the SSE `hook_run` event for that hook.

- [ ] **Step 1: Write the failing tests**

```js
test("git events are in the Git group", () => {
  assert.equal(eventOf("git_before_push").group, "Git");
  assert.deepEqual(groups(), [GROUP_A, GROUP_B, "Git"]);
});
test("ruleSummary shows branch and folder", () => {
  assert.match(ruleSummary({ event: "git_before_push", branch: "main", action: "command" }, []), /main/);
  assert.match(ruleSummary({ event: "git_after_push", branch: "", action: "command" }, []), /any branch/);
});
test("validate refuses branch on board events", () => {
  assert.ok(validate({ name: "a", event: "task_created", action: "command", text: "x", branch: "main" }));
});
```

```go
func TestHookRunsRoute(t *testing.T) { /* GET /api/hooks/{id}/runs returns the no-task runs newest first, max 5 */ }
func TestHookBodyBranchFolder(t *testing.T) { /* POST /api/projects/{id}/hooks with branch + folderId round-trips */ }
```

- [ ] **Step 2: Run them to see them fail**

Run: `node --test scripts/jstest/hooks.test.mjs; go test ./internal/web/ -run 'HookRuns|HookBody'`
Expected: FAIL.

- [ ] **Step 3: Implement.**

- [ ] **Step 4: Run the tests, check the JS, take a screenshot**

Run: `node --test scripts/jstest/*.test.mjs && go test ./internal/web/` and `node --check` on copies of hooks.js / hooks-logic.js.
Expected: PASS. Then start the demo instance (`.demo/run.sh start`, port 7788, after `go build -o .demo/bin/hobstack ./cmd/hobstack`),
open a project's Hooks tab with headless Chrome (the scratchpad's cdp.mjs) and check the Git group, the form and Last runs.

- [ ] **Step 5: Commit**

```bash
git add internal/web/static/js/hooks-logic.js internal/web/static/js/hooks.js internal/web/api_hooks.go internal/web/server.go scripts/jstest/hooks.test.mjs internal/web/api_hooks_test.go
git add -p internal/web/static/app.css   # only the .hook-runs rules
git commit -m "Hooks tab: Git events, branch and folder filters, Last runs"
```

### Task 10: Help, CLAUDE.md and the full check

**Files:**
- Modify: `internal/assistant/help/hooks.md`, `internal/assistant/help/git-and-docker.md` (one line pointing to the Git hooks), `CLAUDE.md` (stage only your hunk)

- [ ] **Step 1: Write the help**: the Git group, the six events (New version: the Tag pattern), Branch / Folder, the variables, the gaps (Before does not see
  git inside scripts; the user's own terminal is not seen; remote events lag up to 10 minutes; a commit made while an After
  hook runs is not reported), the git bar's "Push stopped by hook".
- [ ] **Step 2: Add the CLAUDE.md "Done (git events in hooks)" entry** after the project hooks entry, naming the spec and the
  packages (gitcmd, gitwatch), the migration 070, the routes and the env variables.
- [ ] **Step 3: Run everything**

Run: `go vet ./... && go build -race ./... && go test ./... && node --test scripts/jstest/*.test.mjs && GOOS=windows go build ./cmd/hobstack && rm -f hobstack.exe && GOOS=darwin GOARCH=arm64 go build -o /tmp/hs-arm ./cmd/hobstack`
Expected: everything passes (help_test checks the routes the help names).

- [ ] **Step 4: Commit**

```bash
git add internal/assistant/help/hooks.md internal/assistant/help/git-and-docker.md
git add -p CLAUDE.md
git commit -m "Help and notes: git events in hooks"
```
