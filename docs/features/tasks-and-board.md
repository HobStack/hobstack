# Tasks and the board

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

Done (task modal, spec in docs/superpowers/specs/2026-10-01-foreman-task-modal-design.md): history per task
(task_events) recorded on all paths; compact card on the board and a modal with description, history, hidden report and actions.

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

Done (work threads): create_task takes continues ("T-85"); tasks.thread_id (display only) links follow-ups to the task that started the work; on the board only Done groups (tree + thread, only finished members); in the other columns each task has its own card
(label "↳ T-3" / "follow-up of T-3"), and "working" comes from the active run (agentView.workingTaskId).

Done (work the user asked for ends in the user's Review): take_task {task} (team/take_task.go; chat runs only, from a user
message, requestOf) starts an existing task (e.g. T-9 imported from Jira into a stage) assigned to the agent or to nobody: it leaves its stage, goes
to the agent's Queued, becomes ByUser (the user reviews it) and records "taken" + the chat request; start_task is for new work only. A root on
a task now has report_done (mcp toolsFor: IsRoot && TaskID != 0; the turn line prompt.rootReportLine through TurnContext.RootReport, so sessions
stay): how_it_works is required when anything in the task's tree changed code (team.treeCode over store.TaskTree + task_changes, isCodeFile),
composed from the subtasks'. A root's own task (ownRootTask) is still accepted automatically, unless its tree changed code: team.codeForUser
(called in toReview, also for a run that ends without report_done) makes it ByUser, so it goes to the user's Review (event for_user,
"Goes to you for review: the work changed code"); Full autonomy is unchanged. store.SaveTask now saves by_user.

Done (Left for you, spec in docs/superpowers/specs/2026-10-08-foreman-left-for-you-design.md): report_done
left_for_user, tick_left_for_user, comment_task; the user's comments wake the assignee; task_todos
(migration 021); the To fill in card in Needs you. With several cards, the bar "N tasks to fill in · Mark all done" ticks
everything at once (team.UserTickAll, POST /api/projects/{id}/fill-ins/done; with Full autonomy the steps stay untouched).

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

Done (move and delete, spec in docs/superpowers/specs/2026-10-09-foreman-task-move-delete-design.md): drag & drop on the
board = the column's action (team.MoveTask: Accept, Send back, Unblock, Reopen, Close, moves between stages; In progress and
Review do not accept a drop), the "⋯" menu on the card (Move to… / Delete). Delete = archive (status archived, migration 026,
archived_from/archived_root): the run stops, the linked questions/requests close, ListTasks/Subtasks no longer
return them; a toast with Undo and the "Deleted (N)" panel with Restore.

Done (easy decisions, spec in docs/superpowers/specs/2026-10-09-foreman-easy-decisions-design.md): report_done takes
decisions (max 5 questions with 2-5 options, multi) and user_steps (max 10, in task_todos with kind step); task_decisions (migration
030). When the user decides, the modal shows Decide (radio/checkbox + Other), Your steps and the action area (note, quick reasons,
big Accept / Send back); POST /decide takes answers: on Accept each agent that asked gets in the queue only
its own answers (and the note), on Send back the answers go into the feedback; the decided event after the decision; an identical answer
resent = no-op.

Done (no review when nothing changed): report_done skips the reviewer if the current run did not modify files and
did not run commands (runner.Manager.Activity, counted from stream-json during the run) and the reviewer's last decision on the
task was approved (team.skipReview); the report goes to the decider, the event review_skipped. After a rejection, at the first
report or with unknown activity, the reviewer gets it as before.

Done (changes through shell): agents with write get in the prompt the rule howEdits (files are changed only with Edit / Write,
not with cat >, heredoc, sed -i or scripts). Safety net, the package internal/gitsnap: when a run on a task that can write starts, Take keeps
HEAD and the already modified files in the agent's folder (with content, max 1 MB / 32 MB); at the end
(team.shellChanges, before the lock) Changes compares with the current state (git status + the commits made in the run, hash-object,
diff through git diff --no-index) and adds the files changed otherwise, with Tool "Shell" (create / edit / delete, max 100). Without a git repo it
does nothing; ignored files are not seen; an agent that works in the same folder at the same time may appear too.
GIT_OPTIONAL_LOCKS=0 so it does not take index.lock. UI: the "shell" label (shellTag) in Changes and in the file modal list (modifiedView.shell).

Done (the lead and recurring tasks, spec in docs/superpowers/specs/2026-10-16-hobstack-lead-recurring-design.md):
leads and roots have list_recurring / create_recurring / update_recurring / delete_recurring (team/recurring_tools.go);
changes only in a run started from a user message (requestOf; Full autonomy does not count), only for
themselves, the direct team or the first stage (root), and only on the tasks in their zone. The occurrences go as for the
user's tasks. recurring_tasks.created_by (migration 032), "Created by <agent>" in the Recurring panel; the trim and the limits of the
title / description are in team (RecurringInput.clean), shared with the UI.

Done (steps for the user only when really needed): user_steps (report_done) are only what the agent could not do and
maybe only a human can (visual check, account, device); the commands, tests and checks it runs by itself and says so in the
report (howLeftForUser, the description of user_steps). With Full autonomy the prompt adds howAutoSteps, and the steps (task_todos kind
step) no longer go into "need you" (store.ListFillIns(pid, withSteps=!autonomy)); they stay on the task, in Your steps.

Done (files committed on a task): gitsnap.Changes also returns the files that only went into a commit made in the run (already
modified at start, the same content; the new HEAD descends from the old one, so not reset/checkout back), with the diff from the
commit (Change.Committed, Tool "Commit" in task_changes); in the UI the "commit" label (commitTag, modifiedView.commit).

Done (own columns beside the standard ones, spec in docs/superpowers/specs/2026-11-02-hobstack-stages-beside-columns-design.md):
the board always has Queued | In progress | <stages> | Review | Done; the stages are optional stops (from the board: Assignee
"<stage>: first free agent" or "+ Add a task" on the column; the lead: create_task with stage). tasks.via_stages (migration 033):
Send back returns to the stage only the tasks that went through stages; dragged to Queued, the task leaves the stages.
The own columns are reordered by dragging their header on the board onto another own column (stage-order.js moveStage, tested;
saved with the same PUT /api/projects/{id}/stages as the Columns panel); the standard columns do not move.
A lead's create_task into a stage with no agents makes a standalone task (no parent): it waits in the column until the user
assigns it, and the lead's own task (e.g. a recurring import from Jira) does not wait for it; a stage with agents keeps the subtask.

Done (light task list): GET /api/projects/{id} sends the tasks without description / result / feedback (the board
does not show them; the modal takes the whole task from /api/tasks/{id}); a project with 475 Done tasks: 2.3 MB -> ~0.37 MB. Done
stays paginated on the page ("Show N more"); server-side pagination (groups by threads, search) only if still needed.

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
"+ Add a task" (the stage preselected) and the agent's Give task (the agent preselected); Esc / a click outside ask before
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

Done (fewer refused tool calls): the run logs had 15% of report_done, 18% of remember and 9 of 11 comment_task refused, each one paid again as a new call.
What agents write after the work (report_done's outcome / verified / not_done / how_it_works, a memory's summary) is still asked for within its
limits, but taken up to twice as long (store.agentSlack); goal and done_when stay strict. A list sent as one text is read as a list (mcp.textAsList:
JSON, or one item per line). comment_task: a lead at any level above the assignee can write on a Queued / In progress task (team.leadComment); the text
is a comment on the task and a note in the agent's next run on it, a run already going does not see it and the lead is told so. In Review or Blocked it is
refused with send_back as the way, Done with a new task (continues).
