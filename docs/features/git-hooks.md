# Git events in hooks

Spec: docs/superpowers/specs/2026-12-27-hobstack-git-hooks-design.md, plan: docs/superpowers/plans/2026-12-27-hobstack-git-hooks.md.
Kept apart from hooks.md (project hooks in general) because it came on its own branch; the two can be merged.

## What it does
Six more hook events, in the Hooks tab's **Git** group (hooks-logic.js GROUP_GIT): git_before_commit, git_after_commit,
git_before_push, git_after_push, git_remote_commits (New commits on remote), git_new_version (New version: a new tag on the remote).
Each rule has an optional branch (project_hooks.branch, a pattern: `*` within a segment, `**` across, max 200; gitcmd.MatchBranch /
ValidPattern; for pushes the destination branch, for New version the tag pattern) and folder (project_hooks.folder_id, no FK; a folder
of the rule's project, store.ErrHookFolder otherwise; nil = any). Migration 070: the two columns, hook_runs rebuilt with task_id
nullable + folder + branch, git_seen (checkout, ref, sha) and git_seen_checkouts.

## How each event is caught
- Before commit / Before push (agents): compiled into claude's --settings as PreToolUse, matcher Bash, timeout 1800
  (hooks.ClaudeHooks, store.IsCompiledHookEvent). `hobstack hook-run` (hooks/gitbefore.go) parses the Bash command with
  internal/gitcmd (Parse: quotes, && || ; | & and newlines, VAR=, cd, -C / -c and the other global options; PushDests: refspecs, the
  upstream, --all / --mirror / --branches; tags and deletes give nothing), keeps the targets in the rule's folder and branch, runs the
  command per target in its own process group, with one 1780 s limit for the whole call (killed whole, "Hook <name> took too long"),
  and a guard (hooks/guard_unix.go: this binary again, HOBSTACK_HOOK_GUARD, inside the command's group, holding a pipe from the wrapper)
  that kills the group when the wrapper dies, so Stop / the run's end never leave the command running; redirections (2>&1, > f),
  subshells and heredoc bodies are handled by the parser; any non-zero exit
  becomes exit 2 (claude refuses the call and shows the output). An instruction becomes additionalContext.
- After commit / After push (agents): runner.Spec.OnBash(command) is called after every Bash tool result; team.watchGit (git_after.go,
  runs on a task only, one goroutine per run, stopped at the run's end after one last pending check) reads the agent's folder's refs
  (gitwatch.Read) against one baseline per checkout shared by every run there (Team.gitBases: a change fires once), and
  gitwatch.AgentChangesLog reports HEAD moving forward with a commit entry in HEAD's reflog since the old HEAD (not a pull, checkout,
  merge or reset) and a remote-tracking branch moving to a commit a local branch has with "update by push" as its newest reflog
  entry (not a fetch; a new branch = From ""); without a reflog the refs alone decide. While an After command of the folder runs it
  waits (looking every 250 ms) and re-reads the moment it ends, so a hook's own commit is not the agent's. A Bash command with
  `git push` in it also runs the tag check (a tag-only push moves no branch).
- New commits on remote: team.checkRemotes (every minute in team.Run, never waiting on a comparison: its maps have their own
  remoteMu) fetches each folder a remote or New version rule watches (a rule's folder, or all for "any") at most every 10 minutes (git fetch --quiet --prune), then team.GitFetched compares the remote branches with git_seen
  (gitwatch.RemoteChanges: fires only for commits no local branch has, so our own pushes do not; a force-push counts the new
  commits; the first look only records). The git bar's Fetch and its background fetch call GitFetched too.
- New version: team.checkTags runs `git ls-remote --tags <remote>` (the upstream's remote, else origin) after a push HobStack saw
  (an agent's, the git bar's) and in the 10-minute loop, only when a project on the checkout has a New version rule; git_seen keeps
  the tags under "<checkout>#tags" (one look per checkout at a time); new or moved tags fire (gitwatch.TagChanges).
- The git bar's Push (web/devstate_actions.go pushWithHooks): Before push rules of the destination branch run synchronously through
  hooks.Manager.GitBlocking (POST .../git/{folder}/push/stop cancels them: "(stopped)"); a failure answers {ok: false, blockedBy,
  output} and the panel shows "Push stopped by hook <name>" with the output; after a push that worked, After push runs and the tags
  are checked.

## Runs
hooks.Manager.Git starts the rules of an event (commands in the folder with HOBSTACK_GIT_FOLDER / _BRANCH (or _TAG) / _REMOTE /
_FROM / _TO / _COMMITS, plus the task's variables when there is one); runs with no task have task_id NULL, write no task event
(a failure is logged), emit SSE hook_run {projectId, hookId, runId}, and Recover skips them. An instruction goes to the task's
assignee (noteOnTask) or, with no task, to the root lead (HookNotifier.NoteToRoot). GET /api/hooks/{id}/runs = the latest 5; the
Hooks tab shows them as "Last runs" under each git rule (Stop on a running one), refreshed on hook_run.

## Agents
create_hook / update_hook take branch and folder (a folder name; one fixed schema, the git events in the enum). A change of branch or
folder on a command rule needs the user's approval, like any trigger change; changing the event away from git drops both.

## Gaps (by design)
Before rules read the command line only (git inside a script is not seen); the user's own terminal is not seen; a commit made while
an After command of the folder runs is not reported; only the agent's own folder is watched for After events; remote events lag up
to 10 minutes.
