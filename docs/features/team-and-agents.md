# Team, orchestration and sessions

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

Done (slice 1, spec in docs/superpowers/specs/2026-09-29-foreman-slice1-design.md): projects, teams,
orchestration through MCP, live board, chat per agent, SQLite.

Done (teams as a graph, spec in docs/superpowers/specs/2026-09-29-foreman-team-graph-design.md): hierarchy with several
roots and sub-leads, reviewer per agent, canvas editor.

Done (full autonomy, spec in docs/superpowers/specs/2026-10-01-foreman-autonomy-design.md): a per-project switch (agents do not
ask, the root decides in the user's place, no loop on a block); access requests from permission_denials appear in
"Needs you" in all modes, with Enable Shell / Dismiss. A root's own task (start_task from a notification:
no creator, not from the board, no stage; team.ownRootTask) moves to Done by itself even without autonomy, after the reviewer if it has one
("Accepted automatically (the root lead's own task)"); before, it stayed Blocked on the user. A task created from the board and given to the root does not move to Done by itself
even in autonomous mode (the user decides), and a run stopped without report_done (when the agent could call it) is not accepted automatically.

Done (new chat): the "New chat" button in an agent's chat deletes the Claude session (the next message starts a new one) and
hides the history (agents.chat_from); the old messages stay saved, visible through "Earlier messages".

Done (the lead adds agents, spec in docs/superpowers/specs/2026-10-06-foreman-lead-adds-agents-design.md):
the MCP tools add_agent / remove_agent for leads and roots (and with no team); the agent goes under the lead, with
tools from the lead's, max 6 added; directly with Full autonomy or at the user's request from chat, otherwise
approval in "Needs you" (agent_requests); remove = detach.

Done (linked projects, spec in docs/superpowers/specs/2026-10-06-foreman-project-links-design.md): the user links
projects (no direction); agents ask the linked project's root questions (ask_project / reply_to_project, max 3 open,
anti-loop) and leads request work (request_project_work: a task for the target root, approved in "Needs you" at the target,
directly only at the user's request from chat); the report returns to Done (afterDone).

Done (why a team stopped): a run that cannot start (team.startFailed) pauses the project with store.PauseWithReason (projects.pause_reason, migration 060; every SetPaused clears it): the board's paused line reads "Paused: Cannot start <agent>: <cause>. Fix it, then Start team" in red, and the chat note keeps the cause. Long event rows in chat (cut at the first ": ") have a more / less toggle with the full text.

Done (no pause at startup): on restart the old runs become interrupted, the tasks in progress go back to Queued and
the teams start by themselves (Recover wakes the projects and the deciders). The pause is set only by the user (Stop team) or by a run
that cannot start (anti-loop); migration 020 removed once the projects from the pauses set by the old restarts.

Done (deleting agents with finished tasks, spec in docs/superpowers/specs/2026-11-05-hobstack-delete-agents-design.md):
agents.deleted (migration 034); store.DeleteAgent deletes the row with no tasks, marks deleted (and frees the name) with
tasks that are only done, refuses with OpenTasksError (T-N) otherwise; ListAgents hides them, their tasks appear unassigned, reopened ones
become Blocked. Board without the All tasks / Mine / folders filters; click on an agent in Team = the drawer on Chat.
Search on the board (workspace.js taskSearch): title without diacritics / capitals or number (T-215, 215), Esc clears; with a
search, Done shows all the matches (no "Show N more").

Done (Stop on agent / task, no Stop team): POST /api/agents/{id}/stop (the Stop button in the "is working" block in chat),
POST /api/tasks/{id}/stop|resume (the ⋯ menu on the card and the modal). team/stop.go: activeRun.userStop; at the end of the stopped run the
task stays in Queued with tasks.stopped (migration 037), "Stopped by you" on the card, Reconcile skips it (the agent moves to the
next task); Resume, dragging to Queued or into a stage resume it; SaveTask clears stopped when the task leaves Queued.
A queued task not yet started can be stopped directly. A stopped chat run leaves the row "Stopped by the user." in chat.
Tasks that wait for an answer / an approval / sub-tasks stay In progress, as with Stop team.

Done (waiting on linked projects): a task that asked a linked project for work (request_project_work from a run on the task, project_requests.from_task) waits In progress like a parent waits for subtasks: the run's end (run.go, after the subtasks check) keeps it In progress with the event waiting_projects (a failed run still goes to Review; a user Stop leaves it waiting), the stuck detector skips it and Stop team / restart do not requeue it (store notWaitingProject). The requester's news (approve, deliver, dismiss, close) goes through team.tellRequester (waiting_projects.go): a note tied to the task (noteOnTask) and, once no request and no subtask is open and no run is on it, the task goes back to Queued (resumeAfterProjects); a request with no task or a task the agent no longer has = the old chat note. The tool's answer on a task tells the agent to end its run without report_done when it needs the work (waitHint). GET /api/projects/{id} tasks carry waitingOn (store.WaitingOnByTask: ref, project, pending / approved, the task there, its status and agent); the card shows a blue line "Waiting on <projects>" and one tag per request (waiting-logic.js, tested: "⇢ Backend · T-12" opens that task, "· approval" dashed opens that board while the request waits for approval there).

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

Done (effort per agent): agents.effort (migration 049; "" = Claude Code's default, no flag) goes to claude as
`--effort <low|medium|high|xhigh|max>` on every run of the agent (team.args), so it changes without New chat; models.Efforts /
ValidEffort (from claude --help 2.1.337; haiku accepts the flag too), checked in team.CheckAgentFields, served in /api/info "efforts".
PUT /api/agents/{id} without "effort" keeps the saved one (agentInput.Effort is a pointer). UI: the Effort select (ui.effortSelect)
next to Model on New agent, in the agent editor and on each agent at step 3 of the wizard; the chat head shows "Sonnet (high effort)".
The wizard's propose_setup and add_agent take an optional effort (enum models.Efforts): the analyst's rule leaves it empty for most agents
(high for a lead / reviewer on hard work, low for mechanical work); an unknown value in the proposal falls back to "" like the model,
add_agent refuses it; AgentSpec.Effort travels in agent_requests.spec (JSON, no migration) and the Needs you card shows it. Not in the AI draft.

Done (team as dropdowns, the canvas in Settings): the project page has no Team section any more. Its canvas is in
Settings → Team, full width (team-settings.js teamSettings, built when the tab first opens, above How the team works / Agent
sessions and outside the project form); the ⚙ at a node's bottom right (canvas.js node-cog, = onEdit, also a double click) opens
the agent's settings (agent.js agentEditor) in a window (.agent-modal; Esc / outside / x ask before dropping unsaved changes;
a new agent from the canvas opens it); ?tab=team&agent=<id> opens that agent's window; the old #/p/<id>/team, /team/<agent> and
/agent/<agent> addresses redirect there in app.js; New agent's breadcrumb / Cancel / save go there, the wizards land on the board).
The agents are no longer listed side by side: row 1 has only the root lead's chip (no avatars, no team dropdown), and the chat
panel's head is a dropdown (.agent-pick, .agent-pick-name: every agent, working dot, "?" when it asks, Manage team…) instead of the
row of .strip-agent tabs; workspace.js closeMenus closes it on a press outside.

Done (names for new agents): static/js/agent-names.js (AGENT_NAMES, 419 plain first names, one word each, no everyday English word since names are drawn bold in texts,
no "You" / "Kai"; before 2026-12-28 a list of funny names); randomAgentName(taken, avoid) picks a free one, otherwise "New agent N". The wizard (new project and per folder) offers the analyst
20 random free names from the same list (internal/agentnames, names.txt kept equal to agent-names.js by a test; Session.names, the line
"Names to use for the new agents" in the turn) and its rule says to use them as written. The AI draft gets 10 free names the same way ("Names to choose from"), and add_agent's
name is optional: without one, team.freeAgentName picks a free name (not in the team nor in open agent requests) and the result
says it. The New agent page comes with the
proposed name and the 🎲 dice in the field (another name; it does not count as touched, so the AI draft can replace it); the new agent on the canvas also takes a name from the list.

Done (quick answers): a root lead's (any run but a brainstorm card / handover) or the assistant's final text may end with <replies>a | b</replies> (internal/replies: Ask in the turn, Take takes it out, max 4; migration 092 `choices` on messages / assistant_messages),
drawn as buttons under the last message (reply-choices.js; app.css hides them once something newer is under it): a press sends that text as the user's own message. store.ShortReplies = the user's habits in the turn: short messages (5 words, 40 characters) they repeat, 60 days,
no model; one of another project only when used in 2+ projects, and what it answered ("last after") only from this very project.

Done (no internet is not a failure): a run that ends with a network error (runner.IsNetworkError: can't reach the API server, the computer slept) puts its task back in Queued and, when it used no tool, gives its messages back (store.ReturnMessages);
the project tries again by itself after 30 s, 1, 2, 5, 15 min (team/offline.go), at once when the user writes; one note in the chat says so.

Done (a lead lets the user know): the MCP tool notify_user {text, max 140} (root leads only, any run; team/notify_user.go; the prompt rule howNotify; Claude Code's own PushNotification is denied, it needs Remote Control)
saves one unseen notice per agent (agent_notices, migration 079; a new one replaces it), gone once a page reports that agent's chat open and focused (viewing.js setChatOpen -> POST /api/app/viewing agent -> team.SeeNotice). Shown by:
the lead's tab (memberBrief.notice: "!" and the surprised face on that very lead; waitingTabs opens its tab, also beside another lead's), the desktop icon's bubble before the assistant's own phrases (float.js, GET /api/notices, app event
"notices"; a click opens that chat), a toast for 30 s (also over its own project), the Needs you rows (key n:<id>; not drawn on the board), and a system notification only with no page in front and no bubble (web.noticeSent). While its chat is read, nothing.

Done (a lead's unread message): the final text of a root lead's run, while its chat is not being read, is kept as a notice with message = 1 (team/unread.go, migration 087; never over a notify_user one; opening the chat clears it). The tab: memberBrief.unread -> state "news"
(the happy face; .ptab-news = a dot without an avatar), a closed tab comes back; no "!", no Needs you row, no toast. The desktop bubble / system notification only once nobody of the project works (tellMessages, 4 s after a run's end).

Done (what projects ask each other stays between them): a root lead's run only for a linked project (a Q- question, or the task of a W- request and the news of its subtasks; team/between.go betweenOf, not when the user wrote in the same turn) ends with no chat message and nothing unread:
its final text is saved as a reply with the request's task / request_id, which ChatPage leaves out; the turn says so (ask_user / notify_user when the user is needed); agentView.between = the short line in the chat's "is working" block. The lead that asked still tells its user. After notify_user (activeRun.told) the final text is shown in the chat, else the "!" opens a chat that says nothing; stop_task works there without the user on work that same project asked for (askedToStop).

Done (only leads take messages): the user talks to the root leads only. POST /api/agents/{id}/messages answers 400 for an agent with a lead (Kai's message_agent, mods' sendMessage too). workspace.js canTalk /
leadOf: the dropdown lists the root leads (none shown when there is one), Ask in the code explorer and in the Docker panel goes to a lead; an agent opened with Watch live, a link or its settings has
"Activity" instead of Chat: the thread to read, with "Write to <lead>" (.chat-watch) instead of the field, no Reply, no New chat. Answers to its questions and comments on its tasks work as before.
