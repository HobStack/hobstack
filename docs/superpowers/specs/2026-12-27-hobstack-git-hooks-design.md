# Git events in project hooks (commit, push, new commits on remote)

Status: approved by the user on 2026-12-27 (push rules match the destination branch).

## Why

Project hooks react to Claude Code tool events and to task events, but not to git. The user wants rules such as
"before an agent pushes, run the tests and stop the push if they fail", "after a commit, update the changelog" and
"when someone else pushes to main, tell the lead to pull and check". Today the only way is a PreToolUse rule on Bash
whose script greps the command itself: it fires on every Bash call, never sees the git bar's Push button, and cannot
see pushes made elsewhere.

## Goals

- Five new hook events in the project's Hooks tab (and in the agents' create_hook / update_hook):
  - **Before commit** and **After commit**: commits made by the project's agents.
  - **Before push** and **After push**: pushes made by the project's agents and by the git bar's Push button.
  - **New commits on remote**: a branch on the remote got commits this checkout did not have (someone else pushed,
    a PR was merged on GitHub, the user pushed from another machine).
  - **New version** (added by the user on 2026-12-27): a new tag appeared on the remote, pushed from HobStack (an agent,
    the git bar) or from anywhere else.
- A failing Before rule stops the commit / push, and the agent (or the git bar) sees the hook's output as the reason.
- Filters: the branch (exact name or a glob such as `release/*`; empty = any) and the folder (one of the project's
  folders; empty = any).
- Both actions work: command (a shell command) and instruction (a text for the agent).

## Non-goals

- Commits and pushes the user makes in their own terminal or IDE. HobStack does not see them. Installing real git
  hooks in the user's repositories (.git/hooks or core.hooksPath) would catch them, but it changes how the repo
  behaves outside HobStack and fights tools such as husky. It is a possible later opt-in, not part of this design.
- GitHub events (PRs, reviews, CI, issues). They come later, through `gh`, as their own design.
- Pull, merge, branch switch and conflict events. They are listed for later.

## Anti-goals

- A git event must never fire in a loop: a hook that commits (a changelog) must not trigger After commit again.
- A hook must never make a push or a commit happen that would not have happened otherwise. It can only stop one or
  react to one.
- The remote check must not fetch repositories nobody asked to watch.

## Approaches

1. **Watch the commands and the refs (chosen).**
   - Before: a PreToolUse rule on Bash, compiled like the other group A rules, whose wrapper first checks that the
     command really runs `git commit` / `git push`. For the git bar, HobStack runs the Before rules itself, before
     its own `git push`.
   - After: HobStack compares the checkout's refs (HEAD and the remote-tracking branches) after each Bash call of an agent,
     and after the git bar's push.
   - New commits: HobStack's own periodic fetch.
   - It builds on what already exists (group A wrapper, the runner's tool results, the git bar's devstate) and
     touches nothing in the user's repositories. Cost: Before sees only git commands written directly in the Bash
     command, not those inside scripts (`npm run release`). After sees everything, through the refs.
2. **Real git hooks only for the agents' processes**: core.hooksPath set through GIT_CONFIG_COUNT in the agents'
   environment, pointing at HobStack's own pre-commit / post-commit / pre-push scripts that then call the repository's
   own hooks. It catches every commit and push of an agent, scripts included. Rejected: git has no post-push hook,
   so After push would still need ref watching; overriding core.hooksPath means re-implementing how git finds and
   runs the repository's own hooks (husky, lefthook, .git/hooks) on every OS, and a mistake there silently disables
   the user's own checks.
3. **Install hooks in the repositories (.git/hooks)**: catches the user's terminal too. Rejected for now (non-goal
   above): it changes the user's repositories.

## Design

### Events and filters

| Event key | Label in the UI | Filters | Can block |
|---|---|---|---|
| `git_before_commit` | Before commit | folder, branch | yes |
| `git_after_commit` | After commit | folder, branch | no |
| `git_before_push` | Before push | folder, branch | yes |
| `git_after_push` | After push | folder, branch | no |
| `git_remote_commits` | New commits on remote | folder, branch | no |
| `git_new_version` | New version | folder, tag | no |

- New columns on project_hooks (one migration): `branch` (text, "" = any; a glob with `*` matching within a path
  segment and `**` across segments) and `folder_id` (NULL = any folder of the project). store.CheckHook refuses them on
  other events and refuses an unknown folder, like it does for `matcher` / `column` today.
- For commits "the branch" is the current branch of the checkout (a detached HEAD matches only an empty filter).
- For pushes it is the **destination** branch on the remote (decided by the user): `git push origin HEAD:main` from
  `feature-x` is a push to `main`. A push that updates several branches fires once per matching branch.
- For a remote event it is the remote branch's name without the remote (`main`, not `origin/main`).
- For New version the same `branch` column holds the **tag** pattern (labelled Tag in the UI, e.g. `v*`; "" = any tag).
- Tags are not branches: pushing tags fires no push rule (`--tags` alone is ignored, `--follow-tags` only adds the branches).
- The Hooks tab gets a "Git" group with these events. The rule form shows Branch (a text field with the hint
  `main, release/*`) and Folder (a select, shown only when the project has several folders).

### Environment of a command

The existing variables (HOBSTACK_PROJECT, _PROJECT_NAME, _EVENT, and on a task _TASK / _TASK_ID / _TASK_TITLE / _AGENT)
plus:

- `HOBSTACK_GIT_FOLDER`: the checkout's path. It is also the working directory.
- `HOBSTACK_GIT_BRANCH`: the branch (for pushes, the destination branch).
- `HOBSTACK_GIT_REMOTE`: the remote (`origin`), for push and remote events.
- `HOBSTACK_GIT_FROM` / `HOBSTACK_GIT_TO`: the old and new commit. After commit = HEAD before / after. After push =
  the remote-tracking branch before / after. Remote = the remote branch before / after the fetch. Empty on Before events.
- `HOBSTACK_GIT_TAG`: the tag (New version only; TO = the commit it points to, FROM empty).
- `HOBSTACK_GIT_COMMITS`: how many commits are in FROM..TO (After and remote events only).

### Before commit / Before push (agents)

- The rule compiles into the inline --settings as a PreToolUse hook with matcher `Bash`, like the other group A rules.
  The rule file carries the git event and its filters.
- `hobstack hook-run` reads claude's input and parses `tool_input.command`. It splits the command on `&&`, `||`, `;`,
  `|` and new lines, skips leading `VAR=value` assignments, and finds `git` followed by its global options (`-C <path>`,
  `-c <k=v>`, `--git-dir`, `--work-tree`...) and the subcommand. Only `commit` / `push` count, and only when the
  rule's filters match: the folder is the `-C` path, else the hook's cwd. For a commit the branch comes from
  `git symbolic-ref` there.
- Push destinations (`git push [options] [<remote> [<refspec>...]]`):
  - no refspec: the current branch's upstream branch name when it has one, else the current branch's name (what
    push.default simple / current do; other push.default values are treated the same, a documented approximation);
  - `<src>:<dst>` / `+<src>:<dst>`: dst, with `refs/heads/` stripped; `<src>` alone: the same name as src, and `HEAD`
    means the current branch;
  - `:<dst>` and `--delete` (deletions) match nothing;
  - `--all` / `--mirror`: every local branch;
  - options that take a value (`-o` / `--push-option`, `--repo`, `--receive-pack` / `--exec`) are skipped with it;
    `--repo=<r>` names the remote. A refspec with a glob or `refs/tags/` matches nothing.
  The Before rules run once per matching destination; the first that fails blocks the whole command. When nothing matches, the wrapper exits 0 at once and prints nothing.
- Command action: any non-zero exit becomes exit 2 (claude blocks the tool and shows stderr to the agent), so "the
  tests failed" stops the push without the user knowing claude's exit-code rules. The hook's stderr tail goes into
  the report, as today.
- Instruction action: printed as additionalContext (the agent reads it before the command runs; nothing is blocked).
- Timeout (my call): claude treats a timed-out hook as a non-blocking error, which would let the push through. The
  compiled settings give git Before rules `timeout` 1800 s, and the wrapper has its own timer at 1780 s that kills the
  command and exits 2 with "Hook <name> took too long", so a timeout always blocks.
- Known gap, written in the help page: a commit or push inside a script or alias is not seen by Before rules. After
  rules still see it.

### Before push (the git bar)

- POST /api/projects/{id}/git/{folder}/push first runs the matching Before push command rules, one after another, in
  the folder, with the same environment, the bar's way (sh -c / cmd /S /C, its own process group).
- A non-zero exit refuses the push. The answer is `{ok: false, blockedBy: "<rule name>", output: <tail>}` and the Git
  panel shows "Push stopped by hook <name>" with the output.
- While they run, the panel shows "Running hook <name>…" with Stop (kills the hook, cancels the push). There is no time
  limit, as for the other task hooks.
- Instruction rules are skipped here: there is no agent to read them.
- The folder guard (an agent working there = 409) is checked before the hooks run.

### After commit / After push (refs watching)

- During a run on a task, after each Bash tool result (the runner already pairs tool_use with tool_result), team
  reads in the agent's folder HEAD and every remote-tracking branch (`git for-each-ref refs/remotes` plus
  `git rev-parse HEAD`, a few ms; GIT_OPTIONAL_LOCKS=0). It compares them with the values it read at the run's start or at the previous check.
  Only projects that have an enabled After rule pay for this.
  - HEAD moved to a commit that has the old HEAD as an ancestor, with at least one new commit: After commit (FROM =
    the old HEAD). A HEAD that moved elsewhere (reset, checkout, rebase) only updates the baseline.
  - A remote-tracking branch moved to a commit that is the tip of a local branch (or HEAD) at the check: After push for
    that branch, one event per branch. A ref that moved to a commit no local branch has came from a fetch, not a push,
    and only updates the baseline (the remote check below sees it). Deleted refs only update the baseline.
- The git bar's push fires After push on success for its destination (the upstream branch, or the current branch for a
  first push), with the remote-tracking branch before / after; its Before rules match that same destination.
- The commands run as group B commands: on the task when the run is on one, through the same Manager (its queue, its
  4-at-once limit, the hook_runs row, the task history, the card label "Hook: <name> running…"). An instruction is a
  note on the task to its assignee. Bar pushes have no task: see "Runs without a task".
- No loop (my call): while an After command of a folder runs, the refs check for that folder pauses; when the last one
  finishes, the baseline is read again, so a commit made by the hook is never reported as the agent's. Known gap: a
  commit or push the agent makes in that same window is not reported either. It is rare (the agent usually waits for
  its own command) and written in the help page.
- Chat runs are read-only (git read-only), so they never commit or push. They are not watched.

### New commits on remote

- A loop in team (every minute it checks what is due): for each project with an enabled `git_remote_commits` rule,
  each matching folder with a remote is fetched (`git fetch --quiet --prune`) at most every 10 minutes. The same
  checkout is fetched once even when it is shared by several projects or folders. Fetch is never held by the folder
  guard, as today.
- The remote branches are compared with the last seen ones, kept in a table `git_seen` (checkout, ref, sha) so a
  restart does not fire again. On the first look at a checkout HobStack records the refs without firing.
- A ref that moved forward (the old sha is an ancestor) with commits not reachable from any local branch fires the
  event for each rule whose branch filter matches (FROM / TO / COMMITS set). A force-push (not a fast-forward) also
  fires, with COMMITS = the new commits only. A deleted ref is forgotten silently.
- Our own pushes do not fire: `git push` already moves the local remote-tracking ref, so the next fetch finds nothing
  new.
- The git bar's own fetches (the button and the panel's background fetch) feed the same comparison, so whoever fetches
  first fires the event, once. git_seen is updated by every fetch of any checkout, rule or not, so a rule added later
  does not fire on commits that were already there.
- A checkout shared by several projects (my call): one comparison, and each project's matching rules fire.
- Instruction action: a note to the project's root lead (a chat note, so the lead decides; it can call start_task).
  Command: runs in the folder, see "Runs without a task".
- After a fetch that changed refs, the SSE event devstate goes out, so the git bar's ↓N updates.

### New version

- The tags on the remote are read with `git ls-remote --tags <remote>` (peeled `^{}` lines give the commit), only for
  checkouts of projects with an enabled `git_new_version` rule. When: right after every push HobStack sees (an agent's
  Bash command that runs `git push`, once its result comes back, and the git bar's push), and in the remote loop (every 10
  minutes, with the fetch).
- The tags are compared with the ones last seen (git_seen, refs `tags/<name>`); each new tag that matches a rule's pattern
  fires once. On the first look HobStack records them without firing. A deleted tag is forgotten; a tag moved to another
  commit fires again.
- Instruction action: a note to the root lead. Command: runs in the folder, no task (see below).

### Runs without a task

Bar pushes and remote events have no task. hook_runs.task_id becomes nullable (a table rebuild in the same migration).
They go through the same hooks.Manager (my call), with task id 0 stored as NULL: they share the project's
4-at-once limit and Recover, and skip everything task-only (the hold, queued transitions, hook_failed, the task
history). The migration adds an index on hook_runs(hook_id, id) for "Last runs". These runs:

- show in the Hooks tab, under each git rule, as "Last runs" (the latest 5: when, exit, duration, output in a fold, Stop
  on a running one);
- count in the project's 4-at-once limit, are stopped by Stop hook (POST /api/hook-runs/{id}/stop), and are marked
  interrupted at restart like the others;
- on failure, write a log line and show red in "Last runs". They add nothing to Needs you or the bell, which stay
  for things that wait on the user.

### Agents and approvals

- list_hooks / create_hook / update_hook accept the new events, `branch` and `folder` (a folder by name). The rules
  that already apply hold: a command rule from an agent goes through hook_requests and the user approves it in Needs
  you; instructions apply at once.
- The tool schemas gain the two optional fields (one schema for every caller, as the conventions require).

### Help and docs

- internal/assistant/help/hooks.md: the Git group, the five events, the filters, the variables, the gaps (Before does
  not see scripts; the user's own terminal is not seen; remote events lag up to 10 minutes).
- CLAUDE.md: a "Done (git events in hooks)" entry once built.

## Left to the builder

- The exact glob implementation (path.Match per segment plus `**` is enough).
- The exact UI copy of the form's hints, within the labels above.
- Whether the refs check reuses gitsnap's code or devstate.Git.
- How "Last runs" is fetched (a new GET /api/hooks/{id}/runs, or carried in GET /api/projects/{id}/hooks).
