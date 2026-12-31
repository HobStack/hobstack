# Needs you

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

Done ("Needs you", spec in docs/superpowers/specs/2026-09-30-foreman-needs-you-design.md): the MCP tool ask_user;
open questions appear on the project, on the card, in chat and on the agent; the answer wakes the agent and puts the task back in
the queue (a task that waits for an answer is not re-queued on Stop team / restart).
The question text is drawn as markdown (questions.js qText); question-logic.js structureQuestion (tested) first turns plain "(1) ..." lines into a numbered list and short "Label: text" lines into a bold label opening a paragraph, and ask_user's description asks for that shape.
Questions live in Needs you and on their task, not in chat: a task question leaves no chat row, is answered in the task modal (the
question box replaces the comments form) and its answer note (reply + task_id) is hidden from chat. A question asked in chat
(no task) leaves only the short "Asked you" row; answering it creates a Queued task for the agent (team/question_task.go
taskFromQuestion: title = the first line, ByUser, the last chat message as "requested", "asked" + "answered"; the question is tied to
it), the answer note goes on that task, and POST /api/questions/{id}/answer returns {taskId, taskRef} (toast "continues on T-N").

Done (blocked tasks, spec in docs/superpowers/specs/2026-10-01-foreman-stuck-tasks-design.md): a check every 1 min;
a task that has not moved for 5 min (a decision at an idle agent or In progress with no run) is pushed automatically once, then appears in
"Needs you" with Nudge again / Open <agent>. An answer to the deciding agent's question starts its time again (stuckClock): it is nudged once more before the user is told.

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

Done (no bell; needs on the tabs): the Needs you bell and its panel are gone (needs-bell*.js -> needs.js = one read of GET /api/needs + the machines' for the whole page, watchNeeds / refreshNeeds, the toast with Show;
needs-logic.js, tested: rows with no actions; the proxy /api/machines/{id}/api stays, unused by the UI). project-tabs.js shownTabs = the open tabs + waitingTabs (project-tabs-logic.js, tested): a project with no tab gets one (its lead's in the
assistant layout, another machine's too) while something waits there; a closed one stays away until something new waits (localStorage "hobstack-tabs-away"). Work given by the assistant (a new follow, or an applied create_task / message_agent / start_team / resume_task / answer_question) opens the project's tab too, without leaving the page (openForWork, workTabs tested; once per follow: "hobstack-tabs-work"). A lead's tab has no number: the avatar's "!" (.ptab.waits
keeps it while the team works; an amber "!" without an avatar); project tabs keep the number. The root lead's chip is hidden in the assistant layout; Start / Stop team is on row 2 before Open.
