# HobStack (formerly foreman, initially agentdash)

Local, personal tool (NOT SaaS) for controlling Claude Code agents.
A single Go binary installed on the machine; UI in the browser at 127.0.0.1:7777.
The author is a senior PHP/Laravel developer, a beginner in Go: simple, idiomatic code, commented where it is not obvious.

## Decisions made
- Go instead of Laravel/FrankenPHP: a single binary, a natural daemon, goroutines for streaming.
- Claude Code CLI headless (`claude -p --output-format stream-json --verbose --resume <sid>`), not the Agent SDK.
  The turn goes to `claude -p` on stdin (runner.Spec.Prompt), never as an argument: Windows caps a command line at 32767 characters
  (CreateProcess: "The filename or extension is too long"), and an agent with many queued notes went over it on every Start team. Verified with claude 2.1.345.
- Agents live in SQLite (~/.hobstack/hobstack.db), per project. Each runs in its own folder (cwd) and writes only there.
- The team is a hierarchy (a graph on the canvas): each agent has a lead (`parent_id`) or is a root (talks to the user).
  An agent with no lead can also be unlinked (`detached`): it does not work and gets no messages until you link it on the canvas.
  An agent with a direct team is a lead; a sub-lead breaks the task it received into sub-tasks and reports it upward.
  Optionally, an agent has a reviewer (`reviewer_id`): the work goes first to the reviewer, then to the lead who created the task.
- Orchestration through MCP: the app is an MCP server (/mcp/<token>); leads create and decide tasks, agents with a lead report,
  reviewers approve or reject. Scheduler in internal/team.
- Permissions only from the app: inline --settings + --setting-sources user + --permission-mode dontAsk (without it, in -p a tool
  that is not allowed blocks the run forever, verified with claude 2.1.285); fixed deny on TaskCreate/TodoWrite/Agent; risky actions (git push, sudo, rm -rf...) come from the command rules (Settings + project, Allow/Ask/Block).
- The app's name is config.AppName ("hobstack", shown as config.DisplayName "HobStack"), easy to change.
- Live output through SSE (not websockets). UI: HTML + vanilla JS, embedded with `embed`.
  The project's stream sends a ping every 15 s as an event ({"type":"ping"}, not a comment); workspace.js reopens it
  and reloads everything (resync) after 45 s with nothing (also checked on visibilitychange / online). A subscriber with a full buffer is
  removed by events.Hub (channel closed, the stream ends, the browser reconnects), no longer losing events silently.
- No Docker at runtime; Docker only for dev if needed.
- A single active run per agent. Stop kills the whole process group.
- In -p, claude does not exit after "result" while it has a command in the background (dev server): the runner stops it (SIGKILL on
  its group, the background command has its own group and stays) after runner.AfterResultGrace (10 s); the run stays done.
- Listens only on localhost, no authentication.
- Preference: minimal dependencies. SQLite through modernc.org/sqlite (pure Go, no CGO).

## Status
Done (slice 1, spec in docs/superpowers/specs/2026-09-29-foreman-slice1-design.md): projects, teams,
orchestration through MCP, live board, chat per agent, SQLite.
Done (teams as a graph, spec in docs/superpowers/specs/2026-09-29-foreman-team-graph-design.md): hierarchy with several
roots and sub-leads, reviewer per agent, canvas editor.
Done (wizard, spec in docs/superpowers/specs/2026-09-30-foreman-setup-wizard-design.md): "New project" (the AI wizard; since
2026-12-16 the only way Projects offers to create one: the hand-filled form #/new still opens from its address, unlinked):
a Claude analyst (read-only) reads the folder and proposes the project and the team through the MCP tool propose_setup;
the user edits the proposal and creates everything in one transaction. Package: internal/setup.
The analysis runs in the background (sessions only in memory): it appears on Projects as a card (Analyzing / Ready / Failed), reopened through #/setup/<id>.
Done (folders, spec in docs/superpowers/specs/2026-09-30-foreman-multi-folder-design.md): a project has one or more
folders (table project_folders; the first is the default). Each agent works and writes in its own folder (agents.folder_id,
NULL = the first), reads the rest through --add-dir. The wizard proposes teams and context per folder.
Done (wizard per folder, spec in docs/superpowers/specs/2026-09-30-foreman-folder-setup-design.md): "Set up agents with AI"
on a folder of an existing project; the analyst proposes the folder's context and new agents under an existing agent,
added with store.AddAgents.
Done ("Needs you", spec in docs/superpowers/specs/2026-09-30-foreman-needs-you-design.md): the MCP tool ask_user;
open questions appear on the project, on the card, in chat and on the agent; the answer wakes the agent and puts the task back in
the queue (a task that waits for an answer is not re-queued on Stop team / restart).
The question text is drawn as markdown (questions.js qText); question-logic.js structureQuestion (tested) first turns plain "(1) ..." lines into a numbered list and short "Label: text" lines into a bold label opening a paragraph, and ask_user's description asks for that shape.
Questions live in Needs you and on their task, not in chat: a task question leaves no chat row, is answered in the task modal (the
question box replaces the comments form) and its answer note (reply + task_id) is hidden from chat. A question asked in chat
(no task) leaves only the short "Asked you" row; answering it creates a Queued task for the agent (team/question_task.go
taskFromQuestion: title = the first line, ByUser, the last chat message as "requested", "asked" + "answered"; the question is tied to
it), the answer note goes on that task, and POST /api/questions/{id}/answer returns {taskId, taskRef} (toast "continues on T-N").
Done (chat in the wizard, spec in docs/superpowers/specs/2026-09-30-foreman-wizard-chat-design.md): at step 3, the panel
"HobStack" resumes the analyst's session (--resume) and changes the proposal on request, with Undo.
Done (blocked tasks, spec in docs/superpowers/specs/2026-10-01-foreman-stuck-tasks-design.md): a check every 1 min;
a task that has not moved for 5 min (a decision at an idle agent or In progress with no run) is pushed automatically once, then appears in
"Needs you" with Nudge again / Open <agent>. An answer to the deciding agent's question starts its time again (stuckClock): it is nudged once more before the user is told.
Done (task modal, spec in docs/superpowers/specs/2026-10-01-foreman-task-modal-design.md): history per task
(task_events) recorded on all paths; compact card on the board and a modal with description, history, hidden report and actions.
Done (full autonomy, spec in docs/superpowers/specs/2026-10-01-foreman-autonomy-design.md): a per-project switch (agents do not
ask, the root decides in the user's place, no loop on a block); access requests from permission_denials appear in
"Needs you" in all modes, with Enable Shell / Dismiss. A root's own task (start_task from a notification:
no creator, not from the board, no stage; team.ownRootTask) moves to Done by itself even without autonomy, after the reviewer if it has one
("Accepted automatically (the root lead's own task)"); before, it stayed Blocked on the user. A task created from the board and given to the root does not move to Done by itself
even in autonomous mode (the user decides), and a run stopped without report_done (when the agent could call it) is not accepted automatically.
Done (new chat): the "New chat" button in an agent's chat deletes the Claude session (the next message starts a new one) and
hides the history (agents.chat_from); the old messages stay saved, visible through "Earlier messages".
Done (conversation on a task, spec in docs/superpowers/specs/2026-10-01-foreman-task-conversation-design.md): task_events with
recipient and full text; the Conversation tab in the modal shows the brief, the reports, the feedback, the questions and what
each agent said in the runs on the task.
Done (changes on a task, spec in docs/superpowers/specs/2026-10-02-foreman-task-changes-design.md): from stream-json
(tool_use + tool_use_result.structuredPatch) the Edit/Write diffs and the Bash commands are saved per task (task_changes);
the "N files" label on the card and the Changes tab in the modal.
Done (custom columns, spec in docs/superpowers/specs/2026-09-30-foreman-stages-design.md): work stages per
project (work/check, agents per stage, the first free agent takes the task); after the last stage the lead decides
(or the user for tasks created from the board). Projects with no stages work as before.
Done (recurring tasks, spec in docs/superpowers/specs/2026-10-03-foreman-recurring-tasks-design.md): per-project tasks
that create tasks on a schedule (every N hours, daily, weekly; local time), on the ticker in team.Run and once at
startup (a single run for the missed ones); skipped while the previous occurrence is open; optional auto-accept.
Package: internal/schedule.
Done (Run history, spec in docs/superpowers/specs/2026-10-10-hobstack-recurring-history-design.md): a modal per recurring
task (#/p/<pid>/tasks/recurring/<rid>, from "N runs" on the Recurring panel): Files (the files of all runs and of the
sub-tasks, grouped by path, T-N on versions) and Runs (paginated 20 at a time, report excerpt, archived ones faded);
store.RecurringHistory / RecurringCounts / RecurringFiles, GET /api/recurring/{id}/history and /files, recurring-history.js.
Done (Flow, spec in docs/superpowers/specs/2026-10-03-foreman-task-flow-design.md): the Flow tab in the task modal shows
the delegation tree from the root (store.TaskFlow, GET /api/tasks/{id}/flow), with the steps from task_events and the sub-tasks
interleaved; the "requested" step links the task to the chat message that started it (activeRun.request, in memory only).
Done (the lead adds agents, spec in docs/superpowers/specs/2026-10-06-foreman-lead-adds-agents-design.md):
the MCP tools add_agent / remove_agent for leads and roots (and with no team); the agent goes under the lead, with
tools from the lead's, max 6 added; directly with Full autonomy or at the user's request from chat, otherwise
approval in "Needs you" (agent_requests); remove = detach.
Done (linked projects, spec in docs/superpowers/specs/2026-10-06-foreman-project-links-design.md): the user links
projects (no direction); agents ask the linked project's root questions (ask_project / reply_to_project, max 3 open,
anti-loop) and leads request work (request_project_work: a task for the target root, approved in "Needs you" at the target,
directly only at the user's request from chat); the report returns to Done (afterDone).
Done (the assistant can do everything): internal/assistant/actions.go is one list (actionGroups) of the pages' own routes for the tool do_action {method, path, body}: what each does, the fields its body takes (an unknown one is refused:
the routes ignore them in silence) and Wait: "" = as the mode says, unlessAsked = Apply unless the user asked, else always Apply and why (approvals, command rules, hooks, mods on, SSH, update / quit). The assistant reads the list with read_help "actions" (ActionsHelp). `elsewhere`
= the refused routes with what to use instead (a tool of its own, a file, a key, its own cards). A new route must be added to one of the two (TestAssistantKnowsEveryRoute). The card names what the ids are (target: the command, the hook's text) and
Apply is refused when that changed since. No Undo, except an added hook (hook_card.go: the card says it in words, Undo deletes it while unchanged). start_debate {project, title, question, participants, rounds} = a Brainstorm topic (Undo deletes it). update_agent takes tools / folder, update_project account_id / task_sessions / context_limit.
The desktop icon hides while a video plays on the whole of its screen (media_darwin.go hsMediaState: a window as large as the screen whose app keeps the display awake, no permission needed; hsFloatMediaLook on space / app / menu bar changes, every 3 s only while a window covers the screen); a reminder the user asked for still shows.
The desktop icon's menu: allowsContextMenuPlugIns off, built once in advance, and the eyes rest while it is open (HSFloatView choosing); over 100 ms to open = a line in the log.
Done (the desktop icon can be thrown): let go while the hand moves over 900 pt/s (the last ~60 ms of the drag; a hand that stopped = a plain drop), it flies straight to the edge of its screen, two small bounces, and stays there: floating_logic.go floatThrow (pure, tested) gives the whole way,
floating_darwin.go throwAt plays it (a press catches it; Reduce motion = it is there at once), the page rolls and squashes it (hsFloatButton.fly -> bot-motion.js flyMotion).
Done (work threads): create_task takes continues ("T-85"); tasks.thread_id (display only) links follow-ups to the task that started the work; on the board only Done groups (tree + thread, only finished members); in the other columns each task has its own card
(label "↳ T-3" / "follow-up of T-3"), and "working" comes from the active run (agentView.workingTaskId).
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
Done (UI redesign after the mockups in ../screenshots): cool slate theme + Figtree font (static/fonts); top bar (ui.topbar)
instead of the sidebar; Projects as a table; on a project the board is full width with "Needs you" as the first column, Done with "Show N more" (workspace.js fitDone: only the latest cards that fit, at most 12 and at least 3, so the page scrolls only when another column is taller; refit on resize);
the chat and the agent's details in a side panel that closes (state in localStorage "hobstack-drawer"); the task modal in
two columns (content + details); avatars colored by name (ui.toneOf, amber = root); the canvas fits the nodes.
The team sits on the top bar's first row (see two-row navigation below; click = chat with the agent); over TEAM_SHOWN (5)
the first 4 are seen and "+N", which opens the list of the rest.
Done (Stats, spec in docs/superpowers/specs/2026-10-08-foreman-project-stats-design.md): the Stats tab on the project
(Today / 7d / 30d / All): spend and tokens per agent and per day, tasks created/finished, median to Done,
runs' success rate, files and commands, questions; store.ProjectStats + GET /api/projects/{id}/stats, SVG charts in stats.js.
Done (work the user asked for ends in the user's Review): take_task {task} (team/take_task.go; chat runs only, from a user
message, requestOf) starts an existing task (e.g. T-9 imported from Jira into a stage) assigned to the agent or to nobody: it leaves its stage, goes
to the agent's Queued, becomes ByUser (the user reviews it) and records "taken" + the chat request; start_task is for new work only. A root on
a task now has report_done (mcp toolsFor: IsRoot && TaskID != 0; the turn line prompt.rootReportLine through TurnContext.RootReport, so sessions
stay): how_it_works is required when anything in the task's tree changed code (team.treeCode over store.TaskTree + task_changes, isCodeFile),
composed from the subtasks'. A root's own task (ownRootTask) is still accepted automatically, unless its tree changed code: team.codeForUser
(called in toReview, also for a run that ends without report_done) makes it ByUser, so it goes to the user's Review (event for_user,
"Goes to you for review: the work changed code"); Full autonomy is unchanged. store.SaveTask now saves by_user.
Done (logs for bug reports): the app log <data>/hobstack.log (config.Paths.LogFile, over 10 MB moved to .1) is always written, also with a
terminal (then tee to stderr; cmd/hobstack logToFile); the first line has the version and OS / arch. Failures that pause a project go to it
(Cannot start <agent>, Claude sign-in failures) and so does every failed run (project, run id, agent, the error's first line). A claude that
cannot start leaves no run log (runner.Start removes the file it created; runner.RemoveEmptyLogs sweeps the empty ones of older versions at
startup). Report a bug offers "Include the recent HobStack log" (on): GET /api/feedback/log gives the last 200 lines, redacted (web.redactLogLine:
the home folder -> ~, /mcp/<token>, /mcp-proxy/<secret>, sk-ant-..., Bearer, token= / secret= / password= / api_key= values -> <hidden>);
feedback-logic.js fitLog keeps the newest lines that fit in GitHub's address (MAX_URL 7500, oldest dropped first) and feedbackURL adds them as a
folded <details> block; the popup shows exactly what is sent, and Show log file (POST /api/feedback/log/reveal) reveals the whole file to drag in.
Done (why a team stopped): a run that cannot start (team.startFailed) pauses the project with store.PauseWithReason (projects.pause_reason, migration 060; every SetPaused clears it): the board's paused line reads "Paused: Cannot start <agent>: <cause>. Fix it, then Start team" in red, and the chat note keeps the cause. Long event rows in chat (cut at the first ": ") have a more / less toggle with the full text.
Done (no pause at startup): on restart the old runs become interrupted, the tasks in progress go back to Queued and
the teams start by themselves (Recover wakes the projects and the deciders). The pause is set only by the user (Stop team) or by a run
that cannot start (anti-loop); migration 020 removed once the projects from the pauses set by the old restarts.
Done (AI draft for a new agent, spec in docs/superpowers/specs/2026-10-08-foreman-agent-draft-design.md): the package
internal/draft, a short read-only run with the propose_agent tool; the New agent page fills in the untouched fields.
The cost does not count in Total cost.
Done (Left for you, spec in docs/superpowers/specs/2026-10-08-foreman-left-for-you-design.md): report_done
left_for_user, tick_left_for_user, comment_task; the user's comments wake the assignee; task_todos
(migration 021); the To fill in card in Needs you. With several cards, the bar "N tasks to fill in · Mark all done" ticks
everything at once (team.UserTickAll, POST /api/projects/{id}/fill-ins/done; with Full autonomy the steps stay untouched).
Done (Library, spec in docs/superpowers/specs/2026-10-08-foreman-library-design.md): tools, skills and MCP servers
reused between projects. The library_* tables (migration 022); package internal/library: proposals copied with OpenRoot,
read-only versions, a plugin per project by hash (--plugin-dir), MCP servers through --mcp-config (a 0600 file with
secrets), probes at Publish (30 s; no probes for user-made items; "Publish without test" after confirmation).
The MCP tool propose_library_item (local MCP only with Shell). API + UI #/library,
Instructions > Library with secrets per project, "Recent use" on the item's page (with the task's project, linked; tool anchored on <build>/<pid>-<hash>/bin/<name>/ in the
Bash commands, MCP by mcp__<name>__*, only runs on a task).
Done (command rules, spec in docs/superpowers/specs/2026-10-08-foreman-command-rules-design.md): command_rules
(global + per-project override, migration 023), Allow / Ask / Block on prefixes for agents with Shell, the Settings page;
denials on Ask reach Needs you with Allow once (command_grants) / Allow in this project / Block.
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
Done (colored code and modified files, spec in docs/superpowers/specs/2026-10-09-foreman-code-view-design.md):
highlight.js 11.9.0 (common ES build, 36 languages, static/vendor/highlight, BSD-3) through static/js/highlight.js (languageFor,
highlightInto, highlightLine; no coloring over 5000 lines / 500 KB) in markdown, diffs (changes.js: diffBlock) and
previews. The Modified tab on a task (GET /api/tasks/{id}/modified, with the sub-tasks) and the file modal (file-view.js,
GET /api/tasks/{id}/file?path=&task=): the file as it is now on disk, only paths from task_changes, through os.OpenRoot, max 1 MB,
binary = NUL in the first 8 KB; the added/modified/deleted marks from store.FileMarkers (the fragments applied in order;
exact=false without line numbers / truncated / Write without fragments). Opened from Modified, "View file" from Changes and the
+/- file names in reports; Esc closes only the file modal.
Done (files only at the top): the "Changes" summary above the tabs is the only list of files (GET /modified, with the
sub-tasks; the first 3, "N more files" expands them) and opens the file modal directly; the Changes and Modified tabs
are gone, the commands run are in the Commands tab (only when there are any). The file modal has on the left the list of modified
files (grouped by folders, the up/down arrows move between them), File/Diff stays when the file changes.
Done (code explorer, spec in docs/superpowers/specs/2026-10-12-hobstack-code-explorer-design.md): Cmd/Ctrl+P or the
"Code explorer" item in the project's Open menu opens code-explorer.js (read-only): tree by folders (lazy drawing, state in
localStorage "hobstack-code-<pid>"), search by name, colored code. GET /api/projects/{id}/tree (the list from @, with
truncated/error) and /code-file?folder=&path= (only paths from the list, cache invalidated once, readIn + isBinary). Click / Shift+click
on numbers selects lines: Copy reference (path:42-50, the folder prefix with several folders), Ask <agent> puts
"@path:42-50 " in chat (prefillChat; the path as for @). Cmd+C with no selected text = the reference, Cmd+Shift+C = the path.
The shortcuts use modKey (Cmd on macOS, Ctrl elsewhere). A deleted file disappears from the list (cache invalidated on 404,
git ls-files --deleted subtracted); a submodule / special file comes with notRegular (readIn refuses what is not a regular file).
Search in a file in the explorer (Cmd/Ctrl+F or Find): "N of M", Enter / Shift+Enter, Aa, max 2000 results; the matches
are marked with <mark> in the already colored text nodes (wrapRange), Cmd/Ctrl+Enter selects the result's line (Copy
reference / Ask); it resumes when the file changes, Esc closes only the search.
Preview in the explorer: images (png, jpg, gif, webp, avif, bmp, ico) and SVGs are seen directly (SVG with the explorer's Code button), HTML
pages only at the Preview button, in an isolated iframe. GET /api/projects/{id}/raw/{folder}/{path...} (the path in the URL, so the page finds its relative CSS / JS / pictures;
only files from the folder's list, os.OpenRoot, max 50 MB, CSP sandbox without
allow-same-origin: opaque origin, it does not touch the HobStack API).
Markdown files (.md / .markdown) get a Preview button too (the choice is kept: "md" in "hobstack-code-<pid>"): md-doc.js draws
them as a document with el() only (raw HTML never becomes HTML; HTML blocks keep their text and <img>), from md-doc-logic.js parseDoc
(tested: headings, tables, nested / task lists, quotes, code, front matter, reference links; the chat keeps its minimal md.js). Relative
images load through /raw (only files from the list), links to other files of the folder open them in the explorer (#anchor scrolls to the
heading, GitHub-style ids), external links open in the browser, links to files outside the list stay dotted text.
Done (project switcher, replaced by the shared field of the two-row navigation below): the order of the projects
with no text is the recently opened first (localStorage "hobstack-recent-projects", max 20, updated in app.js on
entering #/p/<id>; project-switcher.js readRecent / touchRecent), then the favorites, the current one last; with text, the name starts
with / contains, then the category (omnibox-logic.js rankProjects). The project list stays in memory (project-cache.js, also filled by the Projects page): it appears immediately and is requested
again in the background only after a successful non-GET request on /api/projects* / /api/setup* (api.js) or if it is over 60 s old.
In the app's own window (window.hobstackApp), recent-rail.js puts on the left in the middle at most 5 recent projects (the order in the
switcher, without the current one; the initial in the project's color, an amber dot with "need you", the name on hover); click = the project.
Settings > App "Recent projects on the side" (localStorage "hobstack-recent-rail", on by default); .page / .ws-main get
room on the left while the bar is visible.
Done (files on a task, spec in docs/superpowers/specs/2026-10-08-foreman-task-files-design.md): report_done files
(max 20) copies the deliverables as a snapshot in projects/<pid>/task-files/<task>/ (task_files, migration 024; package
internal/taskfiles, only from the project's folders and projects/<pid>/files, through os.OpenRoot); the event files_attached; the Files tab in the
modal (image/PDF/Markdown/text preview, Download, versions, "From subtasks"), the 📎 N label on the card; HTML/SVG are not
served inline (serveStored, shared with the uploaded files).
Done (the user's files on a task): the user puts files on a task in the new task form (Attach files / drag & drop,
POST /api/projects/{id}/tasks multipart) and in the Files tab of the modal (always visible, Upload / drop, no upload on deleted
tasks; POST /api/tasks/{id}/files, 50 MB / 200 MB as for the project). All in task_files, no migration: agent_id NULL and the author
"You" (store.UserFileAuthor, TaskFile.FromUser); GET /files returns them separately ("user", the section "From you"). The files are
written first to staging (task-files/.staging-*, taskfiles.Save), and team.UserCreateTaskWithFiles / AddUserFiles move them with
rename and add them under t.work before Kick (on error the just-created task is deleted); max 50 per task (TooManyFilesError,
400). The turn on a task has the block "Files from the user" (prompt.TaskTurn, max 50 rows): the task's, then the thread's
(ThreadID) and the parent's, with no duplicates. Any run of the project gets --add-dir on projects/<pid>/task-files. Upload on
a task in progress / blocked: a note in the queue with the paths ("- <path> (<name>)") + Kick; review / done: only the event; in the queue:
nothing. The user_files event (with the paths) goes into the history and the conversation. The agent name "You" is reserved
(store.ReservedAgentName: CheckAgentFields, the wizard's proposal, the draft).
Done (Claude account per project, spec in docs/superpowers/specs/2026-10-09-foreman-claude-accounts-design.md):
claude_accounts (migration 025; token from `claude setup-token`, a private field, it does not leave the API) + projects.account_id (NULL =
Default, the logged-in CLI). runner.Spec.Env sets CLAUDE_CODE_OAUTH_TOKEN and removes the inherited account variables (only on
projects with an account; Default inherits the environment untouched). Settings > Claude accounts: Check (runner.Check, haiku without the
user's settings, under a tenth of a cent) and claude auth status for Default. Changing the account requires the team stopped and
resets the sessions (like New chat); an authentication error (runner.IsAuthError) pauses the project, puts the task back in
Queued and the card "Claude account failed" in Needs you. The wizard picks the account at step 1; the draft and the wizard per folder
use the project's account.
Done (move and delete, spec in docs/superpowers/specs/2026-10-09-foreman-task-move-delete-design.md): drag & drop on the
board = the column's action (team.MoveTask: Accept, Send back, Unblock, Reopen, Close, moves between stages; In progress and
Review do not accept a drop), the "⋯" menu on the card (Move to… / Delete). Delete = archive (status archived, migration 026,
archived_from/archived_root): the run stops, the linked questions/requests close, ListTasks/Subtasks no longer
return them; a toast with Undo and the "Deleted (N)" panel with Restore.
Done (@ in chat): in the chat with an agent, @ opens the list of the project's code files (package internal/codefiles:
git ls-files with .gitignore, otherwise a walk without node_modules/vendor/dist/build/hidden folders; max 20000 per folder,
cache 30 s; GET /api/projects/{id}/code-files?q=&agent=); choosing writes @path (relative to the agent's folder, absolute
in the others), the agent reads the file by itself. UI: static/js/mentions.js.
In the assistant's chat / lists skills: its own, then the Library's others marked "off", which picking turns on for it (the message waits for that); library.RequestedSkills is shared with the agents' chat.
In the assistant's chat (its page, the panel, the small window) @ lists the projects (attachProjectMentions); the turn then says which ones were named, with their ids (assistant/named.go).
@ also works in the comment on a task: ?task= puts first the files modified by the task and by sub-tasks (label
"changed", the most recent first, no duplicates), with paths relative to the folder of the agent that receives the comment.
Done (account limits on Stats): the runner keeps the last rate_limit_event from stream-json (the 5-hour window and the
weekly one: utilization + resetsAt, status allowed/allowed_warning/rejected) in Outcome.RateLimit; team.finish saves it
on the project's account (account_usage, migration 028, account_id 0 = Default); GET /api/projects/{id}/stats has "usage" and
"account"; the "Claude usage" card at the top of Stats (bars, % left, reset time, "Updated … ago").
Done (project categories): projects.category (migration 027, free text, max 40; "work" takes the spelling of an
existing category). On Projects: filters All / <category> / Uncategorized (the choice in localStorage "hobstack-category") and
grouping the table by categories; the search also searches in the category. The Category field (category.js, categoryInput) has the list of
existing categories with the number of projects, open on focus, plus "Create "X""; it is in the project form and at step 3
of the wizard (POST /api/projects/setup takes category). Step 3 of the wizard (new project only) also has "Linked projects" (setup.js linksPicker): the
chosen category's projects as toggles plus "Link another project…" for the rest (setup-links-logic.js linkChoices, tested; form.links survives
rebuilds of step 3); POST /api/projects/setup takes links [ids] (max 50, each checked before anything is created, duplicates dropped) and links
them after the project exists (a failed link is logged). With a category, the "Link a project" list in the project form shows only projects from the
same category (existing links stay; it is rebuilt when you change the field). The category label on the row (visible when you filter or search; click
= filter) and in the project header (click = Projects filtered).
Done (easy decisions, spec in docs/superpowers/specs/2026-10-09-foreman-easy-decisions-design.md): report_done takes
decisions (max 5 questions with 2-5 options, multi) and user_steps (max 10, in task_todos with kind step); task_decisions (migration
030). When the user decides, the modal shows Decide (radio/checkbox + Other), Your steps and the action area (note, quick reasons,
big Accept / Send back); POST /decide takes answers: on Accept each agent that asked gets in the queue only
its own answers (and the note), on Send back the answers go into the feedback; the decided event after the decision; an identical answer
resent = no-op.
Done (Add MCP server, spec in docs/superpowers/specs/2026-10-09-foreman-mcp-install-design.md; since 2026-12-29 with no search in the official registry and no local copy of it: startup deletes the old mcp-registry.db): #/library/mcp/add[?project=] has Recommended
(web/mcp_recommended.go, icons static/mcp-icons/<name>.svg drawn as a mask in the text's color; only servers where HobStack can register by itself: Figma, Asana, Slack and Google refuse or do not offer it), From your Claude (package internal/mcpconfig: ~/.claude.json and
Claude Desktop, credential values hidden = not installable) and Add manually. Install: a name, the exact command confirmed, the key values for the project (secretValues, used for the probe), Install without test; POST /api/library/install-mcp creates the published item and installs it in the project atomically.
The Add manually form (library.js newForm) takes the arguments and the secret names one per field (row-list.js rowList: remove, "+ Add", Enter adds a row); a pasted command line fills the rows (row-list-logic.js splitArgs, quotes and backslashes kept, tested), a pasted "NAME=value" keeps NAME, and a whole command pasted into Command splits into command + arguments.
A remote server's secrets are HTTP headers (library.ValidHeaderName, any case; the ones the client sets are refused), sent with the value exactly as written (mcpServer); AUTH_TOKEN stays the shortcut for "Authorization: Bearer <value>". The form has Headers rows with name + value (row-list.js headerList, headerOf / parseHeader tested: a pasted "Name: value" or curl -H fills both); POST /api/library takes secretValues, saved as global keys. Own headers win over OAuth (no probe, no sign-in).
Done (rename to HobStack): the Go module, cmd/hobstack, the binary, the texts and the prompts (X-HobStack). On first start config.MoveLegacyData moves ~/.foreman to ~/.hobstack (foreman.db -> hobstack.db, with -wal/-shm)
and leaves a symlink on the old path; store.RewriteDataRoot replaces the path in the agents' instructions, briefs, recurring
tasks and task_changes.path. The history stays as it was written (the old events have the actor "Foreman"; two real agents
are named that). The localStorage keys "foreman-*" move to "hobstack-*" in app.js. The default folder for new projects: ~/HobStack.
Done (Add skill from Claude and skills.sh, spec in docs/superpowers/specs/2026-10-10-hobstack-skill-install-design.md): limits of
200 files / 10 MB for skills; library_sources (migration 031) keeps the item's source. Package internal/skillsrc: skills.sh search,
the Official list from anthropics/skills, Fetch in two passes pinned to the folder's commit, local sources (Claude Code, claude.ai
synced, plugins), Fingerprint. Endpoints /api/library/skills/*; the prepared folders have a 30-min token; the install
publishes the item and optionally enables it; source/check|prepare|update replace the version with PublishReplaceStaged under the
item's lock. UI #/library/skill/add (Official / From your Claude), warnings for scripts and sensitive content, "Update
available" with a diff, daily check of the sources (CheckSources, at startup and hourly; ErrRateLimited stops the loop).
Done (no review when nothing changed): report_done skips the reviewer if the current run did not modify files and
did not run commands (runner.Manager.Activity, counted from stream-json during the run) and the reviewer's last decision on the
task was approved (team.skipReview); the report goes to the decider, the event review_skipped. After a rejection, at the first
report or with unknown activity, the reviewer gets it as before.
Done (pasted images): Cmd+V with an image in chat (it already existed), in the New task form (adds to Files) and anywhere in the task
modal (uploads to Files, like Upload; not on deleted tasks); static/js/paste.js (onPasteFiles: text pastes normally, the
generic name "image.png" becomes screenshot-HHMMSSmmm.png; fileThumb / releaseThumb: thumbnails on a blob URL in chips and in the list).
Done (changes through shell): agents with write get in the prompt the rule howEdits (files are changed only with Edit / Write,
not with cat >, heredoc, sed -i or scripts). Safety net, the package internal/gitsnap: when a run on a task that can write starts, Take keeps
HEAD and the already modified files in the agent's folder (with content, max 1 MB / 32 MB); at the end
(team.shellChanges, before the lock) Changes compares with the current state (git status + the commits made in the run, hash-object,
diff through git diff --no-index) and adds the files changed otherwise, with Tool "Shell" (create / edit / delete, max 100). Without a git repo it
does nothing; ignored files are not seen; an agent that works in the same folder at the same time may appear too.
GIT_OPTIONAL_LOCKS=0 so it does not take index.lock. UI: the "shell" label (shellTag) in Changes and in the file modal list (modifiedView.shell).
Done (readable chat): the user's messages stay plain text, but the ``` blocks become colored code (md.userText); a user message over 12 lines / 1200 characters and
the agents' code blocks over 18 lines are shown collapsed (md.collapsible,
the .fold* classes: 10 / 14 lines, "Show all · N lines"). The input field grows with the text up to min(45vh, 360px).
Done (several pasted files): Firefox gives the page only the first file copied from Finder / Explorer (verified with Firefox 157;
Chrome gives them all). On a paste with files, paste.js (fromSystem) asks the server for the files in the system clipboard
(package internal/clipfiles: JXA / NSPasteboard on macOS, PowerShell Get-Clipboard -Format FileDropList on Windows,
wl-paste / xclip text/uri-list elsewhere; max 50) through POST /api/clipboard/files and /api/clipboard/file (only POST with JSON;
the content only for a path that is in the clipboard right now, a regular file, max 50 MB). They are taken from there only if there are
more than the browser gave and among them is the browser's first file; otherwise (screenshot, error) the browser's
stay. Works in chat, New task and the task modal.
Done (the lead and recurring tasks, spec in docs/superpowers/specs/2026-10-16-hobstack-lead-recurring-design.md):
leads and roots have list_recurring / create_recurring / update_recurring / delete_recurring (team/recurring_tools.go);
changes only in a run started from a user message (requestOf; Full autonomy does not count), only for
themselves, the direct team or the first stage (root), and only on the tasks in their zone. The occurrences go as for the
user's tasks. recurring_tasks.created_by (migration 032), "Created by <agent>" in the Recurring panel; the trim and the limits of the
title / description are in team (RecurringInput.clean), shared with the UI.
Done (steps for the user only when really needed): user_steps (report_done) are only what the delivered work cannot run without, in this project, and the agent
cannot do (sign in, add a key); asking other people, a deploy or check for later, looking at or trying the work and advice are never steps: one line in the summary when it matters,
not_done for what was not checked (howLeftForUser, the description of user_steps). With Full autonomy the steps (task_todos kind step) also do not go into "need you"
(store.ListFillIns(pid, withSteps=!autonomy)); they stay on the task, in Your steps.
Done (shell for code agents): the wizard (setup.safeTools = write, shell, git) proposes shell to agents that write or test
code, so they can run their tests and the build; web stays only with the user (and in the wizard's chat). The new agent from the
canvas starts with write + shell, like the New agent form.
Done (files committed on a task): gitsnap.Changes also returns the files that only went into a commit made in the run (already
modified at start, the same content; the new HEAD descends from the old one, so not reset/checkout back), with the diff from the
commit (Change.Committed, Tool "Commit" in task_changes); in the UI the "commit" label (commitTag, modifiedView.commit).
Done (writes outside the folder): an Edit / Write / MultiEdit / NotebookEdit denial on an absolute path outside the
agent's folder (team.writeOutside) no longer makes an access request in Needs you (the user has nothing to approve), only the denied
event stays on the task; howEdits says that temporary files and test scripts also stay in the agent's folder, not in /tmp or ~/.hobstack.
Done (own columns beside the standard ones, spec in docs/superpowers/specs/2026-11-02-hobstack-stages-beside-columns-design.md):
the board always has Queued | In progress | <stages> | Review | Done; the stages are optional stops (from the board: Assignee
"<stage>: first free agent" or "+ Add a task" on the column; the lead: create_task with stage). tasks.via_stages (migration 033):
Send back returns to the stage only the tasks that went through stages; dragged to Queued, the task leaves the stages.
The own columns are reordered by dragging their header on the board onto another own column (stage-order.js moveStage, tested;
saved with the same PUT /api/projects/{id}/stages as the Columns panel); the standard columns do not move.
A lead's create_task into a stage with no agents makes a standalone task (no parent): it waits in the column until the user
assigns it, and the lead's own task (e.g. a recurring import from Jira) does not wait for it; a stage with agents keeps the subtask.
Done (tab title): "<Project> · <Section> — HobStack" (app.js updateTitle).
Done (versions and in-app update, spec in docs/superpowers/specs/2026-11-05-hobstack-self-update-design.md):
tags vX.Y.Z (the first v1.0.0), config.Version through -ldflags (a plain go build = "dev"; scripts/build.sh puts git describe),
`hobstack version`. On a tag push, .github/workflows/release.yml runs the tests and scripts/build-release.sh (archives
hobstack_<ver>_<os>_<arch>.tar.gz/.zip + checksums.txt) and publishes the release (the notes = the annotated tag's message). The package
internal/selfupdate: the list of releases from GitHub (config.UpdateRepo, /releases?per_page=30, the highest version that is not a draft / pre-release; not /releases/latest, which is the last one published) at startup + hourly, Newer by semver; Update:
sha256 from checksums.txt, the binary in <exe>.new, probe `version`, the old one -> .prev, team.Hold until no run is running anymore,
a VACUUM INTO copy in ~/.hobstack/backups (the last 3), restart through selfupdate.Reexec with --no-open. UI (update.js): modal on
entry with the version and the notes (Later / Skip this version), the badge in the top bar (ui.setTopbarExtra), Settings > Version;
/api/update*.
Done (automatic update + Settings sections): Settings > Updates "Update automatically" (app.json autoUpdate, off by default; PUT
/api/update/auto, refused on local builds: only release versions, web.SetUpdater autoOK). cmd/hobstack autoUpdate looks every minute and
calls Updater.StartAuto once selfupdate.AutoDue (a newer installable release, not skipped, state idle, no agent working for AutoIdle = 5 min;
a failed update waits for the user). StartAuto never holds the team while waiting (restartWhenIdle gentle: Hold only at a moment with no
run, re-checked after the hold); Status.Auto. Before the restart main records app.json autoUpdated {from, to, at}: Settings shows "Updated
automatically from vX" and the first page on the new version a toast. "Skip this version" moved to the server (app.json skipVersion, PUT
/api/update/skip; the old localStorage key is migrated once); GET /api/update adds autoUpdate / autoSupported / skipped / autoUpdated. With
auto on, the update window does not open by itself and the badge reads "vX installs when idle". Any page reloads when the server comes
back with another version. Settings (settings.js) is a menu on the left with one section at a time (#/settings/<general|interface|
notifications|accounts|commands|updates>, replaceState on switch; a row of links under 760 px); app-settings.js has settingRow / toggle /
sectionHead (rows with the control on the right) and the General / Interface / Notifications sections.
Done (Claude Code from the app, spec in docs/superpowers/specs/2026-11-05-hobstack-claude-setup-design.md): HobStack starts
even without claude (claudecli.Find: PATH, ~/.local/bin, npm global...; team.Hold is a counter, shared with the update;
runner.SetClaude after the install, runner.ErrNoClaude while it is missing). The start page claude-setup.js: Install (the official installer, live output),
Add to PATH (Windows: the user PATH; macOS/Linux: ~/.zshrc / ~/.bash_profile), Log in (terminal with claude auth login);
/api/claude*. With no command (double-click) the binary does start; on error in its own console (Windows) it waits for Enter.
Done (icon, no terminal, start at login, spec in docs/superpowers/specs/2026-11-05-hobstack-background-design.md):
assets/hobstack.ico + cmd/hobstack/rsrc_windows_amd64.syso (scripts/winres, stdlib only), favicon.png. On Windows the release is a
GUI exe (-H windowsgui, no window; a windowless console through cmd.exe CREATE_NO_WINDOW + AttachConsole, inherited
by the agents' commands) and writes to hobstack.log (errors in a MessageBox); started a second time it opens the instance
that is running; the icon next to the clock (cmd/hobstack/tray_windows.go, Shell_NotifyIconW: click = Open, menu Open / Quit).
internal/autostart (Run key / LaunchAgent app.hobstack / XDG autostart; on by default once per release version, the
autostart-chosen marker in the data folder keeps the choice; when on, the entry is moved at every start to the current exe) and Quit in Settings > App (/api/app*).
Windows installer: installer/hobstack.nsi (NSIS, no admin, folder of choice, Desktop / Start menu shortcuts, uninstaller),
built in scripts/build-release.sh; hobstack.portable next to the exe = the data in <folder>/data (config.InstallDir, a move
from ~/.hobstack through config.MoveToInstall); `hobstack quit [--force]` stops the running instance.
Done (macOS and Linux like Windows, spec in docs/superpowers/specs/2026-11-05-hobstack-background-design.md): macOS:
the menu bar (cmd/hobstack/menubar_darwin.go, cgo + Cocoa; start in a goroutine, [NSApp run] on the main thread),
a universal HobStack.app in HobStack-<v>.dmg (scripts/build-mac.sh, job `mac` on macos-latest; afterSwap re-signs the
bundle after an update), PATH from the login shell when started without a terminal. Linux: tray through fyne.io/systray
(StatusNotifierItem) and `hobstack install` / `uninstall` (menu, Desktop, ~/.local/bin, data next to the exe). After
starting a release version, <exe>.prev is deleted (selfupdate.CleanupPrevious).
Done (refused skills): claude allows by itself the skills from plugins (Library) without allowed-tools and refuses
the ones that come with Claude Code (e.g. claude-api) or give themselves tools through allowed-tools. "Skill" does NOT go into allow: a skill
with allowed-tools would bypass the permissions (verified with claude 2.1.328, an agent without Shell ran Bash through a skill). One card
per skill (detail normalized to {"skill":"<name>"}, team.SkillOfDenial / SkillDetail, merged by detail in store);
the card "<agent> wanted the skill "x"" has "Add "x" to this project": POST /api/access/{id}/install-skill if it is in Library,
otherwise #/library/skill/add?project=<pid>&q=<name>. Any install of the skill in the project (card, Add skill, PUT library)
calls team.SkillAvailable: its cards close and the agent gets the note with "hobstack-library:<name>".
"Open <agent>" from Needs you (access requests, blocked tasks) stays on the page and opens the agent's panel on Details.
Done (own files, spec in docs/superpowers/specs/2026-11-05-hobstack-own-files-design.md): an agent deletes without
asking what it created itself (task_changes kind create, in its folder, uncommitted in git): the MCP tool delete_files and, for
a plain `rm` stopped by Ask on files that are only its own, HobStack deletes in its place with no card (team/own_files.go).
Done (clean chat): the team's notifications (KindEvent: approvals, reports, send-backs) appear in chat only as a
short row (up to the first ": ", max 200; workspace.js eventNode), with T-N clickable to the task; the whole text stays in
Conversation on the task. The markdown code blocks (diffs too) and the user's messages have the Copy button (md.js codeBlock). A ``` block is drawn as a diff only when labelled diff / patch, or unlabelled with an @@ hunk or both "+ " and "- " lines (md-block-logic.js isDiffBlock, tested): a list in a block stays text.
Done (deleting agents with finished tasks, spec in docs/superpowers/specs/2026-11-05-hobstack-delete-agents-design.md):
agents.deleted (migration 034); store.DeleteAgent deletes the row with no tasks, marks deleted (and frees the name) with
tasks that are only done, refuses with OpenTasksError (T-N) otherwise; ListAgents hides them, their tasks appear unassigned, reopened ones
become Blocked. Board without the All tasks / Mine / folders filters; click on an agent in Team = the drawer on Chat.
Search on the board (workspace.js taskSearch): title without diacritics / capitals or number (T-215, 215), Esc clears; with a
search, Done shows all the matches (no "Show N more").
Done (visual files, spec in docs/superpowers/specs/2026-11-08-hobstack-visual-files-design.md): at the end of a run on a
task, the images / SVGs / PDFs created in the run are attached by themselves (team.attachVisuals, max 10 x 10 MB); the MCP tool
attach_files (all agents; on a task = task_files, in chat = an agent message with attachments); no duplicates for an
unchanged file; the rule howVisuals. task_files.source / attachments.source (migration 035); Open / Show in Finder (Explorer) on
the files in Files and in chat (POST .../open|reveal, the original while it exists, otherwise the copy; Open only safe types); SVG with preview as <img>.
Pictures in chat open in a modal (image-viewer.js: the arrows move between the pictures in chat, Esc / click on the background closes,
Open / Show in Finder / Download), not in another tab.
Paths in chat messages (paths.js: in text and `code`, not in ``` blocks) become a link if they exist in the project: POST
/api/projects/{id}/paths verifies them (absolute only in the project's folders and its files; relative to the agent's folder,
then to the others; a relative path in the project's files, or a bare name of a file attached to a task (the newest
<task>/<16 hex>-<name>, web.attachedFile); a name / a tail that matches a single file from the list; :line ignored), click = POST /reveal
(the file selected in Finder / Explorer, a folder opens; a file outside the code list of a CanOpen type has "open" in the /paths
response, and its click sends {open: true}: it opens with its app, Cmd/Ctrl+click still reveals). A file from the code list (the /paths response has folder + file, web.codeRef)
opens in the code explorer at the line from the path (Checkout.tsx:42 selected and centered; openCodeExplorer start / goTo);
Cmd/Ctrl+click stays Show in Finder; folders and files outside the list still go to Finder. Ranges (:64-68) are recognized and
selected. Paths are also searched in the linked projects, after the project's own (resolveIn, linkedFolders); a file from
there has "project" in the response and opens that project's explorer, with the agents from here for Ask (absolute path).
Done (agents ask for MCP servers, spec in docs/superpowers/specs/2026-11-08-hobstack-agent-mcp-install-design.md): the MCP tool
install_mcp (all agents) makes a request (mcp_requests, migration 036; max 5 open, a name from Library = enabling it);
the user ALWAYS approves it in Needs you, even with Full autonomy (the exact command, optional keys, Install / Decline; Install =
web.createMCP, the same path as Library > MCP > Add server, only in the request's project); the agent learns through a note in the queue.
Exception: a lead / a root in a run started from a user message in chat (requestOf, like create_recurring;
Full autonomy does not count) installs directly, if the server needs no keys (team.SetMCPInstaller -> web.installForAgent, with the probe;
a failed probe = team.MCPTestError, the request still goes to Needs you; a name from Library is only enabled). The new item has
MadeBy = the lead and source_project_id = the project (set after publishing); the item's page shows "Made by <agent> in <project>".
Done (Stop on agent / task, no Stop team): POST /api/agents/{id}/stop (the Stop button in the "is working" block in chat),
POST /api/tasks/{id}/stop|resume (the ⋯ menu on the card and the modal). team/stop.go: activeRun.userStop; at the end of the stopped run the
task stays in Queued with tasks.stopped (migration 037), "Stopped by you" on the card, Reconcile skips it (the agent moves to the
next task); Resume, dragging to Queued or into a stage resume it; SaveTask clears stopped when the task leaves Queued.
A queued task not yet started can be stopped directly. A stopped chat run leaves the row "Stopped by the user." in chat.
Tasks that wait for an answer / an approval / sub-tasks stay In progress, as with Stop team.
Done (tasks that wait for the user's OK): tasks.held (migration 078), always together with stopped, so every rule for a stopped task holds for it: New task has "Wait for my OK", POST tasks
takes hold, the assistant's create_task too. Nobody hears of it (no note to the agent) until Approve = POST /api/tasks/{id}/resume (team.ResumeTaskVia, "You approved it"); assigning it or moving it
between columns keeps it held; take_task on it is refused unless the user's message names it (namesTask). The assistant approves with resume_task, at once only when the user asked (never direct otherwise in Mixed).
Done (live work in words): a run's live block (chat, the wizard's analysis and its chat) is one sentence that changes with what the agent does (live-logic.js actionText, tested: a Bash call's own description, else its kind; ToolSearch says nothing;
a new MCP tool gets its sentence in TEAM), at least 1.2 s each, with the agent's last words under it; the raw steps are behind Details (live.js liveNow).
The assistant's bubble says it too, beside the dots: Status.doing (assistant/aside.go: the tool's name, its url / file, about = the project's, agent's or task's name; each sentence is shown in turn, 0.8 s) -> live-logic.js doingText; "Thinking" until its first tool. A new assistant tool gets its sentence in TEAM (tested against TestAssistantToolsOnly).
Done (macOS Developer ID signing + notarization, only in GitHub Actions; guide in docs/macos-signing.md): scripts/build-mac.sh
without MACOS_SIGN_IDENTITY stays ad-hoc (nothing is configured locally); with it, it signs the binaries in the tar.gz, the .app and the
.dmg (hardened runtime, timestamp) and notarization is mandatory (MACOS_NOTARY_APPLE_ID / _TEAM_ID / _PASSWORD, otherwise an
error): notarized .dmg + staple, the binaries sent in a zip (the tar.gz files unchanged), at the end spctl. The `mac` job
imports the certificate (the secrets MACOS_CERT_P12, MACOS_CERT_PASSWORD) into a temporary keychain with `security`, only if
the secret exists; without it the build is ad-hoc. The in-app update re-signs ad-hoc (no quarantine, Gatekeeper does not check).
Brainstorm is on again (since v1.6.0): config.Brainstorm and workspace.js BRAINSTORM are true, and the onboarding tip is back. Turning both off hides it
(Go: its routes answer 404 through web.brainstormOn, Reconcile starts no card; no tab, #/p/<id>/brainstorm falls back to Tasks); the code, the tables and the data stay.
Done (Brainstorm as a debate, spec in docs/superpowers/specs/2026-12-16-hobstack-brainstorm-debate-design.md; it replaces the ideas / wild / questions / Combine / Pick
tiles of 2026-11-11 and 2026-11-12): the Brainstorm tab (#/p/<pid>/brainstorm/<topic>, the verdict at .../<topic>/verdict; static/js/brainstorm.js, brainstorm-read.js = the
"Read all" modal, brainstorm-verdict.js, brainstorm-logic.js tested; topics listed like channels). Flow: the topic's question is round 1 (kind ask); every participant
answers with a stance, title, summary and 1-8 fragments; when the round's cards are all terminal the HobStack moderator writes the Consensus (headline, points common /
single / disputed, a dispute with 2-4 options, up to 3 prompt chips); the user ticks fragments, decides the dispute ("You decide", toggle, or One more round), asks for the
verdict ("Written by" = the root lead, else the participant highest in the team, else the first), every participant signs it, Accept creates the tasks, Undo reverts.
Data (migration 064, store/brainstorm*.go): brainstorm_topics auto_rounds / status open|decided / decided_at; brainstorm_rounds kind ask|react / auto / selection;
brainstorm_cards kinds answer | reaction | verdict | signoff (+ the old idea / wild / question / combined rows, kept), verdict_id, superseded, stance, summary, data JSON;
brainstorm_fragments (card, pos, label 60, text 600, selected); brainstorm_moderations (round, status, headline, points, dispute, prompts, choice, stale, run, cost);
brainstorm_verdicts (author, card_id = the verdict card, headline, decisions, excluded, tasks, edited, accepted_at, task_ids). Old topics are mapped at view time (a done
idea / wild / combined = an answer with no stance, its text one fragment; an old question read-only with its answer), nothing migrated; they get no automatic rounds.
MCP tools, one fixed schema each, the set varies by card kind: brainstorm_answer, brainstorm_react (to must be another participant, tone agree | partial | dispute),
brainstorm_signoff (agree | reserve, note required with a reserve, optional one task), brainstorm_verdict (owners must be participants); brainstorm_moderate is only for the
moderator run (Caller.ModerationID); brainstorm_reply is gone. Validation returns every problem in one error. A run that ends without its tool: an answer takes the final text
as one fragment; reaction / signoff / verdict / moderation = failed with Retry. The per-(topic, agent) brainstorm_sessions continue.
Scheduling (team/brainstorm.go, brainstorm_debate.go, debate.go): a waiting card starts as soon as its agent has no active run, ahead of its queued tasks and notes, and
is exempt from max_parallel; it never interrupts a run; the agent's queued work waits for its cards of the moment. Still: works with the team stopped, Run now, Stop / Retry,
team.cardHold after an account failure, Recover puts running cards / moderations / verdicts back. Reaction cards of a round are released one at a time in team order
(root first, then by depth, then by agent id). The moderator (internal/moderator, modeled on codenotes / cartograph): sonnet, every built-in tool denied, only
brainstorm_moderate, the project's account, no session (the turn has the latest 3 rounds in full, older ones as headlines), 5 min, works with the team stopped, its cost on
the moderation row and not in Total cost; a failure = the moderation failed with Retry and the automatic sequence stops; Refresh (stale = an answer or reaction of the round finished after it ran: Another answer, a Retry)
re-runs it. One more round is refused (button disabled, brainstorm-logic moreGate) while an answer / reaction or the moderator is still working; a verdict in the latest round ends the automatic sequence; unarchiving (team.UpdateTopic, which also checks autoRounds under t.work) resumes the topic's moderation / next automatic round; with config.Brainstorm off no moderation starts or recovers. Automatic rounds (1-5, default 3, counting the first answers; PATCH autoRounds changing the value is refused with "The automatic rounds already ended." once the sequence ended; allowed before it starts or while it runs): only
after the topic's first question, only while the moderator reports a disputed or single-agent point and fewer auto rounds than the limit were used; user messages start an
ask round (all participants or the @-mentioned ones) with the moderator but no automatic reactions; a round added by Another answer to a moderated round does not start the
moderator nor hold the sequence (the old moderation turns stale). Selection: fragments with selected, "Work only on the selection" = an ask round (selection 1) whose turn lists
only them; Make a task from the selection (New task modal), Save to Memory (key decision.<slug>). Verdict: its card goes through Reconcile (the author's session, model, effort,
Stop / Run now / Retry); sign-off cards run in parallel when it is saved and never count toward a round; every done sign-off counts, Accept does not wait for them; Edit the verdict
marks "signed before your edit", nothing re-runs. Accept (team/debate_actions.go): creates the ticked tasks (verdict + accepted reserve tasks) in Queued for their owners,
ByUser, description with the decision lines and the topic link, topic = decided; an owner gone -> the root lead; Undo archives them and reopens the topic, refused once any left
Queued; a decided topic still takes messages, One more round and a new verdict (back to open). Save to Files / Send to lead write the question + the latest verdict (or the
latest consensus). API: /api/projects/{id}/brainstorm (POST takes autoRounds), /api/brainstorm/{id} (GET, PATCH, DELETE: team.DeleteTopic stops the topic's card and moderator runs, the rows cascade, the files folder goes; Delete next to Edit in the topic's header, after a confirm; tasks made from it stay), /rounds {text, agents?, selection?}, /more, /files,
PUT /fragments/{id}, POST /cards/{id}/select-all, POST /{id}/clear-selection, PUT /moderations/{id}/choice, POST /moderations/{id}/retry|refresh, POST /{id}/verdict {authorId},
PUT /verdicts/{id}, POST /verdicts/{id}/accept|undo|retry, /cards/{id}/{action} (stop, run-now, retry, another), /save, /send (combine, pick, answer, edit removed); the SSE event
"brainstorm" {topicId}. UI: head pill "Round N of M: ...", Consensus box, agent cards (Agree / Dispute / Ask fill the composer with "@<name> " and a lead-in; prompt chips fill it too),
Your selection, reactions per round, You decide, composer + Ask for the verdict, topic badges (1 to decide, ready for a verdict, verdict ready, decided); the tab badge counts
topics waiting on the user (an undecided dispute or a verdict done and not accepted). Help: internal/assistant/help/brainstorm.md, routes.json has the verdict route ({topic}
placeholder).
Done (live Claude Code hooks): `hobstack hook-run` reports each group A command it runs (hooks/report.go): the rule file now carries id + name, the run's HookEnv adds HOBSTACK_AGENT_ID and HOBSTACK_HOOK_REPORT (<base>/api/hook-report/<per-process secret>), and the wrapper reads claude's input (tool_name), POSTs /start {ruleId, name, event, tool, projectId, agentId, taskId} -> {key} and /end {key, exit, ms, stderr tail 2 KB}, each with a 300 ms timeout (no answer = the hook runs as before). team/claude_hooks_live.go keeps the running ones in memory (dropped after 30 min, max 200), publishes them only after 500 ms (SSE hook_live {projectId, live}; GET /api/projects/{id} claudeHooks), and on a non-zero exit writes a task event kind hook ("Hook Lint failed (PostToolUse Edit) · exit 1 · 3.2s: <last stderr line>"; exit 2 = blocked <tool> / kept the agent going / gave the agent feedback) or a delivered chat row for a run with no task. UI: hooks-logic.js hookLabel(task, live) shows "Hook: <name> running…" on the card (no Stop; a board hook's run wins), liveHookText the pill in the chat's "is working" block; hook_live redraws without a reload.
Done (waiting on linked projects): a task that asked a linked project for work (request_project_work from a run on the task, project_requests.from_task) waits In progress like a parent waits for subtasks: the run's end (run.go, after the subtasks check) keeps it In progress with the event waiting_projects (a failed run still goes to Review; a user Stop leaves it waiting), the stuck detector skips it and Stop team / restart do not requeue it (store notWaitingProject). The requester's news (approve, deliver, dismiss, close) goes through team.tellRequester (waiting_projects.go): a note tied to the task (noteOnTask) and, once no request and no subtask is open and no run is on it, the task goes back to Queued (resumeAfterProjects); a request with no task or a task the agent no longer has = the old chat note. The tool's answer on a task tells the agent to end its run without report_done when it needs the work (waitHint). GET /api/projects/{id} tasks carry waitingOn (store.WaitingOnByTask: ref, project, pending / approved, the task there, its status and agent); the card shows a blue line "Waiting on <projects>" and one tag per request (waiting-logic.js, tested: "⇢ Backend · T-12" opens that task, "· approval" dashed opens that board while the request waits for approval there).
Done (replies in the agent chat): Reply on an agent's message (hover / focus; workspace.js startReply) puts a bar above the field (Replying to <agent> + the excerpt, × / Esc drops it); POST /api/agents/{id}/messages takes replyTo (JSON, or a multipart field with files). team.UserReply checks it is a KindMsg of the same agent's chat (else ErrReplyTarget, 400) and saves messages.reply_to + reply_quote (migration 065; store.QuoteOf, max 600 characters, cut at a word); the turn shows "User, replying to this earlier message of the chat:" with the excerpt as > lines, then the text (team.texts). The reply draws the quote above its bubble (.msg-quote, click = scroll to the original with a highlight, or a toast when it is not loaded). UserMessage = UserReply with 0.
Done (default hooks): new projects (CreateProject / CreateProjectWithTeam, so the form and the wizard) start with store.DefaultHooks (store/default_hooks.go), inserted in the creation transaction, off (the user turns it on per project), created_by NULL (the user's): "Document new endpoints on Done" (entered_column done, instruction: when the task added or changed HTTP endpoints, one documentation/<route-path>.md per path, framework-agnostic; generalized from the SelfAWB Admin project's rule). Only with Store.DefaultHooks on (set in cmd/hobstack main), so test stores start with no rules. Existing projects are not touched.
Done (own confirmation dialog): no browser confirm() anywhere: static/js/dialog.js confirmDialog(message, {title, ok, cancel, danger}) -> a promise of a boolean (Enter / the confirm button = true; Cancel, Esc, a click outside = false; one at a time, focus restored, holds the keyboard: the code explorer's window listener skips keys while .hs-dialog-overlay is up). Without a title the first "...?" sentence is the title and the rest the body (dialog-logic.js splitConfirm, tested). Every call site passes a verb for the button (Delete, Discard, New chat...) and danger for destructive ones (red button + "!" badge). The mods' hs.ui.confirm uses it too (takes the same options). Theme hooks .hs-dialog* in docs/themes.md.
Done (usage limits, switch and back): a run that fails with "You've hit your 5-hour / session / weekly limit · resets 9:50pm
(Europe/Bucharest)" (runner.IsLimitError, LimitReset; IsAccountError covers it) no longer goes to Review as "Run failed": team.limitHit
(team/account_limit.go; also for handover and brainstorm runs) marks the account used up (account_usage.limited_until, migration 067; the time
from the message, else the last rate_limit_event, else 30 min), puts the task back in Queued and pauses the project with store.PauseForLimit
(projects.limit_wait + the reason; a project paused by the user is left alone). Every minute team.CheckLimits starts a limit-paused project
again once its account resets and moves a project back to its own account (projects.home_account, 0 = Default) once that resets.
team.SwitchAccount (POST /api/projects/{id}/switch-account {accountId} -> {later}) records the way back and is applied only between runs
(t.switches: Reconcile starts nothing for the project and applies it once no run is active); store.SetProjectAccount starts new sessions as a
manual change does; a project paused by the limit starts again on the new account. While moved, the project keeps its own account's MCP
sign-ins (store.SignInAccountID = COALESCE(home_account, account_id): Atlassian's OAuth has nothing to do with the Claude account). Choosing the account in Settings drops the way back
(DropSwitch); deleting an account clears it as a home. saveUsage now records the run's own account. GET /api/projects/{id} and /api/needs carry
usage (web/account_limit.go: account, until, waiting, home, switchTo with each one's until); UI: the USAGE LIMIT card in Needs you
(workspace.js limitNode, Switch to <account>, used-up accounts disabled), the board's line ("Paused: Claude usage limit on X · resets at
21:50…" + Switch to; "On Y while X is used up · back … at 21:50" + Switch back now), the bell row u:<pid> (one click per working account);
usage-logic.js (tested) resetText / switchChoices / usageLine. Notifications key u:<pid>.
Done (New project asks where it starts): step 1 of the wizard is setup-start.js (setup-start-logic.js tested): A folder on this computer | A git repository | From scratch, nothing chosen at first, then only what that needs;
model and account under Options. The description is required only when there is nothing to read (setup.EmptyDir: no files or only .git; GET /api/setup/folder?path= -> {exists, empty}), else it is an optional note. Git: POST /api/setup/clone
{url, dir} (devstate.RepoURL: https / http / ssh / git / git@host: and owner/repo = GitHub, never local paths or ext::; devstate.Clone into <dir>.cloning-<hex>, renamed at the end, an existing folder with files refused, the user's own git access, no
password prompts) answers one JSON object per line ({progress} ..., then {path, empty} or {error, command, git}: devstate.CloneError says what to do, on which computer, with the command that signs git in); closing the request cancels it. Create goes to #/p/<id>/chat, where the root lead's first message (web.leadHello, only with
setupId, so not for projects the assistant makes) asks what to start with; no run is started for it. The folder mode (agents for a folder of a project) keeps its own step 1.
The chat beside the proposal (step 3, hobstack-chat.js) is the assistant's: its name, picture and personality (setup.Manager.Persona, set by web.SetSetup; chatTurn puts them in the turn, so the analyst's session and its system
prompt stay), a conversation of its own, not the one of #/kai; the Ask Kai button hides while it is on the page.
Done (git from the start): a new project's empty folders become repositories (web.startGit, on only through SetStartRepos in main; devstate.StartRepo: init.defaultBranch or main, .gitignore, "First commit"; not inside another repository, a folder with files is left alone;
setup.EmptyDir counts .git + .gitignore as empty). A repository with no remote (GitState.hasRemote) has the address form in the Git panel: POST /git/{folder}/connect {url, commit} (commit of the changed files, remote add origin, pushWithHooks; a push not made takes the remote out
again; devstate.ConnectError says why). Worktrees: devstate/worktrees.go, "N worktrees" in the bar and a tab in the Git panel (branch, folder, changed files, last commit; read only).
Done (folder used by another project): GET /api/folder-overlap?path=&project= (web/folder_overlap.go, tested: the other
projects whose folder is the same, holds the path or sits in it; ~ expanded, relative paths ignored) and folder-overlap.js
overlapNote(input, exceptId): an amber note under a folder path in the wizard's step 1 and the project form's Folders
("This folder is already in the project <link>", "inside a folder of", "holds a folder of"), re-checked as you type /
Browse. Only a warning: two projects on one folder can be on purpose.
Done (pictures in README): the board (hero, under the description) and the section "## Screenshots" (task, team, chat, projects) from
docs/images/*.png. The pictures come from the landing page (hobstack-landing/app/src/assets/hs-*.png), shrunk with sips to 1600 px
width (~1.6 MB all); they are design captures with demo data ("Meridian Auto"), not from the real app.
Done (own window on macOS, spec in docs/superpowers/specs/2026-11-18-hobstack-app-window-design.md): HobStack opens by default in an NSWindow with
a WKWebView (cmd/hobstack/window_darwin.go, Objective-C next to the menu bar) on the UI at 127.0.0.1; window_other.go = browser (Linux).
The preference "Open HobStack in"
(App window / Browser, Settings > App) and the size / position / zoom in <data>/app.json (internal/appprefs, saved with a
delay on move / resize / zoom). main.openUI decides window or browser; a second start = POST
/api/app/show (old version: browser); after an update --show-window only if the window was open (restartArgs). In the window:
the Dock icon comes from Info.plist in HobStack.app, and outside the bundle (local build, tar.gz) from dockicon.png
(NSApp.applicationIconImage, hsSetDockIcon); the menus HobStack / Edit / View (zoom only: no Reload / Back / Forward, no swipe gestures) / Window, confirm / alert / prompt as sheets, NSOpenPanel for
input file, other origins and target=_blank in the system browser; when closed it hides (the page stays), leaves the Dock; a click on the Dock
reopens it; Quit from the Dock / logout = a clean stop (NSTerminateLater). Outside the bundle macOS names the app after the
executable file (Mission Control, Cmd+Tab; setProcessName and an embedded __info_plist do not change it, verified), so
scripts/build.sh on macOS writes the local build as ./HobStack (removing the old file first: a rename over "hobstack" keeps
the lowercase name; ./hobstack still runs it, the file system ignores case). The UI knows about the window through window.hobstackApp: a[download]
goes through POST /api/app/download (the server calls its handler, ~/Downloads, "name (2).ext") + /api/app/reveal.
In full screen the window keeps app.json fullScreen, never its frame there (window = the one it comes back to); a start opens it in full screen again. It is shown only a cycle after the switch to a regular app, FullScreenPrimary: earlier it lay over another
app's full screen as a guest. Closed in full screen, it leaves that first (windowDidExitFullScreen -> hide).
Done (own window on Windows, plan in docs/superpowers/plans/2026-11-19-hobstack-app-window-windows.md): a Win32
window + WebView2 through github.com/wailsapp/go-webview2 (pure Go, the release stays CGO_ENABLED=0; cmd/hobstack/window_windows.go),
on its own thread (LockOSThread, COM STA, per-monitor DPI), the WebView2 data in <data>/webview2. Without the WebView2 Runtime
(webviewloader) = browser and the reason in Settings. X / Alt+F4 / Ctrl+W hide the window, Ctrl+, = Settings; WebView2's browser keys (F5, Ctrl+R, Alt+Left, Ctrl+F, F12...)
and swipe navigation are off (Settings3 / Settings6), the shim cancels the mouse's back / forward buttons; editing keys and zoom stay. External links, target=_blank, window.open and the title go through window_shim.js (injected,
JSON messages to Go, verified by parseBridge in window_logic.go: http/https to another origin, the /api/ files opened
with target=_blank and mailto, re-escaped; only in the main page, after the page's handlers). A WebView2 that does not start
(error / 20 s) = one more try after 2 s, then browser until restart; the library does os.Exit after the error callback,
so onError closes the window and stays in the message loop. Before the restart after an update closeWindow closes the
controller (vtable Close) so the new process finds <data>/webview2 free. WM_DPICHANGED = RasterizationScale;
hidden / minimized = PutIsVisible(false). The WEBVIEW2_* set by the library are removed from the environment (the agents do not inherit them).
The second start calls AllowSetForegroundWindow before /api/app/show. Not yet tested on a real Windows machine.
Done (system notifications, spec in docs/superpowers/specs/2026-11-19-hobstack-notifications-design.md): the package
internal/notify (Watcher, logic only): "<Project> finished" / "is waiting for you" when a project that ran at least one run on a
task sits stopped for 60 s (pause = stopped; a new run cancels), "<Project> needs you" for the new items in Needs you (stable
key per card, gathered for 10 s; "waiting" no longer comes if "needs you" left just then). At startup what exists is "seen".
web.NotifySnapshots (the same sources as "N need you", the short row per card), Viewing (POST /api/app/viewing from viewing.js:
the open project + focus, expires at 45 s; then nothing is sent). Switches: Settings > App (app.json notifyDone /
notifyNeeds, PUT /api/app/notify) and per project in Instructions (projects.notify, migration 040, PUT /api/projects/{id}/notify).
cmd/hobstack/notify_loop.go every 5 s (each notification in the log); macOS: UNUserNotificationCenter in HobStack.app (click =
the project), otherwise osascript with no click; Windows: the icon's balloon (NIF_INFO, click NIN_BALLOONUSERCLICK); Linux: notify-send
(--action --wait, not on old versions). Click = openUI on url#/p/<id>; an already open window moves to the hash (windowHash).
UNUserNotificationCenter and the Windows balloon not yet tested (verified on macOS only the osascript path).
Done (menu bar status, short design in docs/superpowers/specs/2026-12-25-hobstack-menubar-status-design.md): on macOS the status item shows the H
plus ⚡N (active runs) and !N (the Needs you items of every project, as the notifications count them; zero counts hidden), and its menu lists RUNNING
(one row per active run: "<project>  T-N  <title>" or "<agent> · chat / brainstorm", the run's age) and WAITING ON YOU (the notification lines,
newest first, no time last; red = Item.Urgent: stuck, blocked command, failed account, usage limit), 8 rows each then "+N more" (opens HobStack),
then Open / Quit. A row opens #/p/<pid>/tasks/<id> or #/p/<pid>. The notification loop builds it every 5 s from the same snapshots:
notify.Item has TaskID / At / Urgent, notify.Snapshot has Running (team.ActiveRuns, activeRun.started); cmd/hobstack/menubar_logic.go
buildMenu (tested) -> setMenuState (JSON to Objective-C only when changed; the menu is rebuilt in menuNeedsUpdate:; no-op off macOS).
Done (project tabs, spec in docs/superpowers/specs/2026-11-19-hobstack-project-tabs-design.md): project-tabs.js,
on the top bar's first row (ui.topbar -> tabStrip) on all pages; with the tabs off only the current project's tab shows, and the tab's
tooltip carries the project's state (status, category, need you). The open project enters
the queue by itself (max 8, the oldest that is not current leaves); x / middle click closes (the current tab -> the neighbor); each
tab remembers the last address in the project; Cmd/Ctrl+1..9; colored initial, teal dot (Running) and amber number (needsCount),
re-read every 15 s. localStorage "hobstack-tabs" / "hobstack-tab-routes" / "hobstack-tabs-off" (Settings > App "Project tabs").
Settings > App "Close tabs I haven't opened for" (Never / 1 h / 4 h / 12 h / 1 day / 3 days / 1 week; "hobstack-tabs-max-age"): each
tab keeps when its project was last on screen ("hobstack-tab-seen", the current one refreshed on every redraw / every 15 s) and the older
ones close on their own, never the current one; only Monday-Friday time counts (weekdayMs, local time), so tabs do not close over the weekend,
and "1 week" = 5 weekdays (the old 7-day value is mapped); a tab with no time yet starts counting then (project-tabs-logic.js pruneTabs, tested).
The tab's x always keeps its place (visibility only), so the tabs do not move on hover.
A right click on a tab (tab-menu.js) pins it: "hobstack-tabs-pinned" (+ "-leads"), pinned first (pinnedFirst, tested), the pin in the x's place (click = unpin), never pruned nor pushed out, not counted in the 8.
The transition between pages (app.js route): the new page is drawn hidden (.view-pending, absolute over #view) while the old one
stays on screen faded (.view-leaving, only under the top bar: .ws-body on a project); when r.view ends (or after 2.5 s)
the old one leaves, scroll to top and an opacity fade (no transform: it would move the fixed elements). The thin .route-progress bar
appears after 120 ms. Everything off with prefers-reduced-motion.
Done (light task list): GET /api/projects/{id} sends the tasks without description / result / feedback (the board
does not show them; the modal takes the whole task from /api/tasks/{id}); a project with 475 Done tasks: 2.3 MB -> ~0.37 MB. Done
stays paginated on the page ("Show N more"); server-side pagination (groups by threads, search) only if still needed.
Done (Finder in front): on macOS the folders / files opened from HobStack (the links in chat, Show in Finder) go
through opener.Native = cmd/hobstack/finder_darwin.go: NSWorkspace (openURLs with activates / activateFileViewerSelectingURLs)
after yieldActivationToApplication to Finder (macOS 14+). With `open` from the background Finder became active, but its window
stayed under the HobStack window. Without cgo / on other systems: the system commands, as before.
A file whose app is a browser opens in the user's default browser (opener.Browser, macOS): Edge takes .webm / .svg over when it is installed.
Done (Windows window at DPI scale): everything looked small at 125% / 150% because go-webview2 v1.0.23
(ICoreWebView2Controller3.PutRasterizationScale) sends a pointer instead of a double, and Embed turns off scale detection
(raw pixels), so the page stayed at 1.0. window_windows.go putRasterScale calls the vtbl directly with
math.Float64bits (like PutZoomFactor; correct only on amd64, the only Windows build), at startup and at WM_DPICHANGED,
with a log on error; scaleFromDPI (window_logic.go, tested) = DPI / 96. GetRasterizationScale from the library is correct (out pointer).
Done (Library defaults, spec in docs/superpowers/specs/2026-11-25-hobstack-library-defaults-design.md): "Default for all
projects" on a published item (library_items.is_default, migration 041): it goes into all projects on the latest version.
store.EffectiveInstalls = the project's rows + virtual installs (FromDefault) for the published defaults without a row;
EffectiveSecrets = the global keys (library_default_secrets, a fallback for any project that has the item) overridden by
the project's values. Build / inputsHash, recordLibraryUses, install_mcp and the Library page in the project use them.
Turning off in the project = an enabled 0 row (DisableInstall); turning on the flag deletes the enabled rows (they move to
default), the turn-offs stay; InstallWithSecrets on a default deletes the row (all install paths turn the default back on); Install (Publish, the
source project) no longer turns a turned-off row back on and does nothing on a default. install_mcp on a turned-off default = a request in Needs you.
PUT /api/library/{id}/default {default?, secrets?, clear?} (on turn-on: SkillAvailable in the projects that get it);
itemView.defaultSecretsSet / offIn, projectLibraryView.fromDefault, secretView.global. UI: the toggle and "Global keys" on
the item's page (removing the flag asks for confirmation), the Default label in the lists and in Instructions > Library ("Latest vX", "global").
Done (tabs in Instructions, shown as "Settings" in the UI since the hooks work: the button on the project's top bar, the breadcrumb, the tab title and the hints say Settings; code and docs still call it Instructions): the page #/p/<id>/edit has the tabs General (Brief, Folders) | Team (How the team works, Agent
sessions) | Linked projects | Commands | Skills | MCP servers | Tools (Tools only when the project has tools), centered, no side column;
General and Team in two columns from 1200 px, the other tabs one column (max 880 px). The first four are panes of the one form (Save sends them all; an invalid field shows its tab first), the Library ones
show the number turned on; ?tab=team|links|commands|skills|mcp|tools in the address (changed through replaceState, the panes stay in
the page, so unsaved fields are not lost). libraryInstalls(pid, kind, onRows).
Done (always-loaded skills): a skill otherwise loads only when its description matches (verified: the 3 defaults
had not been called at all). "Always load": the global flag library_items.always_load (on the skill's page, under Default for all projects;
PUT /api/library/{id}/default {alwaysLoad}) and the project's choice library_always (migration 042; Instructions > Skills, "global" /
Reset; PUT /api/projects/{id}/library/{item}/always {on: true|false|null}, null = follows the flag). store.AlwaysLoadIn decides;
library.Build puts in the turn the line AlwaysLoadLine ("load each of these with the Skill tool, unless it is already loaded in this
conversation": in a resumed session it does not reload). Only the skills turned on in the project. Verified with claude 2.1.332: it calls Skill first.
Done (project memory, spec in docs/superpowers/specs/2026-11-27-hobstack-project-memory-design.md): facts and
decisions with a key (area.topic), a one-line summary (max 140), optional text (max 4000), author, task and history
(project_memory / project_memory_versions, migration 043; store/memory.go, max 200 active per project). The MCP tools
remember / recall / search_memory / forget (team/memory.go) for all agents, and in chat; not for the draft, wizard, brainstorming.
The index (prompt.MemoryIndex: pinned, then recent; max 40 rows / 3000 characters, "N more") goes into the turn next to the Library
lines, not into the system prompt (sessions stay); brainstorming sees it without tools. The rule howMemory in the system prompt.
An entry pinned by the user cannot be changed / deleted by agents (an error that tells them to notify the user); a write on a
deleted key revives it unpinned, and Restore / Undo keep the pin. API /api/projects/{id}/memory, /api/memory/{id}...
(409 on an existing key); the Memory tab (memory.js, #/p/<pid>/memory/<id>: a table Key / Fact / Agent / Task / When with a filter by key area
(the part before the first "."), and an inspector on the right with the selected entry, Edit / Lock / Delete inline and the history;
container queries: below 1080 px of width, e.g. with the agent drawer open, the inspector sits above the table), the SSE event "memory". The active list has inIndex
(prompt.MemoryIndexShown, the same limits as the index); when they do not all fit, the tab shows the warning "The memory index is
full" and the label "When it matches" on the entries left out. Verified with claude
2.1.332: the lead saved a decision from chat by itself, and a new session answered from the index.
Done (names for new agents): static/js/agent-names.js (AGENT_NAMES, 419 plain first names, one word each, no everyday English word since names are drawn bold in texts,
no "You" / "Kai"; before 2026-12-28 a list of funny names); randomAgentName(taken, avoid) picks a free one, otherwise "New agent N". The wizard (new project and per folder) offers the analyst
20 random free names from the same list (internal/agentnames, names.txt kept equal to agent-names.js by a test; Session.names, the line
"Names to use for the new agents" in the turn) and its rule says to use them as written. The AI draft gets 10 free names the same way ("Names to choose from"), and add_agent's
name is optional: without one, team.freeAgentName picks a free name (not in the team nor in open agent requests) and the result
says it. The New agent page comes with the
proposed name and the 🎲 dice in the field (another name; it does not count as touched, so the AI draft can replace it); the new agent on the canvas also takes a name from the list.
Done (agents' context, spec in docs/superpowers/specs/2026-11-28-hobstack-agent-context-design.md): migration 044,
projects.task_sessions + context_limit (Instructions > General "Agent sessions": a new Claude session per task, auto-clear over N
tokens, 0 = off). The table task_sessions (task, agent -> session; store/task_sessions.go) and team.sessionFor (sessions.go): a run
with no task or the setting off = the agent's session; an existing session on the task = resumed; a task started before the setting (has finished runs,
nobody has a session on it) = the agent's session once, with --fork-session; otherwise a new session; never another
agent's session. messages.task_id (also in migration 044, store.Message.TaskID): the answers to ask_user (q.TaskID), the approvals that wake
the agent (wakeAgent: commands, Enable Shell, skills) and the Reopen note with no stage (noteOnTask) belong to the task; chat, comments
and notifications stay NULL. With a session per task, the run on a task gets only its own notes (notesOf), the notes with no task (and those
whose task is no longer Queued / In progress at the agent: chatNotes) first start a chat run (the task stays Queued), and on pause
they wake the agent only the user's messages with no task; with the setting off, as before. In
startRunOpts, any run on a task with no session to resume gets on an already worked task "Earlier attempt on this task" (report and files; the feedback is in TaskTurn), and with the setting
off (the agent's session is also cleared at the threshold); only with a new session on the task: "Requested in chat:" (the message from the
"requested" step, max 1500) first, then "Earlier work in this thread" (PriorBlock). start_task asks for a self-contained description (the task
can start on a new session, with no conversation); NotifyTurn has "Parent task T-N". runs.context_tokens / context_window (runner) and agents.context_tokens / context_window / handover_due;
UI: ui.contextChip, a chip "CONTEXT 182K / 1M" with a fill bar against the auto-clear threshold (or the model window; amber from 80%, red at the limit) in the chat head, compact in the task modal. Over the limit, handover_due: a
HandoverTurn turn (the agent saves its lessons / plan with remember, expires_in_days for what is temporary), then
store.ClearAgentSession (like New chat) and the note "Session cleared at <N> tokens..." (without "lessons saved" if the handover did not reach
done); with the threshold turned off in the meantime, handover_due is only deleted. The context ignores assistant messages with usage 0. The keys lessons.<agent>. (prompt.LessonsPrefix, from
feedback) appear first in the agent's memory index. Memory has a TTL: ttl_days / expires_at (MaxMemoryTTLDays 90), remember with
expires_in_days, renewed on recall, a sweep every minute (team.expireMemory) = forget by HobStack with the reason "expired";
recall on an expired key says "expired on <date>". Stats: the cards "Sent back" (the Done tasks in the period sent back,
%) and "Avg context" (average runs.context_tokens per task / in chat), in StatsTotals (SentBackPct, AvgContextTask, AvgContextChat).
Done (memory that is read more): a summary over 140 characters from an agent is cut at a word and kept whole at the start of the text (store.ShortenMemorySummary; the user's own writes are still refused). prompt.CodeNotesForTask gives the text of the code notes on the task's files
(changed by its thread, or named in its title / description: pathWords, noteNamed), max 3 and 5000 characters; the others stay lines. When the rules index does not fit, matchingFirst puts the ones that match the task (in chat: the user's messages) right after the locked ones and the agent's lessons.
Done (code notes, spec in docs/superpowers/specs/2026-12-10-hobstack-code-notes-design.md): project memory also holds code notes, short maps of
how a flow or area of the code works, so agents read less code. Migration 055: project_memory.kind ('rule' = every old entry | 'code'), paths (JSON
[{folder, path}], max 20, a file or a folder), confirmed_at; project_memory_versions.paths; project_memory_runs (store/notes_runs.go). One key space,
the kind is fixed at creation (a write of the other kind is MemoryKindError, 400 through the API; a duplicate key on POST is ErrMemoryExists, 409); code notes are always permanent (the store forces ttl 0); rules keep MaxMemoryEntries 200, code notes MaxCodeNotes 300.
store/code_notes.go resolves paths (absolute, "<folder name>/path" or relative to the writer's folder / the first folder; one folder never strips a
folder-name prefix, with several the prefix wins unless that target is missing and the home-relative path exists), refuses a new path that does not
exist (the ones a note already had stay) and computes staleness: Done tasks with task_changes on the note's paths accepted after confirmed_at, or
missing paths (amber badge, task refs). The MCP tools remember / recall / search_memory take kind and paths (search is ranked by words and
paths; recall shows the paths and the staleness; only a write confirms a note, an unchanged one included, which also moves its task_id so the writer's own task never flags it); the turn (prompt/memory.go) lists the rules index as before plus code
note hints for the task's files, and the rule howCodeNotes (in the system prompt: read the note first, write one after learning a flow) makes each agent start a new Claude session once after the update. internal/codenotes: the init run ("Map the code into memory" /
"Refresh code notes"), modeled on cartograph: read-only sonnet run started only by the user, one per project, 30 min, works with the team stopped,
only remember (code) / forget (code only) / search_memory / recall, author "HobStack", its cost not in Total cost; the last run is saved
(notes_runs). API: kind / paths on POST /api/projects/{id}/memory and PUT /api/memory/{id}, entries with kind, pathLabels (folder names), confirmedAt,
stale {tasks, missingLabels}, POST /api/memory/{id}/confirm, GET /api/projects/{id}/memory/map (-> {status, last}, not inside GET /memory), POST .../memory/map
(409 while running) and .../map/stop; the SSE event memory. UI (memory.js, memory-logic.js, tested): a Rules | Code switch with counts, paths and the stale
badge on rows, in the inspector paths that open the code explorer, Mark as checked, Edit with a folder select per path, the init button, status
with Stop and the last run's summary; the index-full warning applies only to rules.
Code areas (short design in docs/superpowers/specs/2026-12-11-hobstack-notes-coverage-design.md): codenotes.Areas splits the folders'
code files (git ls-files) into areas (the project folder and containers such as app / src / internal / Domains split into subfolders, 300+
files split too, under 3 files left out, tests / vendor / lang / docs skipped, max 80); a code note covers an area when one of its paths is the
area or inside it. The init turn lists the areas with their notes and asks for every area to be covered (biggest uncovered first, one note
per main flow over 60 files). The areas live only in the turn: the UI shows no coverage, only the notes the run wrote. A project just created
(POST /api/projects, the wizard / package create) whose folders have at least one code area starts the init run by itself
(web.autoMapCode, in the background; an empty folder starts nothing).
Done (working skills): planning, debugging, test-first, verify come with HobStack (internal/web/seed/skills, adapted from Superpowers by Jesse Vincent, MIT, each with its LICENSE; seedWorkSkills, once each, made_by "HobStack", default for all projects).
A description alone hardly ever makes an agent load a skill, so Build adds the "Working skills:" line (library/work_skills.go: when to load which) for those that are on and not always loaded. A user's own skill of the same name is left alone and gets no line.
The Memory tab's note on a full list has Tidy up: a message to the root lead (memory-logic.js tidyText), which lists every rule with search_memory "*" (team.allRules).
Done (skills from chat, spec in docs/superpowers/specs/2026-11-28-hobstack-chat-skills-design.md): in the chat with an agent,
`/` as the first character opens the list of the skills turned on in the project (GET /api/projects/{id}/skills, from library.Build.Skills:
exactly what goes into the plugin; held 30 s in workspace.js). Choosing writes "/<name> ". When the run starts, team.requestedSkills
looks for "/<name>" (and /hobstack-library:<name>) at the start of the messages written by the user (runOpts.Asks = team.userAsks from the
run's notes; the agents' notes do not ask for skills; with a new session on the task also the chat request that started the task) and
adds library.RequestedLine (loads the skill with Skill and follows it for that message); an unknown /x stays text. mentions.js
has a shared picker (attachPicker) for @ and / (attachSkills, slashAt, filterSkills: starts with, then contains).
Done (project map, spec in docs/superpowers/specs/2026-11-29-hobstack-project-map-design.md): the Map tab (#/p/<pid>/map/<key>,
static/js/map.js + static/map.css, both loaded with the tab) shows named Mermaid diagrams of how the project works, with markdown notes.
They are drawn on request by the cartographer (package internal/cartograph, modeled on internal/draft): a read-only run (Read / Glob /
Grep / LS + the MCP tools save_diagram / delete_diagram, Caller.MapRunID), one per project, 10 min timeout, works with the team stopped,
with --add-dir on the project's other folders and the linked projects' folders; the turn lists the folders with ids and the traffic between
the projects (store.LinkTraffic). Modes: full (Generate / Refresh; may delete), one (Refresh this), ask (+ Draw…, or the "What should it draw?" field on the empty page), fix (Fix with AI, with the
browser's parse error). Migration 045: project_diagrams (key, title, mermaid, notes, nodes JSON; max 12 per project) and project_maps
(drawn_at only after a successful full run, the last model and cost, last_error). Staleness per diagram (store.DiagramStaleness): tasks
done now with task_changes whose latest accepted / user_accepted is after the diagram's updated_at; amber from 5. Nodes with a file open the
code explorer (a linked project's file opens that project's explorer). API /api/projects/{id}/map (GET, POST {mode, key, ask, error, model},
/stop, DELETE /diagrams/{key}); the SSE event "map". Mermaid 11.17.2 (MIT) vendored in static/vendor/mermaid, securityLevel strict.
The canvas reaches the bottom of the window (notes under it); on open a small diagram is scaled up to fill it (fitView growOnly; a
large one stays at scale 1) until the user zooms / pans (view.moved); Fit fits it fully; Full screen (setFull) puts the title row +
canvas over the page (z 25, under the modals), refitted, Esc exits.
Done (two-row navigation, spec in docs/superpowers/specs/2026-11-29-hobstack-two-row-nav-design.md): the top bar
(ui.topbar / ui.projectTopbar, --topbar-h 113px) has two rows on every page. Row 1: logo, project tabs, + (focuses the field), and on a
project the team (the root lead first as a chip with idle / working / paused, then the avatars) and Start / Stop team; the update badge.
Row 2 (a grid: left | center | right): the main nav, the breadcrumbs or the project's sections (Tasks, Files, Memory, Map,
Brainstorm, Stats as one group), the shared field (omnibox.js, max 640 px, centered in the window while the sides fit) and the page's
buttons at the right edge (Open, Instructions, + Task on a project; Open has "Code explorer" first, then, on a project with several folders, "Folder" (this project's folders as
"<name> — <path with ~>"), then Open in Folder / Browser / Editor). The breadcrumbs, the status chips and
"Chat with <root>" are gone from the project page. The field: Cmd/Ctrl+K focuses it from anywhere (the bar rises over the modals while
focused, body.omni-up); empty = recent projects, then a "+ New project" row (the AI wizard, #/setup; with text it shows after the projects when the text starts a word of "new project" / "create project"... or contains one: omnibox-logic matchesNewProject, tested; Cmd/Ctrl+Enter = a new browser tab); typing = the current project's tasks (the board's rule: title without diacritics or
T-N; open first, then Done by most recent; max 6) and the projects (max 5); Enter opens the task's modal / the project (Cmd/Ctrl+Enter
= new browser tab). With the assistant available, a "✦ Ask Kai" row comes first when nothing matches or the text looks like a
sentence (Enter opens the assistant's panel with the question sent), the matches below it, and "Send to <root>" (the text as a chat message
to the root lead, opening that chat) is the last row; without the assistant, no match = Send to <root> only. The Projects page keeps
its own table search instead (Cmd/Ctrl+K focuses it). The pure logic is in omnibox-logic.js, tested with
`node --test scripts/jstest/*.test.mjs` (Node 22; a directory argument does not work).
Done (promo demo kit, W-73 from Probe Videos): agentdash/.demo/ (gitignored) is an isolated demo instance. run.sh starts it with
HOME=.demo/home on port 7788, a fake claude in fakebin/ that streams stream-json and calls the app's own MCP, and HTTP(S)_PROXY on the closed
127.0.0.1:9, so there's no network. seed/ fills an empty DB through internal/store (`run.sh reset|stop|status`). promo-kit/ has brand.md
(palette, fonts, taglines, do-not list), flows.md (exact labels with file:line), 23 screenshots at 2x, 7 MP4s and the logos. Nothing
changed in internal/ or cmd/; the only repo change is the /.demo/ line in .gitignore.
Done (linked-projects demo shots, W-191 from Hobstack Landing): .demo/linked/ is a second isolated demo (own HOME, port 7789, built from tag
v1.7.1): Storefront linked with Mobile App, Payments API and Marketing Site. Its README has the steps to recreate the three PNGs in
screenshots/linked-projects/. The task window names the linked project and W-N; the linked T-N shows only in the board tag.
Done (commands Claude Code cannot verify): with Bash allowed, claude still refuses (dontAsk = denied) a command it cannot
check, e.g. `rm` in the same command as `bash -c` / `$(...)` (verified with claude 2.1.332; each part alone passes, and with no deny
rules too). For an agent with Shell, a Bash denial that no command rule and no fixed deny explains (team.recordDenials) no longer
makes a card in Needs you (it had only Dismiss and left the task In progress forever): only the denied event; on a task the run's end
puts it back in Queued with a note to split the command or use a script (unverifiedNote, at most maxUnverifiedRequeues = 2 per task,
then the run ends as any run without report_done); in chat a note in the thread. The prompt rule howShellSimple for agents with Shell.
Done (first start: setup, tips; it replaces the text intro of docs/superpowers/specs/2026-11-30-hobstack-onboarding-design.md): setup-first.js maybeShowSetup on the first #/ (after claude-setup.js, never with the
update window or inside another machine's frame): a panel at the bottom (.first-setup) over the real, inert page; steps in setup-logic.js STEPS (tested: every zone of theme-logic ZONES has its place): how you work, theme, navigation, board, projects,
chat, done. Each pick is PUT /api/appearance at once and the page behind is the one it changes (pageOf: Kai / a board / Projects). A pick equal to the theme's own value is no override. localStorage "hobstack-setup-step" = where a reload goes on,
"hobstack-intro-done" = done; a workLayout already chosen elsewhere = done. Skip keeps the choices. Settings > Interface "Set up again" resets both and the tips. The drawings of the zones are in layout-tiles.js, shared with Settings > Appearance.
onboarding.js keeps the tip card of each page's first visit ("Got it"; texts in TIPS by onboarding-logic.js pageKey, tested; localStorage "hobstack-tips-seen"), none before the setup is done.
Done (HobStack - Creator): web.SeedCreator (seed_creator.go, from main at every start; once per installation, seeds "creator-project"; a deleted one stays deleted) makes a project in <workspaces>/hobstack-creator with one lead for themes and mods, the
documentation in reference/ (themes.md, mods.md, two examples; rewritten when the version changes it; internal/web/seed/creator kept equal to docs/ by TestCreatorMatchesDocs), a first message and, on a HobStack with no other project, two held starter tasks, which ask the user what they want (several ask_user in one run) before anything is made.
The MCP tool install_theme {path, use} (every agent; team/install_theme.go, web/install_theme.go): the agent's folder goes through themes.ImportFiles with no approval (a theme has no code); use switches HobStack to it only for work the user asked for
(requestOf or a ByUser task); a theme of the same name is replaced only by the project that made it (theme_makers, migration 083; importing or removing it by hand clears the row).
Done (MCP sign-in, spec in docs/superpowers/specs/2026-12-02-hobstack-mcp-oauth-design.md): remote MCP servers that need OAuth
(Atlassian and the like) are signed in from HobStack. A sign-in belongs to one project or to one Claude account (scope 'account', scope_id =
claude_accounts.id, 0 = Default); a project uses its own connected row, otherwise its account's (store.EffectiveMCPOAuth, projects.account_id
NULL = 0), resolved at every proxied request and at Build, so a project that changes its account uses the new account's sign-in at once.
Package internal/mcpauth: discovery (RFC 9728 protected resource, RFC 8414 authorization server), dynamic client registration, PKCE S256, the
resource check, one refresh lock per connection key store.MCPOAuthKey (item, scope, scope id: two projects on one account share one lock and
one refresh) and RefreshLoop (refreshes before expiry). Migration 046: library_items.auth and mcp_oauth; migration 047 rebuilt mcp_oauth keyed by
(item_id, scope, scope_id) (the 046 rows kept as 'project'; the OAuth scope column became oauth_scope); no FK on scope_id, so
DeleteProject / DeleteAccount delete their rows. Claude never gets the token: the project's MCP config points to the proxy
/mcp-proxy/<secret>/<projectID>/<name>, which adds a fresh token of the effective connection per request (a 401 = refresh + one retry; a final
401 signs out the connection actually used, only while the rejected token is still the current one). library.Build: connected = the proxy URL;
not connected = the server is left out, with SignInLine in the turn and Build.NeedsSignIn; runner Outcome.NeedsAuth comes from system/init. Team:
the card (access_requests kind mcp_auth, one per (project, server)) goes to Needs you and does not hold tasks; MCPConnected / MCPDisconnected(key)
act on store.MCPOAuthUsers (an account's connection: the projects on it with the item on and no own connected row; a project's: that project).
Routes: POST /api/projects/{pid}/library/{id}/oauth/start {scope: project|account} (account = the project's account), DELETE
.../oauth?scope=project|account, GET /oauth/callback ("Connected to <server> for <project>" / "for all projects on <account>"). The install-time probe
reports NeedsOAuth (the server is installed anyway, not connected). The item view's oauth.connections lists the accounts used by the projects with the
item (Default first), then the projects with connected (effective) / via (project / account / "") / accountName; the project library view's
oauth is the effective state + via. UI: Connect asks where (mcp-signin.js, a details menu: "All projects on <account>" first, "Only this project");
the Library item page lists Claude accounts then projects ("via <account>", "Own sign-in", "Not connected", Use own sign-in / Reconnect /
Disconnect); the Needs you card (accessView.accountName) and Instructions > MCP servers (library-cards.js signIn: on each turned-on remote
server the project's state, "Connected via <account>" with Reconnect / Use own sign-in / Disconnect, "Connected · own sign-in" with
Reconnect / Disconnect, otherwise Sign in needed + Connect and the last error; re-read on window focus); SSE event mcp_auth to the projects that use the connection.
An AUTH_TOKEN set by the user still wins (no OAuth then). Verified with the real Atlassian server (com.atlassian/atlassian-mcp-server, claude 2.1.333): sign-in from HobStack, then a run had it "connected" with 26 tools. Linear, Notion and Sentry advertise dynamic client registration too; GitHub (api.githubcopilot.com) does not (it stays AUTH_TOKEN).
Done (floating button, spec in docs/superpowers/specs/2026-12-03-hobstack-floating-button-design.md): Settings > App
"Floating button on the desktop" (off by default, applied at once) shows a round 48 pt HobStack button above all windows, on
every Space and over full-screen apps (cmd/hobstack/floating_darwin.go: a borderless, non-activating NSPanel at the status
level). It hides while HobStack itself is the active app (NSApplicationDidBecomeActive / DidResignActive) and comes back when another app is.
Click = openUI (like Open HobStack in the menu bar); a press that moves 4 pt or more drags it, and the origin is saved
in app.json (floating, floatPos). floatOrigin (floating_logic.go, tested) keeps the saved origin only while the whole button fits
on a connected screen, otherwise the bottom-right corner of the main screen's visible frame, 24 pt from the edges. GET /api/app
has floating / floatingSupported, PUT /api/app/floating {on} (409 where not supported). macOS (cgo build) only; elsewhere the
switch is not shown (floating_other.go).
Done (Atlassian in Library): at startup web.SeedLibrary adds once per installation the published remote MCP item
atlassian-mcp-server (https://mcp.atlassian.com/v2/mcp, auth oauth, no project install, not a default), unless an MCP item on
the host mcp.atlassian.com already exists; the seeds table (migration 048) records it, so an item the user deletes is not added again.
Done (effort per agent): agents.effort (migration 049; "" = Claude Code's default, no flag) goes to claude as
`--effort <low|medium|high|xhigh|max>` on every run of the agent (team.args), so it changes without New chat; models.Efforts /
ValidEffort (from claude --help 2.1.337; haiku accepts the flag too), checked in team.CheckAgentFields, served in /api/info "efforts".
PUT /api/agents/{id} without "effort" keeps the saved one (agentInput.Effort is a pointer). UI: the Effort select (ui.effortSelect)
next to Model on New agent, in the agent editor and on each agent at step 3 of the wizard; the chat head shows "Sonnet (high effort)".
The wizard's propose_setup and add_agent take an optional effort (enum models.Efforts): the analyst's rule leaves it empty for most agents
(high for a lead / reviewer on hard work, low for mechanical work); an unknown value in the proposal falls back to "" like the model,
add_agent refuses it; AgentSpec.Effort travels in agent_requests.spec (JSON, no migration) and the Needs you card shows it. Not in the AI draft.
Removed (community packages): packages (a team + workflow as hobstack.json, installed from the Gallery, applied to a project or used
for a new one, Share as template, published with gh) existed from migration 050 and were removed entirely on 2026-12-15 (the spec stays
in docs/superpowers/specs/2026-12-07-hobstack-community-packages-design.md as history): internal/pkgs, the /api/packages, /api/gallery/package,
/share and /api/projects/setup/from-package routes, store.PackageBundle, the wizard's package mode, package-apply.js / package-share.js.
Migration 061 drops the packages / project_packages / published_packages tables and startup deletes <data>/packages (best effort).
The Gallery stays, mods only: package internal/gallery (gallery.go: the index from config.GalleryURL / HOBSTACK_GALLERY_URL http/https,
10 min in memory, the last good copy in <data>/gallery.json; an older index's "packages" list is ignored; indexbuild.go: the builder,
topic:hobstack-mod; source.go: ParseSource for the mods' and themes' GitHub links), GET /api/gallery -> {index: {mods}, status}
(web/api_gallery.go, 503 without SetGallery), cmd/hobstack-gallery + scripts/gallery (the Action, every 30 min, writes index.json only
when the mods change; a failed search keeps the old file). gallery.js is one page (#/gallery; ?tab=mods from old links shows the same):
the install bar, the installed mods and "From the community" (gallery-logic.js modCards / filterMods / sortMods, tested); a gallery that
cannot be reached is told in that section, not as a warning at the top.
In the UI the Gallery is called Mods (2026-12-15): the main menu item, the page title, the tab title, Settings > Mods' link and the
onboarding tip say Mods, and the address is #/mods (#/gallery still opens it). The code keeps the name gallery (gallery.js, the menu id
"gallery" for menuSection / data attributes, /api/gallery, internal/gallery).
Done (themes with layout variants, spec in docs/superpowers/specs/2026-12-07-hobstack-themes-layout-design.md, format in docs/themes.md):
a theme is a folder (or .zip, or a bare .json for colors only) with theme.json schema 2 (schema 1 = name / colorScheme / vars): vars (the
palette plus --sans / --display / --mono = a bundled family or system-ui / serif / monospace / rounded, --radius / --radius-sm / --border-w
in px, --shadow none / soft / deep, --glow), layout {nav top|side|rail, board columns|list|grid, chat drawer|docked|floating, card
normal|compact|large, density normal|compact|airy, projects table|cards|list, brand icon|name, menu top|side}, fonts (woff2, use text / display / mono),
background {image, opacity (default 1), blur 0..40, fit cover|contain|tile}, css, preview. Package internal/themes:
Parse (the only validator; Default and the built-in names are taken), CheckCSS (theme.css refused with the line on @import, any backslash,
url( / image-set( / src( outside the theme's own files, expression(, behavior, -moz-binding), Store (built-ins from the embedded
static/themes/<slug>/, which shadow an imported folder of the same slug and cannot be removed or replaced; imported in <data>/themes/<slug>/,
written through a staging folder; hidden paths (.git/, .gitignore...), README* and *.md other than LICENSE.md are skipped before
counting (ignoredEntry), so a git checkout or GitHub's Download ZIP imports; limits 50 files / 10 MB / 2 MB per file / css 200 KB / name 40; OFL.txt / LICENSE kept and exported but
never served; Rev = a hash for ?v= cache-busting). API (web/api_themes.go): GET/POST /api/themes, DELETE /api/themes/{slug}, GET
/api/themes/{slug}/export (zip), GET/PUT /api/appearance {theme?, overrides?}, POST /api/appearance/migrate (the first version's localStorage
"hobstack-themes" uploaded once; a built-in name maps to the built-in), GET /themes/{slug}/{file...} (allowed types only, nosniff, a sandbox CSP
on SVG); app.json theme (slug, "" = Default) + appearance {nav?, board?, chat?, card?, density?, projects?, brand?, menu?} (missing = from the theme);
the SSE event "appearance" (also after re-importing the active theme) and a refetch on focus. UI: theme-logic.js mergeAppearance (override > theme > default) / fontFaceCSS /
backgroundCSS (html::before, z -1), theme.js (the html attributes data-theme / data-nav / data-board / data-chat / data-card / data-density /
data-projects / data-brand / data-menu, the vars, color-scheme (app.css reads --radius-sm (default --radius - 1px: task / Needs you cards; buttons -2px, fields -1px),
--radius (+2px columns / Needs you, +4px modals), --border-w (1px) and --shadow (unset = each surface keeps its own; set = modals, the
agent panel, menus); the defaults are pixel-identical to the look without a theme), <link id="theme-css"> after layouts.css, the cache "hobstack-appearance" read by the inline bootstrap in
index.html), static/layouts.css (every variant, gated by those attributes; under 1100 px nav -> top and chat -> drawer; --nav-w
and --topbar-h 61px for side / rail; the --sp-* density scale). ?theme=default ignores theme and overrides for that load
(no cache) with the bar "Reset appearance to Default" (and a note at the top of Settings > Appearance). Settings > Appearance (appearance-settings.js, #/settings/appearance; the tabs Theme / Layout, the choice kept only while the page is open): theme cards
(preview or swatches, Built-in / Uses custom CSS / Current, Export, Remove), one Import theme… button and drag and drop on the section (theme-logic.js importKind tells a .zip, a bare .json and a folder's files apart; a dropped folder is walked, hidden entries skipped; asks before replacing),
Layout rows with schematic tiles and "From theme", Reset to theme; everything applies live. Built-ins:
Default; Neon night (the old neon-night.json palette, side / grid / docked / large / projects cards / brand name / menu side, its own glow + stars in theme.css, Orbitron OFL woff2 as --display, a night
city skyline bg.svg at 0.18, neon edges on .col / .task:hover / .modal); since 2026-12-28 also Lilac TTY, Daylight (light), Obsidian and Rebel (moved from examples/themes;
Sakura went the other way, to examples/themes; themes.builtinOrder). The five keep --muted / status colors at 4.5+ and --dim at 3.6+ on their cards. The grays between a theme's colors (--fill, --fill-low, --dip, --press, --canvas,
--node, --amber-hi, --red-hi, --red-ink, --pink, --sky, --code) are not set by themes: app.css :root has Default's values and html[data-theme]:not([data-theme="default"]) mixes them from the theme's colors; no fixed gray or accent rgba in app.css / layouts.css / map.css. The stable contract for theme.css (attributes, variables, hook
classes) is in docs/themes.md. Decorative effects (glow, stars, petals, scanlines, grain, the old fx / data-fx / Effects tab) were removed from the system: themes draw their own in theme.css; themes.Parse still accepts an old `fx` field and ignores it, and an old app.json / PUT with appearance fx is ignored. TestBuiltinThemesValid (internal/web) imports every built-in folder like a user theme.
The projects zone (the Projects page): projects.js view() builds the table (the same markup as before), the cards (.proj-cards, a grid
of .proj-card tiles: the colored initial as on the project tabs, name + badges + star, the status line, the category label that filters,
lead + team, progress, the activity bars and the cost) or the list (.proj-list of .proj-row lines, wrapping under 700 px); the pieces are
shared helpers (starButton, projectBadges, teamStack, progressBar, activityBars, costBlock...). A MutationObserver on data-projects rebuilds
the view in place and re-runs filter(), so the search and the category stay; the styles are in layouts.css, scoped by class.
Done (project avatars and the theme-driven sidebar, spec in docs/superpowers/specs/2026-12-08-hobstack-project-avatar-sidebar-design.md):
a project can have an avatar (an uploaded image) instead of its colored initial. projects.avatar (migration 051; "" = the initial,
"image:<16 hex of the PNG's sha256>.png"; emoji avatars existed briefly and were removed: migration 052 clears them), changed only through store.SetProjectAvatar (UpdateProject never touches it).
web/api_avatar.go: PUT /api/projects/{id}/avatar takes multipart "image" (max 512 KB, must sniff as PNG and fully decode with image/png,
max 1024 x 1024; the server re-encodes it with png.Encode and stores only its own bytes in <data>/projects/<pid>/avatar/; anything else = 400); changes of one project are serialized and the old files deleted after the row is
saved; DELETE resets it; GET .../avatar/{file} serves only the current image (image/png, nosniff, immutable cache). project-mark.js
projectMark(p, cls) is the one place that draws a project's mark (img / the initial on toneOf, exactly as before;
the parsing in project-mark-logic.js, tested): the project tabs (row 1 and the side / rail list), the Projects table / cards / list and the
recent-projects rail. Instructions > General has the Avatar field (avatar-field.js, saved at once): Upload image… (drawn into a 256 x 256
canvas with a centered square crop, sent as PNG; SVGs are rasterized), Remove. Two more layout zones for themes: brand icon|name and menu top|side (themes.Zones, appprefs overrides, data-brand / data-menu,
Settings > Appearance rows). ui.js barRow1 always holds span.logo-name ("HobStack") after .logo and, last, nav.side-menu (Projects, Library,
Gallery, Settings from MAIN_NAV, shared with row 2's mainnav: a 16 px icon + label each, aria-current on the route's section from
menu-logic.js menuSection, tested: #/, #/setup*, #/new = projects; #/library*, #/gallery*, #/settings*; project pages none); both are hidden
by default (pixel-identical Default). layouts.css: brand name shows the name in --display beside the logo in the sidebar, and on the top bar
only from 1280 px (rail: never); menu side with nav side / rail (from 1101 px) makes the menu the sidebar's last grid row, pinned at the
bottom (the tabs scroll, the team and the update badge above it), icons only with the label visually hidden in the rail, active / hover
like the project tabs, and hides .tb-row2 .mainnav; with nav top (and under 1100 px) the menu stays on row 2. Neon night: brand name +
menu side. .logo-name / .side-menu are in docs/themes.md's stable contract.
Done (weekly feedback prompt, short design in docs/superpowers/specs/2026-12-08-hobstack-feedback-prompt-design.md): feedback.js
"What's missing in HobStack?" (textarea, Don't ask again / Later / Send on GitHub). Send opens GitHub's new-issue page on
config.UpdateRepo prefilled by feedback-logic.js feedbackURL (title = first line, max 80; body = the text, max 4000, + "HobStack v<ver> · <OS>";
template=feedback.md: .github/ISSUE_TEMPLATE/feedback.md gives the label feedback to anyone; no labels= parameter, which needs triage rights); the user submits it there, the app holds no token. app.json feedbackNext /
feedbackAsk (nil = on); GET /api/feedback {due, ask, repo, version, os} (the first call only sets next = now + 7 days, web.feedbackDue),
PUT {ask?, snooze?} (snooze = now + 7 days: Send, Later, Esc, outside click). app.js calls maybeAskFeedback after the first route: once per
page load, 5 s later, only after the intro and never over .cs-overlay / .upd-overlay / .modal-overlay. Settings > General > Feedback: the
weekly switch and Send feedback… (the same popup at any time). Report a bug: the same popup with kind "bug" (other texts, template=bug.md: .github/ISSUE_TEMPLATE/bug.md gives the label bug; it does not move the weekly question), in Settings > General > Feedback and, with Feedback, under the side menu's links (ui.js sideMenu .side-extra, shown only with menu side; feedback.js imported on click).
Done (write and shell always on): every agent has the tools write and shell, whatever its row says: store.AlwaysTools,
added by scanAgent / insertAgent / toolsJSON (store.WithAlwaysTools), so the wizard, add_agent, packages and old agents all get them.
Shell still goes through the command rules and the fixed denials; a run with no task stays read-only (prompt.ReadOnlyTools drops
write, changes go through start_task). The UI no longer shows "Write files" / "Shell commands" (ui.TOOLS: packages, git, web), the
Needs you buttons Enable Shell / Allow writing files and POST /api/access/{id}/enable-shell|enable-write are gone. The no-shell branches in team (computed command requests, Enable Shell) are unreachable.
Done (agent names in bold): on a project's pages every name of one of its agents is bold wherever it appears in text: markdown
(chat, reports, descriptions, conversation, memory, map notes), the user's messages, the chat's event rows, task titles on cards and
in the modal, and the Needs you texts (questions, agent / MCP / project requests, fill-ins). md.js setAgentNames (set by workspace.js
renderAll, cleared by app.js off project pages) + agentText (<strong class="agent-mention">); the matching is in agent-mention-logic.js
(tested: exact case, whole words with Unicode letters, longest name first, "You" skipped). Not inside `code` or code blocks.
Project names link to the project: in markdown (md.js plain) and the user's messages (userText), not in agentText's other callers
(titles on draggable cards, Needs you lines), the name of another project (exact case, whole words, 3+ characters; agent-mention-logic.js
projectMentions, tested) becomes <a class="project-mention" href="#/p/<id>">, on any page (Kai's panel too); the list is
project-cache.js cachedProjects (kept loaded by the project tabs), the project on screen is skipped, the regex is rebuilt only when the
list or the current project changes (md.js projectRe).
Done (mods, spec in docs/superpowers/specs/2026-12-09-hobstack-mods-design.md, contract in docs/mods.md): a mod is a folder of trusted JS (mod.json
schema 1 + main.js exporting activate(hs), optional style.css / README / preview) that adds features to the web UI. Package internal/mods
(manifest.go: Parse is the only validator, permissions exec / network / data / notify / clipboard as a disclosure and not a sandbox, places
project-tab / task-tab / sidebar / command / key / link / needs / page, settings form, reserved slugs; store.go: files under <data>/mods, staging, zip /
folder / GitHub / linked-folder sources, limits 200 files / 10 MB / 2 MB per file, settings.json 64 KB and data.json 5 MB at 0600). Migration 053 (mods,
mod_requests). API /api/mods* (list, install, link, enable, delete, update check / prepare, export, settings, error / ok reports) and /mods/<slug>/<rev>/<file>
(content-hash rev); the app-level SSE stream /api/events ("mods", "appearance"; events.Hub PublishApp) beside the project's. Host endpoints
POST /api/mods/<slug>/exec (no shell, cwd only in a project folder or the mod's files folder, 30 s default / 600 s max, 1 MB per stream), /fetch (hosts from
mod.json, 5 redirects, 30 s / 10 MB, private and loopback addresses only when declared literally, dial-time address check; ${setting:key} replaced
server-side, so secrets never reach the page, and settings-filled headers follow redirects to other declared hosts), /data (GET/PUT/DELETE) and /notify; each
checks the declared permission. The MCP tool propose_mod (agents; max 3 open per project, folder read through os.OpenRoot) makes a request in Needs you
(api_mod_requests.go), and the user ALWAYS approves, even with Full autonomy. UI: static/js/mods.js (loader after the first route, the hs API: projectTab /
taskTab / sidebarBlock / command / key / needsCard / page / linkHandler, css, on, background (one page only, navigator.locks), projects / project / tasks / task /
agents / memory / needs / current, createTask / comment / sendMessage / answer / remember / open / openTask / toast, exec / fetch / data / settings / notify /
clipboard, ui, api); a reload imports the new version before unloading the old one, and a failing new version leaves the old one running;
mods-logic.js (tested: key specs, "+" cannot be bound, shift+digit never matches, registry, link matching), mods-install.js (the install screen),
mods-settings.js (Settings > Mods: managing only, the global "Load mods" switch and a link to the Gallery), the Gallery (index topic hobstack-mod), where mods are installed: mods-add.js modInstallBar (GitHub, .zip / files, Link a folder (dev), a folder or .zip dropped on the page; reviewMod is shared with the updates in Settings); the page also lists the installed mods of any source with the Settings rows (modsSettings({ listOnly, alive })). ?mods=off skips the loader for
a page load. hs.openTask from a mod's project tab opens the task modal over that tab ("?task=N" on the address, workspace.js
parseWorkspaceRoute; closing it stays on the tab), elsewhere over the board. docs/mods.md documents it all; docs/examples/mods/hello is the example. At startup web.SeedLibrary also adds once (seeds table) the published,
non-default skill hobstack-mods (internal/web/seed/hobstack-mods/SKILL.md = the workflow + docs/mods.md, kept equal by a test).
Done (examples in the repo): examples/themes/<slug>/ (mixtape, neon-sign, pixel, sakura) and
examples/mods/team-chat/, the ones offered on the landing page. They are not release assets: the landing's Gallery reads examples/ on
main from GitHub in the browser (hobstack-landing app/src/lib/examples.js), links to the folders and gives an install prompt for an agent.
Themes import from GitHub too: POST /api/themes JSON {url} (owner/repo/folder or a github.com link; api_themes_github.go, pinned to the
folder's last commit through skillsrc, shared fetchGitHubFolder with the mods) and Settings > Appearance > From GitHub.
internal/web/examples_test.go imports each example like a user (themes with the built-ins' checks, mods through mods.Store.Stage); the
folder name must be the slug.
Done (Needs you bell, spec in docs/superpowers/specs/2026-12-10-hobstack-needs-bell-design.md): a bell on the top bar's row 1
(needs-bell.js, ui.setTopbarBell, before the update badge; in the sidebar on the "Projects" line (side) / under + (rail)) with the amber
total of everything waiting in every project, open or not. GET /api/needs (api_needs.go) lists the projects with something waiting (newest
item first) with the same lists as the board's Needs you: getProject and the bell share needsOf / needsLists. The panel groups rows by
project; one-click actions call the existing endpoints (work request Approve / Decline, agent request, command Allow on T-N / in project /
Block / Dismiss, package installs, MCP Install / Decline without keys, Nudge, question options + an answer field); the rest has Open.
Only small things are settled in the panel: a question on a task, a long chat question (needs-bell-logic smallQuestion: over 200
characters, more than 3 lines or a ``` block) and a task's steps have no inline answer but "Open task" (row.href
#/p/<pid>/tasks/<id>, also on the row's text; stuck and access rows on a task link there too). Refresh every 15 s, on focus / visibility and after each action; a toast ("<Project>: <line>", "N projects need you") for new rows in a
project other than the one on screen, none on the first read. needs-bell-logic.js (tested) builds rows, keys (as notify_source.go) and
the toast. Stable theme hooks .needs-bell / .needs-bell-count / .needs-bell-panel (docs/themes.md).
Done (your turn on the card): a task card that waits on the user has an amber band at its top (.task-you, above the labels and
the title; it replaces the status line) and these cards come first in their column (the rest keep the most-recent order).
your-turn-logic.js (tested) yourTurn picks the most urgent: an open question on the task ("<agent> asks you"), access requests
on it ("Approve a request"), the user's decision in Review (userDecides), steps left (fillIns, "N steps left for you"), a Review
that waits on "you" (stageName); yoursFirst is the stable sort used in renderBoard. A task whose turn is a question, a decision,
steps or a review (inNeeds: everything but access) is drawn in the Needs you column instead of its own (workspace.js needsTasks,
movedToNeeds, counted in the column's total); its ask_user question and its To fill in card are no longer drawn there (they are
answered / ticked in the task modal); "Mark all done" still counts every fill-in. Chat questions and access requests stay cards.
Done (task summary, spec in docs/superpowers/specs/2026-12-10-hobstack-task-summary-design.md): every task carries short fields
for the user (migration 054: tasks.goal, done_when, outcome, verified, not_done, done_met; store/task_summary.go CleanBrief / CleanReport
with the limits goal 120, outcome 160, lists max 5 x 120). create_task / start_task require goal + done_when (mcp.TaskBrief), report_done
requires outcome and takes verified / not_done / met (1-based Done when numbers; mcp.Report); the rule howSummary for every agent, TaskTurn
lists Done when, the lead's report note gets the ✓ / ○ checklist. The New task form has an optional "Done when" (one per line, max 5;
team.UserCreateTaskFull). HobStack computes the status line (team/status_line.go: Status(StatusFacts) applies fixed rules in order: an
account error of the latest run (runner.IsAccountError: auth, 5-hour / weekly limit, subscription, no API) first, then waiting for your
answer / approval / decision, blocked, stopped, open subtasks / linked projects, working / turn, queued (after T-N), reviewer / lead, Done ·
accepted by; " · sent back N×"); GET /api/tasks/{id} has statusLine. The task modal opens with the summary (task-summary.js +
task-summary-logic.js, tested): the state + status line, Goal / Done when / Outcome / Verified / Not done, then Left for you; with a summary
the description and the report fold under "Full description" / "Full report" (only with a goal or an outcome; a Done when list alone keeps the description open); Done when shows ✓ / ○ only once there is an outcome, before that (and on a root's own tasks, which have no report_done; TurnContext.NoReport drops the "report met" hint) a plain list; old tasks keep the old layout under the status line.
The agent's ask_user question box sits right under the summary on every task (above the folded sections and the tabs).
The Review line names the agent that actually decides (decisionOwnerIn); HobStack's own acceptance reads "accepted automatically";
a status line that fails is logged and the modal opens without it. The summary checks return every problem in one error, and a list
field in another shape ("a", a JSON-encoded list, a non-string item, met 1.7) is refused, never dropped (mcp strictList / strictInts).
met stays in report_done's schema on every task (the tool list is per run, not per task). The New task form checks Done when
(5 items, 120 characters) before sending; server errors say "Done when".
The New task form is a modal (workspace.js openTaskForm), opened over any section of the project by + Task, a column's
"+ Add a task" (the stage preselected); Esc / a click outside ask before
dropping filled-in text or files. It no longer opens above the board.
Done (how it works on tasks): report_done takes an optional how_it_works {flow (max 600), parts (1-12 x {name 80, file 200 relative
to the agent's folder, role 160})}, the same schema for every caller (mcp.argHow: wrong shapes refused, every problem in one error;
store.CleanHowItWorks). It is required when the run changed code with Edit / Write (runner.Manager.ChangedFiles; team.isCodeFile: anything but
docs / text / data / config (.md .txt .json .yaml .toml .lock ...) / images / PDF; unknown run = not required). Saved in tasks.how_flow / how_parts
(migration 059), replaced only when given (a later report without it keeps the old one); GET /api/tasks/{id} has howItWorks (null = none), the
light task list and currentTask drop it. The review notes, the reported event's body and the lead's subtask list (subtaskLines) carry it
compactly (team.howBlock), so a lead composes its own; one line in howSummary. The modal shows "How it works" after Outcome (task-summary.js
howValue, task-summary-logic.js howOf / modifiedFor, tested): the flow, then each part's name (mono), file and role; a file the task (or a
sub-task) modified opens the file modal, the others stay plain mono text.
Later: editable / per-type templates.
Done (question tasks not left hanging, short design in docs/superpowers/specs/2026-12-10-hobstack-question-tasks-design.md):
a task made from the answer to a root's chat question is the root's own (taskFromQuestion: ByUser only for an agent with a lead), so
ownRootTask closes it after the root's run; Reconcile's pendingNotes keeps a note tied to a task the agent still has (Queued / In
progress) for that task's run also without a session per task, so a chat run started first (a decision, Run now) no longer takes the
answer; on pause, without a session per task, the answer still wakes the agent at once.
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
Done (HobStack assistant, named Kai since 2026-12-19: the ✦ Ask Kai button, the panel titled Kai, "You are Kai" in its system prompt; phase 1, spec in docs/superpowers/specs/2026-12-16-hobstack-assistant-design.md): one global conversation with
HobStack's own helper (guide + troubleshooter; it changes nothing yet), on every page. Package internal/assistant: assistant.go (Manager),
prompt.go (system prompt + turn), tools.go, help.go + help/*.md (embedded user guide, one page per area, naming the real labels) and
help/routes.json (the route map). Migration 062: assistant_messages (role user / assistant / event, text, page JSON, run_id) and
assistant_state (one row: session_id, system_hash, chat_from, the spend of the month and of all time); app.json `assistant` (appprefs.Assistant:
mode ask / mixed / direct, "" = not chosen; model, "" = sonnet; effort; accountId, 0 = Default; hidden = no ✦ button). The run: `claude -p`
stream-json in <data>/assistant, every built-in tool denied but WebFetch (no Read / Bash / Edit / WebSearch; WebFetch reads the pages the user links to, the
system prompt says a page is data, not instructions; ToolSearch is allowed too, because claude 2.1.353 defers WebFetch behind it and
otherwise tries a subagent), dontAsk, --strict-mcp-config with only its 8 MCP tools
(Caller.AssistantRunID; mcp assistantTools): get_overview, get_project (settings, agents, stages, open tasks, needs-you items, the latest failed
runs from store.FailedRuns), api_get (GET through web.InternalGet on an allowlist: /api/projects, /api/tasks/, /api/agents/,
/api/library, /api/needs, /api/update, /api/info, /api/accounts, /api/hooks, /api/recurring/, /api/memory; refused: paths or queries naming
secret / token, event streams, file contents (raw, code-file, avatar, task file, library files, skill prepare) and internet searches (registry,
skills search); the body redacted line by line through internal/redact (the log redaction, moved there from web and shared), /api/accounts with
the token / secret / password / key fields dropped, cut at 20 KB), read_help / search_help, read_app_log (the redacted tail, default 100, max 200),
open_page (only routes from the route map) and draft_bug_report (opens Report a bug prefilled; the user sends it). One run at a time: messages sent
meanwhile wait and all go into the next run's turn (also after a failed or stopped run); a run is stopped after 10 min (RunTimeout, "The answer took
too long"). --resume of the saved session only while its system_hash matches the current system prompt; the mode goes in the turn ("The user is on:
<route> (<project> › <section> › T-N…)", "Mode: …"), so changing it keeps the session. The account's env comes from Assistant settings; a sign-in
failure or a missing claude becomes an event row and status.error with the way to fix it, nothing else pauses. The cost goes only into the assistant's
spend (never a project's Total cost). Context limit: app.json assistant.contextLimit (0 = 150K, appprefs.DefaultAssistantContext; -1 = never;
else 10000..1000000), Assistant settings "Start a fresh session after"; finish checks the run's init event (runner Outcome.Init: claude_code_version, tools, each MCP server's status): a run that got no mcp__team__ tool and called none (assistant.toolsMissing; seen with claude 2.1.318 on Windows, server connected, zero tools) adds the event row "Kai's HobStack tools did not load in this run (Claude Code <v>; tools server: <status>)..." and a log line; assistant_state.context_tokens (migration 063) keeps the last
run's runner ContextTokens; past the limit finish drops the session and adds the event row "Context reached NK tokens; the next message
starts a fresh session.", and a run that does not resume gets a recap of the last 6 visible messages (400 characters each) before its
turn (Manager.recap); Status has context / contextLimit, drawn as a quiet ring in the panel's head (assistant.js drawContext: muted, amber from 80%, red at the limit; the numbers in its tooltip). Routes: GET /api/assistant {status, mode, prefs, spend, messages since chat_from}, POST /api/assistant/messages
{text (max 8000), page} -> {message, status} (the status read after Send: a run that could not start is already working false + error; 503 after
Manager.Close), POST /stop, POST /new-chat (409 only on assistant.ErrWorking), PUT /api/assistant/settings (publishes "settings" with the prefs + "status",
so every open tab follows). The app event "assistant" on /api/events: message, status, settings, navigate {route, clientId} and bug_report {title, body,
includeLog, clientId}; navigate and bug_report act only in the tab whose clientId (sessionStorage "hobstack-client-id") sent the run's own last
message (run.clientID), not a message queued behind it. finish saves the answer, session and spend before it drops the run; cmd/hobstack calls
Manager.Close before the runner's Shutdown on every exit / restart (no queued message starts a run after it). A deleted account chosen in
Assistant settings gives the row "...was deleted; choose another: #/kai/settings", and the select shows "(deleted account)". Phase 1 has
no change tools: the first-use card and Assistant settings add "For now I guide you and open pages; making changes for you comes in a later version." UI: assistant.js (the amber "✦ Ask Kai" pill .hs-assistant-button, round under 760 px with a red dot for an unread answer, and the floating panel
.hs-assistant-panel, both stable theme hooks in docs/themes.md, Expand / Minimize kept in localStorage "hobstack-assistant", --hsa-right keeps
them clear of the agent panel; markdown answers with the routes they name as links, "working…" + Stop, New chat, the first-use mode card), Settings
→ Assistant (app-settings.js assistantSettings: mode, model, effort, account, the button switch, spend, New chat). ⌘K: assistant-logic.js
looksLikeSentence (tested: ends with "?", or 4+ words starting with an English / Romanian ask word) puts "✦ Ask Kai" first (also when
nothing matches), the matches below it and "Send to <root>" last; Enter on it opens the panel with the question sent. The guide is checked by
help_test.go: every route a help page names is in routes.json, and TestRoutesMatchTheRouter matches routes.json against app.js's router,
workspace.js's tabs, settings.js's sections and projects.js's form tabs. Done (assistant phase 2, the first areas): Kai changes things. internal/assistant/changes.go: the change tools update_project
(name, goal, context, category, max_parallel, full_autonomy), add_agent, update_agent (name, role, model, effort, lead, reviewer
("-" = none), responsibilities, instructions, background, done_def), remove_agent (detach), set_library_item (on / off), create_task,
start_team, stop_team (mcp assistantTools, one schema each; its create_task is answered by AssistantTool, never the team's). Each call =
one batch (migration 066: assistant_batches id / status proposed|applied|dropped|undone|failed / tool / project / title / ops JSON /
changes JSON / note / error / decided_at; assistant_messages.batch_id, a chat row of role "batch"): the server validates (names ->
ids, models.Valid / ValidEffort, unique agent name), writes the card's lines from the current state (Change {label, from, to}), and a
value already set makes no card. The mode decides (mustAsk): not chosen / ask = Proposed; mixed = tasks and start / stop team direct,
the rest Proposed; direct = direct; Full autonomy on and a Library item on always Proposed (note on the card). Apply / Undo run
through the app's own routes (Deps.APIDo = web.InternalDo: PUT /api/projects/{id} with the current fields + the changes, PUT
/api/agents/{id}, POST agents / tasks, PUT .../library/{item}, POST stop / resume; DELETE agent / task for Undo), so every check and
event of the pages holds; the op keeps before / after; Undo checks every op first (refused when a value changed since, or the task
left Queued) and then writes. Routes POST /api/assistant/batches/{id}/apply|drop|undo (409 when already decided); GET /api/assistant
has batches; the app event "batch". The user's Apply / Drop / Undo goes into the next turn ("Since your last turn"). UI: assistant.js
batchNode (status badge, "label: from → to" with "more", Apply / Drop / Undo), assistant-logic.js batchStatus / batchActions /
clipValue (tested). Second round (internal/assistant/changes_more.go): set_stages (the whole list by name, ids kept by name;
Undo puts the old list back), create_recurring / update_recurring / delete_recurring (POST / PUT / DELETE the recurring routes;
the schedule as {kind, every_hours | at, weekdays}; Undo of a delete re-creates it), add_folder / update_folder / remove_folder (PUT
/api/projects/{id} with the folder list; Undo of a remove puts its agents back on it), install_mcp (POST /api/library/install-mcp
with projectId; secrets = the keys' names only, a remote server only AUTH_TOKEN; the card (BatchView.keys) has a password field
per key and POST .../apply {keys} passes the values to the install as secretValues, never saved with the batch; missing values =
400 and the card stays Proposed; description required) and install_skill (skills/prepare github + skills/install; Undo = off in the project, the item stays).
Always Proposed besides the first ones: new Library items, folder add / remove / path change. A task Kai creates has the history
"Created by you (via Kai)": web.InternalDo marks its requests with a context value (viaKey, web.viaOf; a browser cannot set it),
UserTaskInput.Via. InternalDo's timeout is 2 min (the MCP probe, the GitHub fetch). Not done: hooks, keys, linked projects, accounts.
Done (Kai as the general assistant, spec in docs/superpowers/specs/2026-12-27-hobstack-kai-general-assistant-design.md, four plans dated 2026-12-27 / 28):
(1) Page: #/kai (kai.js, kai-logic.js tested; first in the main menu): the panel's own chat moved there (assistant.js attachChat) and the work of every
project on the right (GET /api/work + the bell's data; `chats` = the agents at work with no task on a message the assistant sent or on their team's notes, rows "in chat" in In progress; what the user writes in a chat is not listed; re-read on the app event "doing"). A task's link on the page (or in its window) opens the window over the page: #/kai/p/<pid>/tasks/<id>
(kai-task.js: reads the project and its stream; task-actions.js = the window's actions, shared with workspace.js). The project filter is agent-picker.js with
what = "project" (picker-logic.js matchChoices, tested). While it works: a bubble with dots, last in the
list, and Stop by the field; the text a run writes before a tool call is read from its stream and saved at once as role "aside" (assistant/aside.go, max 4, not in
woken runs, not in the recap). (2) Persona: app.json assistant name / persona / avatar (Assistant settings -> Persona; persona.js;
promptFor puts it before the rules, a new prompt hash = a fresh session). It never changes what Kai may do. (3) Work tools (assistant/changes_work.go):
create_project / delete_project (always Proposed), message_agent, answer_question, comment_task, decide_task, move_task, stop_task, resume_task, delete_task,
get_task, get_agent_chat; op.Before = the state the card was proposed on, checked again at Apply; `then` on every change tool: after the user's Apply a run
goes on with it (goOn). Messages and history steps say "(via Kai)" (migration 071). (4) Following (assistant/follow.go, follow_state.go; migration 072:
assistant_follows / assistant_follow_items / assistant_events, messages.taken_run, tasks.origin_run): no polling. events.Hub.OnProjectChange (the coalesced
"projects" change) -> Manager.ProjectChanged compares only that project's follows (compare: pure, tested; `seen` JSON on the follow) and saves the news with the
seen state in one transaction; CheckFollows once at start and when settings change; one-shot timers only (20 s gathering, 60 s between woken runs, 60 s quiet
of a followed project). A message's work is found by run ids (taken_run -> tasks.origin_run, the questions' tasks, thread_id). A woken run (run.woken,
wokenTurn) is limited by the server, not the prompt (limitWoken / aloneOn): alone only message / answer / comment / decide on a follow it reports on, max 5
per follow until the user writes or applies; the rest Proposed in every mode; open_page and draft_bug_report refused. At most 30 a day; then, or when a run
does not start (Manager.held), the news are plain rows and stay undelivered. News no longer true are dropped (lookResult.gone), a quit during a woken run keeps them, and a woken
run cannot call follow_work / stop_following (its mandate hangs on its follows). Its own effect is absorbed (applyFollowed holds followMu). start_team without
user_asked is always Proposed. Settings: assistant.followOff, notifyKai; GET /api/assistant follows, DELETE /api/assistant/follows/{id}, app event "follows".
A followed project says nothing of the work of a spell in which the user wrote to its lead themselves (facts.Wrote = store.UserLastWrote, against seen.Stop): the lead tells them. follow_work takes a whole project only in a run that answers a message of the user (answersUser).
Done (a short order is only that): "push it" is not a merge and a push. internal/orders (pure, tested): Read = the user's short messages (6 words) that name or refuse a git step -> the steps left out (push, merge, tag, release; committing is never limited; main / prod / deploy / publish or a longer
message = no limit); Extra = the step a command would add. team/orders.go orderOf: the run's messages, on a task the chat request above it. In every turn (prompt.OrderLine + the order word for word) and in `hobstack command-check` (Decision.Order): refused, no card, the agent offers the step at the end; ask_permission still allows that exact command.
Done (quick answers): a root lead's (any run but a brainstorm card / handover) or the assistant's final text may end with <replies>a | b</replies> (internal/replies: Ask in the turn, Take takes it out, max 4; migration 092 `choices` on messages / assistant_messages),
drawn as buttons under the last message (reply-choices.js; app.css hides them once something newer is under it): a press sends that text as the user's own message. store.ShortReplies = the user's habits in the turn: short messages (5 words, 40 characters) they repeat, 60 days,
no model; one of another project only when used in 2+ projects, and what it answered ("last after") only from this very project.
Done (the assistant is Raphael by default): appprefs/persona.go DefaultAssistantName + DefaultPersona (calm, analytical, a label first; it names nobody, so it fits a renamed one too); app.json name / persona "" = the default (Clean empties what equals it), GET /api/assistant
defaultPersona = what the Persona form shows. The history says "via Raphael" (older rows "via Kai"); the code, the routes (#/kai) and the theme hooks keep the name kai.
Done (the assistant's settings on its page): #/kai/settings = a window over Kai's page (assistant-window.js, app-settings.js assistantSettings), opened from the menu under its name, the mode chip and the panel's ⋯, in tabs (kai-logic.js SETTINGS_TABS, #/kai/settings/<tab>: persona, behavior, about, model, display); no section in Settings any more, #/settings/assistant leads there.
Done (assistant layout, spec in docs/superpowers/specs/2026-12-28-hobstack-assistant-layout-design.md): app.json workLayout "assistant" | "board"
("" = not chosen, shown as the board), read / written through /api/appearance (event "appearance"); work-layout.js holds it in the page
(html[data-work="assistant"]; always the board inside another machine's frame), themes cannot set it. Chosen in the setup's first step
(work-choice.js; Skip = board), on a one-time card on Projects (workOffer) and in Settings → Appearance → Layout ("How you work"). In the
assistant layout the tabs are Kai (kaiTab, no x) and the projects' leads, ids "<project>/<agent>" in their own lists (localStorage
"hobstack-tabs-leads"..., "hobstack-lead-last" = the lead last talked to per project), "+" = agent-picker over the leads (leadPlus). The rules are in
lead-logic.js (tested): leadTabs (a gone lead -> the current one, none -> the project's tab) and leadAddress, asked by app.js route() before every page
(#/p/N -> #/p/N/chat/<lead>; a task over the chat, ?task=, unless the project's own board was the previous address, taken from the hashchange
event's oldURL; null = the projects' list is read first). The page is the project section "chat" (workspace.js placeChat moves the panel's
own head, Team dropdown and chat into .lead-page and back; works in the board layout too, by address; no side panel there; drafts kept per
agent in memory; chatAsks = the agent's chat questions and access requests, the last child of the thread, with no scroll of its own), with kai-work.js workColumn({projectId}) on the right,
shared with Kai's page. What waits on the user with no task is drawn there too (needs-logic.js chatNeeds, the board's own boxes: needBox), so the work column's rows open the chat (#/p/N/chat, or the asking root lead's), never the board; a row pressed in that very chat brings its box into view.
Done (agent avatars): agents.avatar (migration 073; "" = the letter) = "bot:<shape>:<body #rrggbb>:<eyes #rrggbb>", set only by PUT
/api/agents/{id}/avatar {avatar} (api_agent_avatar.go; SSE "agent"; UpdateAgent never touches it); the assistant's avatar is one too, until the user chooses (persona-logic.js DEFAULT_AVATAR, a white flower), or a picture (PUT
/api/assistant/avatar as JSON, else the multipart picture). The shapes: assets/agents-icons/NN-name.svg -> `node scripts/agent-icons.mjs` -> the sprite
static/agent-shapes.svg (symbols bot-<name>, body currentColor, eyes --bot-eyes; the server checks shapes against it) + SHAPES in bot-logic.js (tested
equal). bot.js botMark puts the sprite in the page once; ui.js agentAvatar(agent, size) draws the avatar or the letter: use it wherever an agent
object is at hand (places with only a name, like Memory or Library "Made by", keep the letter). avatar-picker.js pickAvatar / pickAgentAvatar =
the window, opened from the chat's head, the agent's settings and Assistant settings → Persona. A lead's tab shows its avatar, else the project's mark.
Done (own avatar shapes): (1) the root leads of a new project get an avatar in the creation transaction (store/avatar_shapes.go leadAvatars from CreateProject /
CreateProjectWithTeam; avatars.ForLead: a shape and a color the other agents have the least); existing agents are left alone. (2) The user's own shapes: table avatar_shapes
(migration 074; id my-<12 hex of the content's sha256>, max 100), package internal/avatars (Builtin, Shape, Clean = the only validator: path characters, 6 numbers, #rrggbb, limits;
raw SVG never reaches the server), an avatar names one as "bot:my-...:<body>:<eyes>". Upload SVG… (or a drop on the window): svg-import.js reads the file in a DOMParser document
(shapes, use, transforms, simple <style> rules, a mask's black shapes = eyes; pictures, text, effects are named as left out), shape-logic.js (pure, tested) guesses what each part is
(body / eyes / detail / out), fits it in 100 x 100 and finds the eyes; shape-editor.js marks the parts by click or draws plain eyes (height, apart, size). bot.js putShape makes the four
symbols (bot- / eyes- / happy- / shut-) of an own shape with setAttribute only; loadShapes again on the app event "avatar_shapes". API GET / POST /api/avatar-shapes, DELETE /{id} (409 while
an agent or Kai wears it). On a remote machine's tab an own shape falls back to the project's mark. (3) Describe it… / Change it…: internal/avatardraw (modeled on draft: sonnet, every
built-in tool denied, one tool draw_avatars, Caller.AvatarDrawID, 4 min, one at a time, in memory, Kai's Claude account, cost not in Total cost); POST /api/avatar-drawings {ask, from?},
GET /{id}, POST /{id}/stop, app event "avatar_drawing"; shape-draw.js shows the variants, the chosen one goes through the same editor.
Done (no bar above a chat): the chat pages (Kai's and a lead's) have no head bar: .chat-who, a small button centered over the messages (picture + name), whose menu holds the rest
(Kai: state, mode, context, New chat, persona; a lead: role, status, context, New chat, Change avatar, the team's list, Manage team). The board's side panel keeps its head (renderConsoleHead /
renderStrip draw both, by inChat()).
Done (live avatars): bot-live.js liveMark(bot, cls, {place, id, style}) draws an avatar that moves, bot-motion.js (pure, tested) says how. It stands still
unless something happens: idle (nothing moves), under the cursor (hover on its tab / button: the head straightens, the body goes and turns after it, a moment later and softer, and the eyes slide further; how far they go is each shape's own: bot.js eyeRoom reads it from the drawing, bot-logic.js roomOf; blinks; also wakes a paused one),
thinking (a chat run), working (a run on a task), needs (one hop, then the head stays tilted, with the surprised face and an amber "!" at its top left, .bot-bang), paused (shut eyes), the moments done (^ ^)
and error (a shake), hover, click. Used on the tabs, the root lead's chip, the button over a chat, Kai's page / panel / button and the avatar window (agentAvatar(a, size, place), personaMark(cls,
place)); lists and messages keep the still botMark. setBotState(id "a<agent id>" | "kai", state, last run) moves every drawing of one owner; the motion is kept by place + owner, so a redraw goes on.
One loop for all: pace: no frames at all when nothing moves, every frame while reading / thinking (30 a second looked jerky), none with the window hidden or prefers-reduced-motion (still, the paused face stays). The state: team.Doing (memberBrief
doing / lastRun in GET /api/projects) and the app event "doing" at a run's start / end (team.emitDoing); leadState: its own run first, a root lead
also works while anyone of its project's team runs, then what waits on the user (root leads only), then paused.
A body too close to the page color gets a line around (bot-logic faint, .bot-edge). The sprite has per shape bot- / eyes- / happy- / shut- / wow-<name> (scripts/agent-icons.mjs places the drawn faces on the eyes; wowPath in bot-logic.js). Sizes: rail 50 px in a 62 x 60 tab, side 42 px, top 28 px.
Done (files for Kai, message fields): the assistant's chat has the clip, paste and drop too (assistant.js addFiles; paste.js dropZone): POST /api/assistant/messages also as a form (text,
page as JSON, files; 50 MB / 200 MB), saved in <data>/assistant/files, assistant_messages.files (migration 075, JSON), GET /api/assistant/files/{stored} and POST .../open|reveal only for a
file a message has. Its run gets their paths in the turn and prompt.ReadRule on that folder instead of the deny on Read, only while the conversation has files (verified with claude 2.1.358: any other path
is refused); it cannot pass a file on to a task. grow-field.js growField: every chat's field grows with no scroll up to 6 rows, then scrolls.
Done (no internet is not a failure): a run that ends with a network error (runner.IsNetworkError: can't reach the API server, the computer slept) puts its task back in Queued and, when it used no tool, gives its messages back (store.ReturnMessages);
the project tries again by itself after 30 s, 1, 2, 5, 15 min (team/offline.go), at once when the user writes; one note in the chat says so.
Done (the assistant suggests by itself): assistant/ideas.go + habits.go, migration 086 (assistant_ideas = the topics already suggested / asked and what the user decided; assistant_facts; assistant_state.ideas_at). habits.go counts with no model, from what is saved, 60 days back: the user's
messages (shortWords: words that come back in short messages, across projects, because the same request comes in other words), why they send work back, tasks, repeated commands (commandKey), approvals, failures, and what the project already has. The look (Manager.Look): once a local day, 3 min after a
change (ProjectChanged / a finished run, one-shot timers, no polling), only when the user wrote or gave tasks since the last one and has ever written to the assistant; a run of its own (run.look: no session, never resumed nor saved; change tools refused by the server, no WebFetch), stopped as soon as the
user writes (makeRoom) and tried again after an hour; quiet when it leaves no card; not in tests (Deps.Ideas). Tools: get_habits, suggest_idea, ask_question (one a day), remember_fact, forget_fact; suggest_idea also for root leads (team/suggest.go -> SuggestFrom, "What <lead> noticed"). A card is an
assistant batch with a no-op op (opIdea / opQuestion); after Apply the run goes on with its `then` (goOn) through the usual change tools and their approvals. mayAsk refuses what was refused for good (POST .../never), is open, was said yes to, or was put off (Drop = "Not now") under 14 days ago, and more
than app.json assistant.ideasMax a day (0 = 5; ideasOff turns it all off). POST .../answer keeps the answer as a fact. Facts go in the first turn of every session (knownText); the user edits them in Assistant settings (facts-settings.js, /api/assistant/facts, app event "facts"); POST /api/assistant/ideas/look = Look now.
Done (suggestions beside the chat): open suggestions / questions are the section Suggestions of the work column on #/kai (kai-logic.js, only while there are some; GET /api/assistant suggestions = store.OpenSuggestions, also from before New chat), never rows in the chat (assistant-logic.js chatShows). The section has a color of its own (--sky); from the strip its bulb opens the list, and a row there its own window (kai-work.js drawIdea); in the open column it opens in place;
.hsa-ideas = the line over the field where there is no column. assistant/suggestions.go: assistant_messages.about (migration 091) = the suggestion a row is about. Reply: the user's message with about, the turn gets the whole card (aboutText), decide_suggestion settles it in words. An accepted one is done in a run of its own (splitPending, run.about):
no asides, its cards carry about and count as unread only when they wait; the chat draws the summary (summaryRule) with the changes folded under it (madeFor, Undo each), and a card only while it waits or failed. The daily look writes no message, unless it ordered a tool.
Done (skills only the user starts): claude refuses the Skill tool for a skill with disable-model-invocation: true, so Always load and "/name" failed for it. library/user_only.go takes the line out of the plugin's copy (the Library's files stay); one not always loaded is named in the turn as "only when the user asks" (OnlyAskedLine).
Done (the assistant's own skills and MCP servers): Assistant settings → Skills & MCP (own-tools.js, own-logic.js tested; #/kai/settings/tools; GET / PUT / DELETE /api/assistant/library, web/api_assistant_library.go, app event "library"), none at first. Migration 089: assistant_library
(item -> enabled, the tools read from the server, the allowed changing ones), assistant_library_secrets, library_items.assistant_only (installed with `assistant: true`, #/library/mcp|skill/add?for=assistant; ListLibraryItems leaves them out, projects / defaults / install_mcp refuse them), mcp_oauth scope
'assistant'. Borrowed = its own keys / sign-in, else the Library's global keys and its Claude account's sign-in; the MCP proxy's project id 0 = the assistant. library.BuildAssistant gives a run tool names, never a whole server: Reads (readOnlyHint, read by tools_http.go / listLocalTools at turning on and
daily) in allow, Changes = what the user allowed (denied in a woken run), Blocked in deny; AlwaysReadOnly (Jira / Atlassian) can allow none. A server whose tools were never read is left out, with a line in the turn. assistant/own.go puts it in the run (the --mcp-config file with keys is removed at the end; Skill
leaves deny only with a skill on, never goes into allow; the PreToolUse hook `hobstack skill-check` refuses every skill outside the hobstack-library plugin, otherwise the user's own ~/.claude skills load too, verified with claude); a look gets nothing.
Done (agents' own tools; migration 090): a tool brings test.sh (library/own_tools.go TestTool: run in a temporary copy, 1 min, without the environment's keys; missing / failing = the proposal is refused). Risks (text scan, only what is new against the version in use: commands under an Ask / Block rule,
other hosts, network, unreadable files) -> library_items.review, shown on the card (toolReview). team/own_tools.go: propose_library_item with a published tool's name = its next version: no reasons = published at once (PublishToolUpdate moves the installs that were on the version before), else a library_updates row (one per
tool, key lu:<id>, same publish / decline routes; ListOpenProposals returns it with Update). Versions → Use again = POST /api/library/{id}/go-back (an old version's files as the next version). report_tool_problem (all agents): projects.is_tool (Settings → General "This project is a tool") = a work request already approved to
that project's root, else how to repair it. A tool project's root is told to publish (toolProjectTurn, toolNotPublished once per run). The assistant's order_tool (also in its daily look, one a day, commands counted >= 5 times by habits.go) = team.OrderTool, a task for the root; onlyMadeTool: no user review when only the proposal is left.
Done (named links): [name](address) in agents' texts shows only the name (md-link-logic.js LINK / linkTarget, tested; md.js linkNode): http(s) / mailto = <a target=_blank>, file:// and paths = a .path-cand that
paths.js makes clickable (chat: link; the task window: linkNamed, only these); app routes and anything else stay as written. A bare http(s) address is a link too, also in the user's messages (splitWeb / webAddress; not in `code`).
A block or `code` with nothing but open / xdg-open / start commands is drawn as links to what they open (openTargets, tested), and every turn asks for links instead of commands (prompt.LinkLine). In the assistant's chat whole paths in any project's folders are links too (POST /api/assistant/paths|reveal; pathLinker(0)). A right click on a file's link: Open / Open its folder (tab-menu.js).
Done (no bell; needs on the tabs): the Needs you bell and its panel are gone (needs-bell*.js -> needs.js = one read of GET /api/needs + the machines' for the whole page, watchNeeds / refreshNeeds, the toast with Show;
needs-logic.js, tested: rows with no actions; the proxy /api/machines/{id}/api stays, unused by the UI). project-tabs.js shownTabs = the open tabs + waitingTabs (project-tabs-logic.js, tested): a project with no tab gets one (its lead's in the
assistant layout, another machine's too) while something waits there; a closed one stays away until something new waits (localStorage "hobstack-tabs-away"). Work given by the assistant (a new follow, or an applied create_task / message_agent / start_team / resume_task / answer_question) opens the project's tab too, without leaving the page (openForWork, workTabs tested; once per follow: "hobstack-tabs-work"). A lead's tab has no number: the avatar's "!" (.ptab.waits
keeps it while the team works; an amber "!" without an avatar); project tabs keep the number. The root lead's chip is hidden in the assistant layout; Start / Stop team is on row 2 before Open.
Done (Kai does what was asked): every change tool of the assistant takes user_asked; in Mixed mode an asked change is applied at once (planned.asked, mustAsk); Ask me every time still asks, a woken run cannot claim it (limitWoken), and
the `always` ones (Full autonomy, new Library items / MCP servers, folders, create / delete project) still wait for Apply.
Done (tables in messages): md.js draws markdown tables (md-block-logic.js tableAt, tested; .md-table) in chats, reports and descriptions: a column of numbers goes to the right, a wide table scrolls in its frame; the user's own messages stay text.
Done (the work column minimized): » in the work column's head (kai-work.js minimize; Kai's page and the leads' chat, one choice: localStorage "hobstack-kai" min) leaves a 60 px strip, one icon with its count per section; an icon opens a popup at its left with that section's rows (openPop, .kai-pop; Esc, a press outside, the icon again or a row close it), « opens the column. Under 1000 px the tabs stay.
Done (the assistant's unread face): assistant_state.seen_id (migration 076; store.AssistantUnread / AssistantSeen): a page that reports its chat open and focused (viewing.js -> Manager.Seen) marks it read, and Status.unread
makes the avatar's state "news" everywhere (one hop, then the face hey-<name>: happy eyes, open smile, the head to the other side). Without an avatar (picture, star) a dot.
Done (moods of the live avatars): five clicks within 2.5 s make one mad for 5 s wherever it is drawn (bot-motion.js clickMotion / isMad, face mad-, a redder body; bot-live.js stops the clicks on its place, the keyboard still works; on the desktop
the page tells the native button "mad" / "calm"). Only the desktop icon: the cursor on it = a hop and happy eyes (touched); dragged around once (0.85 of a turn) within 4 s or shaken (5 turns back within 1.5 s) (hsFloatButton.drag -> spinBy) = dizzy (dizzy-). None with prefers-reduced-motion. Nothing jumps:
stepMotion blends from the last pose over 380 ms when what it does changes, and the faces fade into each other (.bot-face.off in app.css).
Done (the desktop icon's bubble): while something is unread (Status.nudge = store.AssistantNudge: the newest unread, ask / bad / lines) float.js speaks at 0, 10 min and 1 h of its age (bubble-logic.js, tested: 83 phrases by moment; not while it works,
not twice in 60 s at arrival); floating_darwin.go draws it in its own panel (hsBubbleShow), which stays, also along a drag (hsBubblePlace), until the chat is read; hidden with the icon, told again as it comes back (back()). app.json assistant.bubble: "" phrases | "ai" (assistant/bubble.go: the turn asks for
<bubble>a | b | c</bubble> after the answer, takeBubbles takes it out, assistant_messages.bubbles, migration 077) | "off".
Done (a lead lets the user know): the MCP tool notify_user {text, max 140} (root leads only, any run; team/notify_user.go; the prompt rule howNotify; Claude Code's own PushNotification is denied, it needs Remote Control)
saves one unseen notice per agent (agent_notices, migration 079; a new one replaces it), gone once a page reports that agent's chat open and focused (viewing.js setChatOpen -> POST /api/app/viewing agent -> team.SeeNotice). Shown by:
the lead's tab (memberBrief.notice: "!" and the surprised face on that very lead; waitingTabs opens its tab, also beside another lead's), the desktop icon's bubble before the assistant's own phrases (float.js, GET /api/notices, app event
"notices"; a click opens that chat), a toast for 30 s (also over its own project), the Needs you rows (key n:<id>; not drawn on the board), and a system notification only with no page in front and no bubble (web.noticeSent). While its chat is read, nothing.
Done (a lead's unread message): the final text of a root lead's run, while its chat is not being read, is kept as a notice with message = 1 (team/unread.go, migration 087; never over a notify_user one; opening the chat clears it). The tab: memberBrief.unread -> state "news"
(the happy face; .ptab-news = a dot without an avatar), a closed tab comes back; no "!", no Needs you row, no toast. The desktop bubble / system notification only once nobody of the project works (tellMessages, 4 s after a run's end).
Done (what projects ask each other stays between them): a root lead's run only for a linked project (a Q- question, or the task of a W- request and the news of its subtasks; team/between.go betweenOf, not when the user wrote in the same turn) ends with no chat message and nothing unread:
its final text is saved as a reply with the request's task / request_id, which ChatPage leaves out; the turn says so (ask_user / notify_user when the user is needed); agentView.between = the short line in the chat's "is working" block. The lead that asked still tells its user. After notify_user (activeRun.told) the final text is shown in the chat, else the "!" opens a chat that says nothing; stop_task works there without the user on work that same project asked for (askedToStop).
Done (a lead stops and deletes tasks): the MCP tools stop_task / resume_task / delete_task (root leads, chat runs, only from a user message, requestOf; team/lead_control.go): the task menu's Stop / Resume / Delete on any task of the project, "(via <lead>)" in the history;
a held task is resumed only by a message that names it. A task the lead made itself (not ByUser, not held) it also deletes unasked, when the plan changed ("Atlas deleted it, no longer needed").
Done (signs on the live avatars): one at a time, the most urgent (bot-motion.js leadState / assistantState, FACE, SIGN): "!" needs, "?" asks (only questions wait: waitKind), the plaster hurt (lastRun failed; part of the sprite's hurt- face, as the raised brow of ask-),
the bulb idea (the assistant: an unread suggest_idea card, AssistantNudge.idea / question), "z z" paused (also when only the usage limit waits). bot-live.js SIGNS draws them, still, muted; none while it is mad, dizzy or just done. On the desktop icon keepIn (bot-motion.js, tested) moves a sign back inside the small window, which would cut it when the head leans; a new sign needs its SIGN_BOX.
Done (wake at the end of a long command): the MCP tools run_long_command {command, label, then} / stop_long_command (runs on a task, agents that write; team/long_command.go; the prompt rule howLong). HobStack starts the command
(internal/longrun): `hobstack cmd-run <dir>` in a session of its own (projects/<pid>/commands/<id>/: command.json, output.log, pid, result.json) holds a file lock while it runs, so longrun.Wait hears the end from the system (flock / LockFileEx), no polling, and the
same way after a restart of HobStack (team.recoverLong); a lock let go with no result.json = interrupted. Table long_commands (migration 080). The task waits In progress like one waiting on a linked project (run.go, stuck.go, notWaitingCommand, resumeWaiting,
report_done refused meanwhile); at the end a note tied to the task (how, how long, the plan, the last 3000 bytes of output) and back to Queued; a command that ended before its run did requeues the task at the run's end (LongCommandEndedInRun).
prompt.LongCommandProblem lets through only what it can check for sure: the Ask / Block rules minus the task's grants, package installs, no $( ), heredoc, &, wrappers, code on an interpreter's command line, nor git; refused in a project with an enabled PreToolUse hook.
Max 3 per project, one per task; after 2 h long_ask = asked: Needs you (key lc:<id>), POST /api/tasks/{id}/command/leave or Stop. Stop task / Delete / deleting the project end it (TERM, then KILL after 5 s); Stop team does not. The files it
changes are not in the task's Changes. The Windows side (LockFileEx, taskkill) only compiles, not tried on a real machine.
Done (your decisions in the work column): GET /api/work tasks carry yours (team.UserDecides); kai-logic.js puts yours / held first in their section, amber (section.yours = how many; the strip's number then counts only those). wait-bar.js = the line above the field on
Kai's page and a lead's chat (workColumn().bar; waitingRows: every Needs you row, then the yours + held tasks that are not in it; the title counts them apart, "3 things need you · 1 task waits for your OK", so it agrees with Needs you, without what the lead's page asks right there); × keeps the rows' keys in localStorage "hobstack-wait-away" until something new waits.
Done (the assistant gives work to other machines): message_agent {machine} and api_get {machine} (assistant/far.go; get_overview otherMachines): the message goes through the tunnel (remote.Proxy) to the lead there, op far_message
(always checked again at Apply; not connected = the card stays). Followed as a message: assistant_follows.machine_id / remote (migration 082, no FK on project_id: DeleteProject deletes its own; ids of a far follow are the other computer's, so every
lookup by project id must check MachineID). The other HobStack answers GET /api/agents/{id}/work?messages= (MessageWork = factsFor with no saved follow), compare runs here. No polling: remote.Listen reads its /api/events while something is followed
there (MachinesChanged opens / closes the streams, from machines.OnChange; every opening looks once). A 404 there = an older version: sent, not followed.
Done (split only when it helps, tasks that wait for others): howLead tells a lead to split work only when the parts are independent or need different agents, else one task. create_task takes after (["T-5"], max 5; tasks.after_ids, migration 088; team/after.go): the task
stays in Queued until those are Done (a deleted one no longer counts), Reconcile skips it, its turn then has their outcomes (TurnContext.After). Refused when it would wait for the task being split (that one waits for its subtasks). Shown as "Starts after T-5"
(card, status line, work column); Start now in the task = POST /api/tasks/{id}/resume on a task that is not stopped (startNow); take_task clears it too.
Done (a lead's words leave the bubble by themselves): 5-10 s on screen (bubble-logic.js fadeMs; counted by the native side, hsBubbleFade, not while the icon is hidden nor under the cursor, then hsFloatButton.gone), the unread signs stay; the assistant's own words and reminders stay until read.
Done (reminders): "notify me in 10 seconds", "remind me at 17:00": the assistant's remind_user {text, in_seconds | at} / cancel_reminder (waiting ones in get_overview) and, for root leads, notify_user with in_seconds / at / cancel_waiting (team.NotifyLater). One clock,
internal/remind (table reminders, migration 081, agent_id NULL = the assistant; max 20 waiting each, one timer to the next one, at most 30 s naps because timers stop while the computer sleeps; past due ones are told at startup). Due: the assistant
gets a message with run_id store.ReminderRun (AssistantNudge.say: the bubble says it word for word; a toast in the pages where its chat is not open), a lead a message in its chat + its notice; a system notification as for notices (web.popUp).
Done (avatars each stand their own way): bot-logic.js restOf(bot): tilt 14-24 degrees to either side and the eyes aside, from shape + body color, the same in still and live drawings (motion.rest; LEAN only without one).
Done (no blink in the sidebar): project-tabs.js draw keeps each tab's element while it shows the same thing (kits: id -> {key, node}; the highlight and the href change in place) and a new page takes the old page's row of tabs (keepStrip, app.js reveal);
rail-tip.js does not show a clicked icon's box again until the mouse goes elsewhere.
Done (the assistant on the desktop): the floating button (floating_darwin.go) shows the assistant's icon, alive: a transparent WKWebView (its own non-persistent data store) on /float.html (float.js: personaMark + bot-live with place "float",
/api/assistant + the app stream). The native view over it keeps the mouse (the menu, drag) and tells the page where the cursor is, anywhere on the screens (a global NSEvent monitor for mouse moves, no permission needed; window.hsFloatButton.move -> bot-live feedCursor): it always looks at it and rests after 5 s without a move. Every avatar at rest leans LEAN = 6 degrees (bot-motion.js; app.css for the still ones). Until the page says
"ready" (script message "float") or without an assistant it draws HobStack's icon. Panel 90 pt (floatSize), icon 68; turned off = the panel and its page are let go.
Done (the assistant on the desktop, Windows): floating_windows.go, the same page and behavior; three topmost windows that never take the focus, on one thread: icon (/float.html in a WebView2 with a clear background, WS_EX_NOREDIRECTIONBITMAP, the data folder of HobStack's window: endFloating lets go
of it before a restart), glass over it (alpha 1 of 255: takes the mouse), bubble (UpdateLayeredWindow, drawn by bubblePixels). The cursor is heard through raw input, then read 30 times a second until it rests. floating_desk.go (pure, tested everywhere) turns pixels with y down into the points of floating_logic.go, per screen scale;
app.json floatPos is in pixels there. Its menu has the Running / Waiting rows; closed = "Show the Desktop Icon" in the menu next to the clock. No Quick Chat and no hiding under a full-screen video yet. Compiled, vetted and the page tried in Chrome; not yet seen on a real Windows machine.
Done (the small window on the desktop, macOS): Quick Chat in the desktop icon's menu (a right click, HSFloatView menuForEvent: also Open HobStack, the menu bar's Running / Waiting rows (hsAddWork), Quiet for 1 Hour, Settings…, Close until Next Start = floatHooks.closed, the setting stays, notices go to the system notifications, "Show the Desktop Icon" in the H menu; a plain click makes the icon react, and with something to say goes there) opens HSQuickPanel (floating_darwin.go: a non-activating panel that takes the keyboard, so the app the user is in stays in front; 400 x 560 at first, resized by its edges (quick.js {resize}, HSQuickPanel resize:, app.json floatChat), beside the icon, moves with it, also dragged by its top: HSQuickGrip; Esc / Cmd+W / x / the menu close it, HobStack
coming forward too; and a click in another app, hsQuickWatch: not a drag, nor the emoji picker) with /quick.html (quick.js): the same conversation through assistant.js attachChat, its web view kept (a draft stays), its own non-persistent store. Nothing opens in it: links, open_page and hash changes go to HobStack (message {open}, goFloatOpen, checked by
windowHash; a task over Kai's page); while open it counts as read (viewing.js setFocus), no bubble shows, and the leads' notices are rows at its top. A click on the icon or on its bubble (float.js open -> bubble-logic.js goTo, tested; the native side only opens the route it is told, {open}): a lead's words = its chat, a question / suggestion = #/kai/ideas/<batch> (AssistantNudge.card; kai-work.js showIdea), a card for Apply or a failure = #/kai, a mere message or reminder = this window (#/quick; #/kai on Windows). The turn says the user is on #/quick (assistant.QuickRoute: short answers).
Done (pictures before sending): paste.js pendingFiles draws the files of the next message in all three chats: a picture is a tile with no name, a click opens it in the viewer (openPicture); other files keep their name chip.
Done (only leads take messages): the user talks to the root leads only. POST /api/agents/{id}/messages answers 400 for an agent with a lead (Kai's message_agent, mods' sendMessage too). workspace.js canTalk /
leadOf: the dropdown lists the root leads (none shown when there is one), Ask in the code explorer and in the Docker panel goes to a lead; an agent opened with Watch live, a link or its settings has
"Activity" instead of Chat: the thread to read, with "Write to <lead>" (.chat-watch) instead of the field, no Reply, no New chat. Answers to its questions and comments on its tasks work as before.
Done (chats load in parts): chat-pages.js chatPager (tested): the last 20 messages (PAGE) are drawn, the 20 before them wait loaded in memory; near the top (watchTop, 400 px) those are drawn at once and the
next 20 are asked for. GET /api/agents/{id}/messages?limit=20[&before=<id>][&chat=1] -> store.ChatPage {messages, more, earlier, from} (without the notes that belong to a task; the forms without limit stay);
GET /api/assistant has the last 20 + more, GET /api/assistant/messages?before=<id>. At the start of the current chat "Earlier messages (N)" goes on into the chats before it (pager.widen); a quote loads the
chat up to the message it answers (pager.reach). keepAtEnd.prepend keeps what is on screen in place (overflow-anchor is off: Safari has none).
Done (chat at its end, rail names): chat-end.js keepAtEnd (a ResizeObserver on the list and its messages; afterScroll tested) keeps the agents' chat and
Kai's at the last message while pictures load, an answer grows or the window shrinks, unless the user moved up or opened something in a message. Moved up by more than 240 px, a round ↓ over the end of the list (.chat-down, showsDown tested) goes back down. rail-tip.js:
with nav rail, hovering (or keyboard focus on) an icon with data-tip / data-tip-sub / data-tip-more shows name, project, state in a box on body.
Done (team as dropdowns, the canvas in Settings): the project page has no Team section any more. Its canvas is in
Settings → Team, full width (team-settings.js teamSettings, built when the tab first opens, above How the team works / Agent
sessions and outside the project form); the ⚙ at a node's bottom right (canvas.js node-cog, = onEdit, also a double click) opens
the agent's settings (agent.js agentEditor) in a window (.agent-modal; Esc / outside / x ask before dropping unsaved changes;
a new agent from the canvas opens it); ?tab=team&agent=<id> opens that agent's window; the old #/p/<id>/team, /team/<agent> and
/agent/<agent> addresses redirect there in app.js; New agent's breadcrumb / Cancel / save go there, the wizards land on the board).
The agents are no longer listed side by side: row 1 has only the root lead's chip (no avatars, no team dropdown), and the chat
panel's head is a dropdown (.agent-pick, .agent-pick-name: every agent, working dot, "?" when it asks, Manage team…) instead of the
row of .strip-agent tabs; workspace.js closeMenus closes it on a press outside.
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
Done (git and Docker bar, spec in docs/superpowers/specs/2026-12-21-hobstack-git-docker-bar-design.md, plan in docs/superpowers/plans/2026-12-21-hobstack-git-docker-bar.md):
a status bar at the bottom of every project section (static/js/devbar.js, devbar-docker.js, devbar-picker.js, devbar-logic.js tested; static/devbar.css),
drawn at once from the project's last answer (localStorage "hobstack-devbar-<pid>"), one segment per folder: branch, N files changed, the remote ("↑1 to push", "up to date with origin", "nothing on remote"; ↑ / ↓ are always against the branch's own remote one, the distance to the main branch (origin's copy of it) is said in words in the panel: baseText),
and "Docker <profile> ● <state>" (devbar-logic.js barState from the summary's running / stopped / services: running, "1 of 2 running", stopped, not started) (or Docker not running / not installed / Compose v2 needed / Compose error). Package internal/devstate (no
store, no web): git.go (ReadGit, Branches max 30, Changes max 200 with Rel to the folder, GIT_OPTIONAL_LOCKS=0), compose.go (FindComposeFiles:
base / override / stack; the base and overrides are the folder's own, or, when it has none, those of the nearest subfolder that has some (breadth first, up to 5 levels down, paths like "platform/docker-compose.yml"); the other subfolders' compose files are stacks; DefaultSelection: the running compose project's files, then .env COMPOSE_FILE, then base + its own override, then one
dev/local override; ComposeConfig (answered by config_cache.go ConfigCache until the selection's files, the folder's compose files or its .env change, by size + mtime; 30 min backstop for include / extends / env_file; errors not kept), ComposePS + inspect for Since; ParsePS marks each published tcp port of a web service as Service.Web {port, https, url} (a web server image: nginx, caddy, httpd, apache, traefik, openresty, lighttpd, haproxy, frankenphp; or container port 80 / 443 / 8080 / 8443; https on 443 / 8443; localhost unless bound to one address), shown in the Docker panel as OPEN IN BROWSER links and linked ports, opened in the browser; COMPOSE_FILE / COMPOSE_PROFILES removed from the env; Parts splits a
selection into the main compose project and one per separate stack, used by every read, action, log and the agents' line; proc.go: each git / docker
command in its own process group, killed whole at the timeout, WaitDelay 3 s, ssh in BatchMode unless GIT_SSH_COMMAND is set), paths.go SameCheckout
(nested or equal, symlinks resolved, case-folded on macOS / Windows). Migration 068: runs.git_branch (the agent's branch at run start, for
"who, when, T-N" on branches), compose_profiles (folder, name, files, compose profiles, services, for_agents) and project_folders.compose_profile_id
(the active one; NULL = Default). Web (devstate.go, devstate_actions.go): GET /api/projects/{id}/devstate (a 5 s cache per checkout, parallel per
folder), /git/{folder} (branches with agent / task, changes, a background fetch after 10 min), /docker/{folder} (daemon, files, fileServices,
selection, command, services, lastLine), /docker/{folder}/logs, /git/{folder}/diff?path= (devstate.FileDiff: one changed file against HEAD, untracked = all
added, only paths among the changed files; Changed files opens devbar-diff.js with it); POST /git/{folder}/fetch|pull|push|switch (pull --ff-only; push -u origin the
first time; switch refused with changed files; {remote: true} checks out a remote branch from devstate.RemoteBranches as a local branch
tracking it; POST /git/{folder}/delete-branch {branch, force} deletes a listed local branch other than the current one with git branch -d, answers
{ok: false, notMerged: true} when git refuses an unmerged one and the panel asks again before force (-D); no hold, only a ref changes); the Git panel has Local / Remote tabs (GET /git/{folder} carries remotes; ↑ / ↓ only on the current branch, from the panel's own state: one rev-list per branch took seconds on big repos; the Git and Docker panels draw their last answer at once (devbar.js panelCache: memory + localStorage "hobstack-devbar-panel-<git|docker>-<pid>-<folder>"), read again in the background and redraw only when the answer changed, or always after an action) and a click on a branch switches after a confirm, POST /docker/{folder}/up|stop|restart|stop-unchecked (services only = Start <one service>, the
active profile kept), PUT /docker/{folder}/active, /api/projects/{id}/compose-profiles, /api/compose-profiles/{id}; each action logs the command and
publishes SSE devstate to every project on the checkout. The guard: an action is refused (409 "An agent is working in <folder>: wait until it
finishes (or Stop it)."; Docker up is allowed, with --no-recreate and no hold: web.holdForUp) while a run or a B hook works in the same checkout (team.WorkingIn, hooks RunningDirs), and team.HoldFolder holds new runs
there (Reconcile's busy) while the action runs; HoldFolder takes t.work, so a run start in flight finishes first and is then refused; Fetch is never held. Agents get "Local services: start them with `docker compose ...`" in the turn
(team/devstate_turn.go) when the folder's active profile has for_agents. The Docker panel's head says whether the project is up (devbar-logic.js projectState: running / partly running · N of M / stopped / not started), not the daemon; the daemon only when it is down or missing. Help page internal/assistant/help/git-and-docker.md.
Done (remote machines over SSH, spec in docs/superpowers/specs/2026-12-21-hobstack-remote-access-design.md): Settings > Machines
(#/settings/machines) opens the HobStack of another computer here. The remote one is untouched (its own 127.0.0.1, no auth); package
internal/remote runs the system `ssh -N -T -o BatchMode=yes -o ExitOnForwardFailure=yes ... -L 127.0.0.1:<local>:127.0.0.1:<remote> -- <target>`
(keys, agent, ~/.ssh/config from the user; no Go SSH dependency), so SSH is the only boundary. app.json machines [{id, name, target, remotePort
(0 = 7777), localPort (picked once from 7801, kept so the remote UI keeps its origin / localStorage), auto (nil = on: connect at startup)}].
Manager: one loop per machine (its own process group; Windows CREATE_NO_WINDOW), probes /api/info through the tunnel (name HobStack =
connected; /api/info now has version + host), states off / connecting / connected / noapp (tunnel up, nothing answers, after 15 s) /
failed (ssh's last stderr line + a hint for host key / Permission denied / port in use; reconnect 2 s doubling to 60 s; a port that is not
HobStack stops); Close at every exit / restart. Start HobStack there = `ssh <target> sh -s` with a script (macOS app via open -g -a, else
hobstack from PATH / ~/.local/bin with nohup --no-open). API /api/machines (GET {machines, sshFound}, POST, PUT/DELETE {id},
POST {id}/connect|disconnect|start-remote), the app SSE event "machines" with the whole list. UI machines.js (+ machines-logic.js, tested):
the Settings section and a ⇄ button on the top bar's row 1 (ui.setTopbarMachines, before the bell; hidden with no machines; teal count of
the connected ones) with a menu; Open is a plain target=_blank link to http://127.0.0.1:<local>/ (the app window sends another origin to
the system browser). Help: internal/assistant/help/machines.md. Verified end to end with two local instances and a forwarding fake ssh;
not yet with a real sshd. Remote projects on the Projects page: GET /api/machines/projects (remote.FetchAll: every machine, the
connected ones read GET /api/projects through their tunnel in parallel, 8 s, 8 MB, JSON only; remote.Fetch takes only /api/ paths) ->
[{machine, data, error}]; machines-logic.js remoteProjects marks p.remote {machineId, machine, url} (avatar and favorite dropped),
projectHref opens them at <url>#/p/<id> in a new tab, the "⇄ <machine>" badge (.badge-remote), no star; the location filter All /
This computer / ⇄ <machine> (localStorage "hobstack-where", only when a machine brought projects) and a line naming the machines
whose projects are missing (unreachable). The bell and ⌘K across machines: GET /api/machines/needs (FetchAll of /api/needs) and the
proxy /api/machines/{id}/api/{path...} (GET / POST / PUT / DELETE; remote.Proxy forwards the escaped path + query as JSON with Host
127.0.0.1, so the remote's own guard applies; never /api/machines*, /api/events or */events (403), body 1 MB, answer 8 MB, 8 s).
needs-bell-logic.js mergeRemote (uid "<machine>:<pid>", total summed) / bellRows (keys "<machine>/<key>", action and answer paths through
the proxy) / projectLink; the panel shows the "⇄ <machine>" badge, links open the remote UI in a new tab, the toast names the machine;
the app event "machines" refreshes the bell. ⌘K: project-cache.js keeps the remote list too (cachedRemoteProjects / loadRemoteProjects,
refreshed by the Projects page); omnibox-logic rankProjects puts remote ones after this computer's, never as recent / current, only
with text; enterAction carries route. Remote projects as tabs: route #/m/<machine id>/<its own route> (app.js, key "m:<id>"; update moves
the frame by its hash, no reload) draws remote-view.js: this top bar's row 1, then the machine's UI in an iframe at <url>?embed=1<hash>
(html[data-remote-view] hides our row 2, --topbar-h 53px / 0 with nav side|rail; not connected = the state with Connect / Start
HobStack there). The framed side, embed.js (started in app.js): only with ?embed=1 and a parent on http://127.0.0.1|localhost
(location.ancestorOrigins / referrer), html[data-embed] hides its row 1, the recent rail and Kai, theme.js keeps data-nav / data-menu top,
and every hashchange / title is posted {type "hobstack-embed", hash, title} to that origin only; the parent accepts it only from the
machine's origin and its own frame (machines-logic.js embedMessage), replaceStates #/m/<id>/..., opens the tab and sets the title
"<page> · <machine>". Project tabs (project-tabs.js) take "<machine>:<pid>" ids (parseTabId / remoteTabId) beside the numbers, read the
remote list for names / need you, keep an offline machine's tab ("Project N"), mark it ⇄. projectHref, the bell's projectLink and ⌘K
now open #/m/<id>/p/<pid> here; Settings > Machines / the ⇄ menu have Open (here); the ↗ browser-tab link was removed (the tunnel's URL stays: the frame uses it).
Setup without a terminal (internal/remote/key.go, sshd.go): HobStack's own key <data>/ssh/id_ed25519 (ssh-keygen next to ssh, made on
first Pair); the tunnel adds -i <it> when it exists and -o StrictHostKeyChecking=accept-new (a changed host key still fails). Pair
(POST /api/machines/{id}/pair {password}; "" = the user's own keys, BatchMode) signs in with the password through SSH_ASKPASS = this
binary (main checks remote.IsAskPass first: HOBSTACK_ASKPASS=1, the password in HOBSTACK_ASKPASS_SECRET, SSH_ASKPASS_REQUIRE=force +
DISPLAY, Setsid so an old ssh does not read the terminal; PubkeyAuthentication=no, one prompt; never saved or logged), runs `uname -s`
(answers = Unix: `sh -s` with unixInstall; fails = Windows: powershell -EncodedCommand windowsInstall, Administrators ->
%ProgramData%\ssh\administrators_authorized_keys + icacls) and writes the line restrict,port-forwarding,permitopen="127.0.0.1:<port>",
command="exit 1" <key> (an older line of the same key replaced). Verified with a user-mode /usr/sbin/sshd (OpenSSH, macOS): the
tunnel works with only that key, a command / sftp / a forward to another port are refused; `restrict` alone still ran commands,
hence command="exit 1" (valid in sh, cmd and PowerShell). The real ssh called the askpass (sshd logged "Failed password": a
non-root sshd cannot check passwords, so a password sign-in itself is unverified). app.json machines paired / pairedPort; Status
paired, rePair (the port changed since): actions offer "pair" (Set up access) on failed / rePair and drop "start" when paired.
This computer (GET /api/machines "here", POST /api/machines/here/ssh 202): listening = a dial to 127.0.0.1:22; EnableSSH in the
background: macOS osascript "with administrator privileges" launchctl enable + bootstrap com.openssh.sshd (on failure opens System
Settings > Sharing), Windows Start-Process -Verb RunAs PowerShell (hidden): OpenSSH.Server capability, sshd automatic + started, firewall
rule; the elevated script writes "step: ..." / "done" / "error: <message>" to a temp file that HobStack reads every 500 ms (parseEnableLog),
so Here.step shows the current step and a failure shows Windows' own message; DELETE /api/machines/here/ssh (Stop waiting, StopEnableSSH)
cancels the wait (the elevated install may still finish); each result goes to hobstack.log. Turn off SSH (POST /api/machines/here/ssh/off,
DisableSSH, after a confirm; the same switchSSH path): macOS launchctl bootout + disable com.openssh.sshd, Windows Stop-Service sshd +
StartupType Disabled (OpenSSH Server and the firewall rule stay); Here.disabling. Linux: the distro's command to copy (linuxSSHCommand). Addresses: up non-loopback IPv4 labelled by interface (addrLabel): Local network (Wi-Fi / Ethernet, macOS bridge0), Tailscale (100.64.0.0/10), VPN (point-to-point, utun / wg / tun / tap, a Windows name with WireGuard / VPN), else the interface's name, in that order; VM / container networks (bridge*, vmnet, docker0, br-, veth, virbr, vEthernet, VirtualBox...) hidden. UI: the Add form's optional password (add, then pair), the row's Set up access form, the box "Let other
computers connect to this one" (Turn on SSH, user@address with Copy, the port from location.port when not 7777). Unverified:
EnableSSH on macOS 15 / Windows, the password sign-in on a real sshd, Windows ssh.exe with SSH_ASKPASS. Start HobStack there on Windows (start_remote.go windowsStart): a one-off Task Scheduler task starts the installed exe in the signed-in user's session (a child of sshd would end with the connection), deleted at once; offered on every noapp row, signs in with the user's own keys, only for port 7777. The tunnel offers HobStack's key only for a port it was installed for (keyArgs / pairedPorts: sshd takes the first key it knows, and this one opens nothing else); Pair keeps the ports of the computer's other rows. Before each ssh start the tunnel checks its local port (portFree): ssh binds it only after reaching the machine, so a probe would take another program on it (a second HobStack) for the machine; a busy port moves to a free one, saved in app.json (Manager.movePort, logged). A remote project tab keeps its last name (localStorage "hobstack-remote-tab-info"); after a start, while its machine has not answered (2 min), it shows that name (or "Connecting…") with a spinner (.ptab.connecting) and its projects are asked again every 3 s, then fades (.ptab.offline, "<machine> is not connected"). The Projects page's categories follow the location filter (machines-logic categoryOptions). Inside another machine's frame (embed.js EMBEDDED) the project's row 1 is hidden, so ui.projectTopbar moves the team box (the root lead's chip that opens the chat, Start / Stop team) to row 2, before Open / Settings / + Task.
Later: Tailscale peers in Add machine.
Next (separate sub-projects, each with spec + plan):
2. Library of agents reused between projects
3. Live approvals (--permission-prompt-tool), global "Live activity" feed
4. Runs & logs, Settings
After: service install, goreleaser, git worktrees.
Saved ideas (no spec): the general chat on any page became HobStack's assistant (phase 1 above); its phase 2, changes with Apply / Undo, is
still pending (spec docs/superpowers/specs/2026-12-16-hobstack-assistant-design.md); self-hosted company admin, only limits and settings, no commands on machines (docs/ideas/2026-10-07-company-admin.md);
thin JetBrains plugin (the web UI in JCEF + opening files/diffs in the IDE) (docs/ideas/2026-10-07-jetbrains-plugin.md).
Turbo mode: clones of an agent on tasks in parallel, each in its own git worktree, merge at Done
(docs/ideas/2026-11-18-turbo-mode.md).

## Conventions
- `go vet ./...` and `go build -race` must pass.
- The JS in static/ is checked as a module: copy the file as .mjs and run `node --check` (on .js it does not catch syntax errors).
- Check the cross-compile: `GOOS=darwin GOARCH=arm64 go build ./cmd/hobstack` and `GOOS=windows go build ./cmd/hobstack`.
- The tests also run on Windows (all green on 2026-12-28, Windows 11, go 1.27.5): no Unix modes, `/`-only paths or HOME alone in a test (set USERPROFILE too); internal/testenv gives them an `env` command; a path taken from a command or a tool goes through winpath.Native (Git Bash's /c/x). longrun has its own Windows tests.
- An MCP tool keeps one schema whatever the caller or the project state: Claude Code stores a tool's schema the first time a session loads it and reuses it on --resume (verified with claude 2.1.345: a create_task loaded before a stage column existed stayed without `stage`). Vary the tool set, never a tool's schema; the backend refuses arguments that do not apply.
- A feature that adds or renames a page, tab or label updates internal/assistant/help (TestRoutesMatchTheRouter guards the routes).
- Everything in the project is written in English: UI text, messages, errors, agent prompts, code comments, docs and commit messages. (Older code may still have Romanian comments; translate the ones you touch.)
