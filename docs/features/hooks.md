# Project hooks

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

Done (live Claude Code hooks): `hobstack hook-run` reports each group A command it runs (hooks/report.go): the rule file now carries id + name, the run's HookEnv adds HOBSTACK_AGENT_ID and HOBSTACK_HOOK_REPORT (<base>/api/hook-report/<per-process secret>), and the wrapper reads claude's input (tool_name), POSTs /start {ruleId, name, event, tool, projectId, agentId, taskId} -> {key} and /end {key, exit, ms, stderr tail 2 KB}, each with a 300 ms timeout (no answer = the hook runs as before). team/claude_hooks_live.go keeps the running ones in memory (dropped after 30 min, max 200), publishes them only after 500 ms (SSE hook_live {projectId, live}; GET /api/projects/{id} claudeHooks), and on a non-zero exit writes a task event kind hook ("Hook Lint failed (PostToolUse Edit) · exit 1 · 3.2s: <last stderr line>"; exit 2 = blocked <tool> / kept the agent going / gave the agent feedback) or a delivered chat row for a run with no task. UI: hooks-logic.js hookLabel(task, live) shows "Hook: <name> running…" on the card (no Stop; a board hook's run wins), liveHookText the pill in the chat's "is working" block; hook_live redraws without a reload.

Done (default hooks): new projects (CreateProject / CreateProjectWithTeam, so the form and the wizard) start with store.DefaultHooks (store/default_hooks.go), inserted in the creation transaction, off (the user turns it on per project), created_by NULL (the user's): "Document new endpoints on Done" (entered_column done, instruction: when the task added or changed HTTP endpoints, one documentation/<route-path>.md per path, framework-agnostic; generalized from the SelfAWB Admin project's rule). Only with Store.DefaultHooks on (set in cmd/hobstack main), so test stores start with no rules. Existing projects are not touched.

Done (project hooks, spec in docs/superpowers/specs/2026-12-14-hobstack-project-hooks-design.md): per-project rules "on event X, do Y",
managed from the project's Hooks tab, next to Memory (#/p/<id>/hooks) and by agents from chat through the MCP tools list_hooks / create_hook / update_hook / delete_hook (team/hook_tools.go, every agent of the project; list in any run, changes only in a run started from a user message in chat, requestOf, Full autonomy does not count; columns by name (Queued, In progress, Review, Done, a stage name, any) mapped to keys; update merges the given fields; project_hooks.created_by, migration 057, set by agents, NULL = the user, kept on update; the tab shows "Created by <agent>" (hooks-logic authorLabel); an agent change publishes the SSE event hooks. A COMMAND rule never goes live on an agent's word: create_hook with a command, or an update that makes an enabled rule run a new command / event / matcher / columns (or any change of a command rule's text / trigger even while it is off, or an instruction turned into a command) becomes a hook_requests row (migration 058, store/hook_requests.go, team/hook_requests.go, max 5 open, a new request for the same hook, or for a new rule with the same name, replaces the agent's; it keeps the hook's updated_at, and approving after the hook changed = 409; approve is one transaction, store.ApplyHookRequest; deleting the agent closes its hook and MCP requests) and the tool answers "Sent to the user for approval in Needs you"; the card (hook-requests.js, the bell row "hk:<id>", notify key hk:) shows the exact command; POST /api/hook-requests/{id}/approve re-checks (400 / 409 if the hook was deleted) and creates or updates the rule (created_by = the agent), /decline; the agent gets a note and wakes; Full autonomy does not skip it. Instructions, renames, disabling and delete apply at once; changing the event drops the filters it does not use; a stage named like a standard column wins over it); max 50 per project, name 1-60, text 4000; project_hooks +
hook_runs, migration 056, tasks.hook_failed; store/hooks.go, store.CheckHook returns every problem in one error). Action = command (a
shell command) or instruction (a text for the agent). Events A (Claude Code, in every run of the project's agents, chat included, and in
no other run: PreToolUse, PostToolUse with a tool matcher; Stop, SessionStart, UserPromptSubmit; PreCompact command only, unverified)
are compiled into the `hooks` key of the inline --settings (prompt.HookCmd, team/claude_hooks.go); each goes through the wrapper
`hobstack hook-run <file>` (cmd/hobstack, handled first in main: no server, no data dir), where the rule file is
<data>/projects/<pid>/hooks/<rule id>.json written by hooks.ClaudeHooks (atomic, stale files of deleted rules removed). The wrapper
runs a command through sh -c (in claude's process group, no Setpgid, so it dies with the run) / cmd /S /C "<command>" with stdin passed and strips every permissionDecision except deny (and the legacy approve), so
a hook never widens permissions; an instruction prints the event's JSON (Stop prints nothing when stop_hook_active); a missing
rule file = exit 0. The run gets the env through runner.Spec.HookEnv (appended to the inherited environment, never replaces it, unlike Env
which carries the account): HOBSTACK_PROJECT, _PROJECT_NAME, _AGENT and, on a task, _TASK / _TASK_ID; the A commands inherit the whole run environment, CLAUDE_CODE_OAUTH_TOKEN
included on projects with their own account; HobStack sets no timeout (claude's default hook timeout applies); changing A rules does not
touch the system prompt, so sessions continue. Events B (on tasks, run by internal/hooks, Manager): task_created, report_sent,
sent_back, needs_you (blocked, user decides, a task question, a new access request), run_failed (error or account error; not a user
Stop, restart, or the unverified-command re-queue), before_move (from / to column, any or one) and entered_column; a move is a change
of the board column (store.BoardColumn) from any path, through team.saveTask (the one place that calls SaveTask), which tells the
Manager (team.HookSink). A command runs (sh -c in its own process group / cmd /S /C) in the assignee's folder (the first folder when unassigned; no folder = the run
fails "could not start: project folder not found") with HOBSTACK_PROJECT / _PROJECT_NAME /
_TASK / _TASK_ID / _TASK_TITLE / _AGENT / _EVENT and, on moves, _FROM / _TO; exit != 0 changes nothing but the label; no time limit; at most 4 B
commands at once per project (more wait in order, "Hook waiting"), output tail 256 KB, SSE `hook` {taskId, runId, chunk} at most every
250 ms. An instruction is a note on the task to the assignee (`Project hook "<name>": <text>`; no assignee = the event "instruction
skipped"), sent after the move; a before_move rule with only instructions holds nothing. The hold: the task is saved at once, but
while its before_move commands run the board draws it in the column it came from (Manager.Held / View.HeldColumn), Reconcile starts no
run on it (a task that was saved Queued -> In progress while held gets its run once released: Team.lateStart, Reconcile step 1b runs
before step 1 and the agent takes no other queued task meanwhile; Stop task on it = Queued + stopped, through saveTask) and delivers no note tied
to it (report / review / decider notes carry the task id through noteOnTask), the stuck detector skips it, and new moves are
refused with "a hook is running on T-N" (MoveTask, assign, decide, accept / send_back / report_done, review tools, AcceptBlocked /
Unblock); further transitions of the task queue in order, then the entered_column hooks start (and the instruction notes go) only while the
task is still in that column (a save that bypassed the hooks, e.g. Stop team's requeue, skips them) and the project is kicked. A failed,
stopped or interrupted B command sets tasks.hook_failed (red "Hook failed: <name>" on the card, " · hook <name> failed" in the status
line) until the task's next move clears it. Stop task and Delete call Manager.StopTask (every live run, queued transitions dropped);
Stop hook = POST /api/hook-runs/{id}/stop (process group kill); Stop team does not touch hooks. At restart Manager.Recover marks
the runs interrupted (event "Hook <name> · interrupted", nothing fires, nothing held); KillAll runs only before exit / Reexec;
Manager.Busy() > 0 keeps the automatic update waiting (cmd/hobstack autoUpdate), while a manual update or Quit kills the hooks
(interrupted). Every run is in hook_runs and in the task history (task_events kind hook, "Hook <name> · exit 0 · 3m 12s"). API: GET/POST
/api/projects/{id}/hooks, PUT /api/projects/{id}/hooks/order {ids}, PUT/DELETE /api/hooks/{id} (PUT = full replace), GET
/api/tasks/{id}/hooks (the runs, with the live tail of running ones and `command` = the rule's current command, "" if deleted), POST /api/hook-runs/{id}/stop; the tasks carry `hook` {heldColumn,
running, waiting} and `hookFailed`; the SSE event `hooks` {projectId} on rule changes. UI: the Hooks tab of the project page (hooks.js, refreshed by the page's own stream on "hooks" events; old #/p/<id>/edit?tab=hooks links redirect there;
hooks-logic.js tested: grouped by event, on / off, add / edit, the tool matcher as ticks with a short description per tool (MATCHER_TOOLS, parseMatcher / joinMatcher; names or patterns not in the list stay in an Other field), drag to reorder within an event, a warning on commands), the card labels
(teal "Hook: <name> running…" with a spinner and a Stop (confirm, POST stop; no modal, no drag), "Hook waiting", red "Hook failed") and
the Hooks tab of the task modal (task-hooks.js: output, the command, Stop hook; /hooks re-read only for the open task's events, one request
at a time, >= 500 ms apart), the notice "Moving to <column> - waiting for hook <name>"); board-move.js refuses drags of a held task. Verified with claude 2.1.345 (haiku, -p, dontAsk, --setting-sources user): PostToolUse command ran after Write with the env;
SessionStart and UserPromptSubmit instructions reached the model; PreToolUse exit 2 denied an allowed `echo`; a PreToolUse command that
printed allow (stripped) left a settings-denied `rm` denied; a Stop instruction made the agent continue once, no loop; an empty matcher is accepted.

Done (agents know the hooks; the live address): every turn lists the enabled hooks on tasks and git (team/deployed.go hooksTurn, max 12; not Claude Code's own events), the deploy named as such, so nobody asks the user to do by hand what a hook does. hooks.Deploys (hooks/deploy.go, tested) = "deploy" in the name or
command, ssh with git pull / compose up / a restart, or a deploy program. Such a command ending with exit 0 -> Notifier.Deployed: with no address known, a question of HobStack's own in the root lead's name (run_id store.DeployQuestionRun; once per project, seeds "deploy-address:<pid>"; also with Full autonomy; a dismissal starts no run); the
answer's address is saved as the memory entry deploy.address and the lead tests there. Known = HobStack opens it after each deploy (5, 20, 45 s; no model), and only a 5xx / 404 / no answer goes to the root lead.
