# Permissions and command rules

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

Done (the packages tool): "Install packages" per agent takes npm install / composer require / pip install / go get
out of the fixed deny (the command rules remain valid); their denials appear in "Needs you" with Allow package installs.
A package install inside a long chained command: the card's detail is the install itself (prompt.PackageCommand), not the
command's first 120 characters, so the button appears. A Write / Edit / MultiEdit / NotebookEdit denial (inside the agent's folder)
of an agent without "write" has "Allow writing files for <agent>" (POST /api/access/{id}/enable-write, team.EnableTool "write":
closes the agent's other write cards and wakes it). A WebFetch / WebSearch denial of an agent without "web" (accessView.canAllowWeb) has
"Allow web on T-N" (in chat: "in this chat"; POST /api/access/{id}/allow-web-task, team.AllowWebForTask: a tool grant, the command_grants
row with prefix "tool:web" (store.AddToolGrant / ToolGrants; CommandGrants skips "tool:" rows), added to the run's tools only for that task
or chat, the agent's web cards there closed) and "Allow web for <agent>" (POST .../enable-web, team.EnableTool "web"); both wake the agent. The task window (task-modal.js) shows every open access
request of the task under the summary (not only need_command cards), decided there with the same buttons.

Done (command rules, spec in docs/superpowers/specs/2026-10-08-foreman-command-rules-design.md): command_rules
(global + per-project override, migration 023), Allow / Ask / Block on prefixes for agents with Shell, the Settings page;
denials on Ask reach Needs you with Allow once (command_grants) / Allow in this project / Block.

Done (grants per task, spec in docs/superpowers/specs/2026-10-09-foreman-task-grants-design.md): a grant from Needs you
(command_grants.task_id, migration 029) holds for all the agent's runs on the task (NULL = chat, until New chat) and goes into
--settings as Bash(prefix:*) in allow ("Allow once" became "Allow "<prefix>" on T-N"); agents without Shell get requests on
a computed prefix (prompt.NoShellRequests / CommandPrefix, access_requests.kind 'command'); Enable Shell / Allow package installs
wake the agent (team.EnableTool); a task with an open access request is not "stuck", does not go to review when the run
stops without report_done and is not re-queued on Stop team / restart; the prompt (howDenied) says the permissions come from
HobStack and the agent does not ask for approvals in chat. No card for the commands that claude allows by itself (cd, ls, cat, head,
tail, grep... verified with claude 2.1.295) and no prefix for interpreters/wrappers or `git -C` (they stay Enable Shell);
`cd dir && git ...` is refused by claude without Shell even with Bash(cd:*). The installs (npm i, yarn/pnpm/bun add, pip3, cargo,
gem, composer install, go install) are in the fixed deny without the packages tool.

Done (read-only chat, spec in docs/superpowers/specs/2026-10-09-foreman-chat-read-only-design.md): a run with no task
(chat, notifications, comments) gets prompt.ReadOnlyTools (no write/packages, git read-only: git-read; shell kept for checks, through the command
rules, Ask requests are chat ones and chat grants go into the run) and the line prompt.ReadOnlyTurn (only commands
that verify: logs, queues, docker exec, tests); the system prompt stays the same (the session continues). Changes are made on a task: the MCP tool
start_task (only in runs with no task) creates a Queued task for the agent, with no stages, empty CreatorID, ByUser for
requests from chat, max 3 in progress (Queued / In progress; the event self_started); with the team stopped the answer says
the task starts at Start team. Comments on the task ask for changes through a follow-up task. The user's comment note is tied to the task (reply + task_id, hidden from chat; a Queued / In progress task's own run takes it); a run with no task whose notes are only replies on one task (team.replyTaskOf, activeRun.replyTask) puts its final text on the task as the agent's comment (unless it called comment_task: activeRun.commented) and keeps it out of chat (runOpts.ReplyTask sets it at start; agentView.replyTaskId = team.ActiveReplyTask, and the chat's "is working" block then shows only "<agent> is answering your comment on T-N", without the run's live text); comment_task is in every agent's tool set (a root had none in chat). Edit/Write denials (and Bash without shell) from runs with no
task do not make access requests. Verified with claude 2.1.295 (agent without shell): Edit, the > redirect, tee and git commit are refused, git log passes.

Done (writes outside the folder): an Edit / Write / MultiEdit / NotebookEdit denial on an absolute path outside the
agent's folder (team.writeOutside) no longer makes an access request in Needs you (the user has nothing to approve), only the denied
event stays on the task; howEdits says that temporary files and test scripts also stay in the agent's folder, not in /tmp or ~/.hobstack.

Done (own files, spec in docs/superpowers/specs/2026-11-05-hobstack-own-files-design.md): an agent deletes without
asking what it created itself (task_changes kind create, in its folder, uncommitted in git): the MCP tool delete_files and, for
a plain `rm` stopped by Ask on files that are only its own, HobStack deletes in its place with no card (team/own_files.go).

Done (commands Claude Code cannot verify): with Bash allowed, claude still refuses (dontAsk = denied) a command it cannot
check, e.g. `rm` in the same command as `bash -c` / `$(...)` (verified with claude 2.1.332; each part alone passes, and with no deny
rules too). For an agent with Shell, a Bash denial that no command rule and no fixed deny explains (team.recordDenials) no longer
makes a card in Needs you (it had only Dismiss and left the task In progress forever): only the denied event; on a task the run's end
puts it back in Queued with a note to split the command or use a script (unverifiedNote, at most maxUnverifiedRequeues = 2 per task,
then the run ends as any run without report_done); in chat a note in the thread. The prompt rule howShellSimple for agents with Shell.

Done (write and shell always on): every agent has the tools write and shell, whatever its row says: store.AlwaysTools,
added by scanAgent / insertAgent / toolsJSON (store.WithAlwaysTools), so the wizard, add_agent, packages and old agents all get them.
Shell still goes through the command rules and the fixed denials; a run with no task stays read-only (prompt.ReadOnlyTools drops
write, changes go through start_task). The UI no longer shows "Write files" / "Shell commands" (ui.TOOLS: packages, git, web), the
Needs you buttons Enable Shell / Allow writing files and POST /api/access/{id}/enable-shell|enable-write are gone. The no-shell branches in team (computed command requests, Enable Shell) are unreachable.

Done (blocked commands a task needs): the MCP tool need_command {command, why} (every run on a task; team/need_command.go) is for a
task that cannot be finished without a command on Block (prompt: the blocked-commands line tells the agent to call it instead of working
around the block, then end the run without report_done). It refuses chat runs and commands no Block rule denies (prompt.DenyingRule); it
records an access request kind "blocked" (store.AccessBlocked, prefix = the Block rule, detail = the command, reason = why; migration 069
adds access_requests.reason) and the event needs_command; the task waits on it like on any open access request. Decisions: Allow on T-N =
an unblock grant (command_grants.unblock, migration 069; store.AddUnblockGrant / UnblockGrants; prompt.DenyPrefixes leaves the Block out
only for that task's runs), Allow in this project = a project Allow rule (closes the project's other cards on the prefix), Keep blocked =
POST /api/access/{id}/dismiss -> team.KeepBlocked (wakes the agent to finish without it or report what is left). UI: access.js "BLOCKED
COMMAND" card (Needs you and, under the summary, in the task window), the card's band "Needs "<prefix>" · blocked" (your-turn-logic),
the status line "Can't go on without "<prefix>", blocked in this project", the bell's row with the three actions.

Done (rules by meaning): a command rule covers what a command does, however it is written (package internal/cmdmatch, pure, tested; on gitcmd.Commands, the quote / heredoc aware tokenizer): rm -r = rm -rf, git -C x push -f =
"git push --force" (also --force-with-lease, +ref), docker compose options, sail / docker exec artisan, wrappers (env, xargs, sudo, bash -c, find -exec, $(...)). prompt.Decision{Rules, Granted, Unblocked, Roots}.Decide: per simple command Block
wins, then the longest rule. An Ask rule has exceptions (cmdmatch.HasExceptions): an rm whose targets can all be made again (node_modules, dist, build, caches, scratch / temp, inside Roots or the temp folder), a local rsync, git clean -n,
migrate:fresh --env=testing; a Block has none. Enforced by a PreToolUse hook on Bash in every run: `hobstack command-check || exit 2` (prompt/command_check.go; the Decision as JSON in HOBSTACK_COMMAND_RULES through Spec.HookEnv; unreadable =
refused); a hook's denial comes in permission_denials like a deny rule's (verified with claude 2.1.358), so recordDenials makes the same cards. Claude's deny list stays under it (BackstopPrefixes: Block, and Ask without exceptions).

Done (what is risky, in words): Settings → Commands lists descriptions (store/dangers.go Dangers: files, data, git, remote, publish, install, admin; own ones "own-<hex>", max 20 a level) with Allow / Ask / Block; danger_rules (migration 085) keeps only changed modes and own texts,
project over global. The agent judges: prompt.DangerTurn (in the turn, not the system prompt, so sessions stay) lists them, and the MCP tool ask_permission {command, danger, effect, why} (every run but brainstorming; team/dangers.go) opens an access request of kind "danger" (detail = the
exact command, prefix = the description's key, effect / reason in the agent's words). Allow = that exact command on the task / in the chat (command_grants "cmd:<command>", Decision.Approved, listed in the turn), Allow in this project = the description's mode there, Don't allow
= KeepBlocked; each wakes the agent. Under it each description has Commands HobStack stops by itself (no language or framework: those are the agent's to judge); such a denial opens the same card. team.EffectiveCommandRules: the global descriptions' commands < global exact commands < the
descriptions the project changed < its exact commands; an exact command on Ask / Block keeps its old card.

Done (a short order is only that): "push it" is not a merge and a push. internal/orders (pure, tested): Read = the user's short messages (6 words) that name or refuse a git step -> the steps left out (push, merge, tag, release; committing is never limited; main / prod / deploy / publish or a longer
message = no limit); Extra = the step a command would add. team/orders.go orderOf: the run's messages, on a task the chat request above it. In every turn (prompt.OrderLine + the order word for word) and in `hobstack command-check` (Decision.Order): refused, no card, the agent offers the step at the end; ask_permission still allows that exact command.
