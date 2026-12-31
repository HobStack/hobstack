# Kai, the HobStack assistant

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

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

Done (the assistant can do everything): internal/assistant/actions.go is one list (actionGroups) of the pages' own routes for the tool do_action {method, path, body}: what each does, the fields its body takes (an unknown one is refused:
the routes ignore them in silence) and Wait: "" = as the mode says, unlessAsked = Apply unless the user asked, else always Apply and why (approvals, command rules, hooks, mods on, SSH, update / quit). The assistant reads the list with read_help "actions" (ActionsHelp). `elsewhere`
= the refused routes with what to use instead (a tool of its own, a file, a key, its own cards). A new route must be added to one of the two (TestAssistantKnowsEveryRoute). The card names what the ids are (target: the command, the hook's text) and
Apply is refused when that changed since. No Undo, except an added hook (hook_card.go: the card says it in words, Undo deletes it while unchanged). start_debate {project, title, question, participants, rounds} = a Brainstorm topic (Undo deletes it). update_agent takes tools / folder, update_project account_id / task_sessions / context_limit.
The desktop icon hides while a video plays on the whole of its screen (media_darwin.go hsMediaState: a window as large as the screen whose app keeps the display awake, no permission needed; hsFloatMediaLook on space / app / menu bar changes, every 3 s only while a window covers the screen); a reminder the user asked for still shows.
The desktop icon's menu: allowsContextMenuPlugIns off, built once in advance, and the eyes rest while it is open (HSFloatView choosing); over 100 ms to open = a line in the log.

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

Done (the assistant is Raphael by default): appprefs/persona.go DefaultAssistantName + DefaultPersona (calm, analytical, a label first; it names nobody, so it fits a renamed one too); app.json name / persona "" = the default (Clean empties what equals it), GET /api/assistant
defaultPersona = what the Persona form shows. The history says "via Raphael" (older rows "via Kai"); the code, the routes (#/kai) and the theme hooks keep the name kai.

Done (the assistant's settings on its page): #/kai/settings = a window over Kai's page (assistant-window.js, app-settings.js assistantSettings), opened from the menu under its name, the mode chip and the panel's ⋯, in tabs (kai-logic.js SETTINGS_TABS, #/kai/settings/<tab>: persona, behavior, about, model, display); no section in Settings any more, #/settings/assistant leads there.

Done (files for Kai, message fields): the assistant's chat has the clip, paste and drop too (assistant.js addFiles; paste.js dropZone): POST /api/assistant/messages also as a form (text,
page as JSON, files; 50 MB / 200 MB), saved in <data>/assistant/files, assistant_messages.files (migration 075, JSON), GET /api/assistant/files/{stored} and POST .../open|reveal only for a
file a message has. Its run gets their paths in the turn and prompt.ReadRule on that folder instead of the deny on Read, only while the conversation has files (verified with claude 2.1.358: any other path
is refused); it cannot pass a file on to a task. grow-field.js growField: every chat's field grows with no scroll up to 6 rows, then scrolls.

Done (the assistant suggests by itself): assistant/ideas.go + habits.go, migration 086 (assistant_ideas = the topics already suggested / asked and what the user decided; assistant_facts; assistant_state.ideas_at). habits.go counts with no model, from what is saved, 60 days back: the user's
messages (shortWords: words that come back in short messages, across projects, because the same request comes in other words), why they send work back, tasks, repeated commands (commandKey), approvals, failures, and what the project already has. The look (Manager.Look): once a local day, 3 min after a
change (ProjectChanged / a finished run, one-shot timers, no polling), only when the user wrote or gave tasks since the last one and has ever written to the assistant; a run of its own (run.look: no session, never resumed nor saved; change tools refused by the server, no WebFetch), stopped as soon as the
user writes (makeRoom) and tried again after an hour; quiet when it leaves no card; not in tests (Deps.Ideas). Tools: get_habits, suggest_idea, ask_question (one a day), remember_fact, forget_fact; suggest_idea also for root leads (team/suggest.go -> SuggestFrom, "What <lead> noticed"). A card is an
assistant batch with a no-op op (opIdea / opQuestion); after Apply the run goes on with its `then` (goOn) through the usual change tools and their approvals. mayAsk refuses what was refused for good (POST .../never), is open, was said yes to, or was put off (Drop = "Not now") under 14 days ago, and more
than app.json assistant.ideasMax a day (0 = 5; ideasOff turns it all off). POST .../answer keeps the answer as a fact. Facts go in the first turn of every session (knownText); the user edits them in Assistant settings (facts-settings.js, /api/assistant/facts, app event "facts"); POST /api/assistant/ideas/look = Look now.

Done (suggestions beside the chat): open suggestions / questions are the section Suggestions of the work column on #/kai (kai-logic.js, only while there are some; GET /api/assistant suggestions = store.OpenSuggestions, also from before New chat), never rows in the chat (assistant-logic.js chatShows). The section has a color of its own (--sky); from the strip its bulb opens the list, and a row there its own window (kai-work.js drawIdea); in the open column it opens in place;
.hsa-ideas = the line over the field where there is no column. assistant/suggestions.go: assistant_messages.about (migration 091) = the suggestion a row is about. Reply: the user's message with about, the turn gets the whole card (aboutText), decide_suggestion settles it in words. An accepted one is done in a run of its own (splitPending, run.about):
no asides, its cards carry about and count as unread only when they wait; the chat draws the summary (summaryRule) with the changes folded under it (madeFor, Undo each), and a card only while it waits or failed. The daily look writes no message, unless it ordered a tool.

Done (the assistant's own skills and MCP servers): Assistant settings → Skills & MCP (own-tools.js, own-logic.js tested; #/kai/settings/tools; GET / PUT / DELETE /api/assistant/library, web/api_assistant_library.go, app event "library"), none at first. Migration 089: assistant_library
(item -> enabled, the tools read from the server, the allowed changing ones), assistant_library_secrets, library_items.assistant_only (installed with `assistant: true`, #/library/mcp|skill/add?for=assistant; ListLibraryItems leaves them out, projects / defaults / install_mcp refuse them), mcp_oauth scope
'assistant'. Borrowed = its own keys / sign-in, else the Library's global keys and its Claude account's sign-in; the MCP proxy's project id 0 = the assistant. library.BuildAssistant gives a run tool names, never a whole server: Reads (readOnlyHint, read by tools_http.go / listLocalTools at turning on and
daily) in allow, Changes = what the user allowed (denied in a woken run), Blocked in deny; AlwaysReadOnly (Jira / Atlassian) can allow none. A server whose tools were never read is left out, with a line in the turn. assistant/own.go puts it in the run (the --mcp-config file with keys is removed at the end; Skill
leaves deny only with a skill on, never goes into allow; the PreToolUse hook `hobstack skill-check` refuses every skill outside the hobstack-library plugin, otherwise the user's own ~/.claude skills load too, verified with claude); a look gets nothing.

Done (Kai does what was asked): every change tool of the assistant takes user_asked; in Mixed mode an asked change is applied at once (planned.asked, mustAsk); Ask me every time still asks, a woken run cannot claim it (limitWoken), and
the `always` ones (Full autonomy, new Library items / MCP servers, folders, create / delete project) still wait for Apply.

Done (the work column minimized): » in the work column's head (kai-work.js minimize; Kai's page and the leads' chat, one choice: localStorage "hobstack-kai" min) leaves a 60 px strip, one icon with its count per section; an icon opens a popup at its left with that section's rows (openPop, .kai-pop; Esc, a press outside, the icon again or a row close it), « opens the column. Under 1000 px the tabs stay.

Done (your decisions in the work column): GET /api/work tasks carry yours (team.UserDecides); kai-logic.js puts yours / held first in their section, amber (section.yours = how many; the strip's number then counts only those). wait-bar.js = the line above the field on
Kai's page and a lead's chat (workColumn().bar; waitingRows: every Needs you row, then the yours + held tasks that are not in it; the title counts them apart, "3 things need you · 1 task waits for your OK", so it agrees with Needs you, without what the lead's page asks right there); × keeps the rows' keys in localStorage "hobstack-wait-away" until something new waits.

Done (the assistant gives work to other machines): message_agent {machine} and api_get {machine} (assistant/far.go; get_overview otherMachines): the message goes through the tunnel (remote.Proxy) to the lead there, op far_message
(always checked again at Apply; not connected = the card stays). Followed as a message: assistant_follows.machine_id / remote (migration 082, no FK on project_id: DeleteProject deletes its own; ids of a far follow are the other computer's, so every
lookup by project id must check MachineID). The other HobStack answers GET /api/agents/{id}/work?messages= (MessageWork = factsFor with no saved follow), compare runs here. No polling: remote.Listen reads its /api/events while something is followed
there (MachinesChanged opens / closes the streams, from machines.OnChange; every opening looks once). A 404 there = an older version: sent, not followed.

Done (reminders): "notify me in 10 seconds", "remind me at 17:00": the assistant's remind_user {text, in_seconds | at} / cancel_reminder (waiting ones in get_overview) and, for root leads, notify_user with in_seconds / at / cancel_waiting (team.NotifyLater). One clock,
internal/remind (table reminders, migration 081, agent_id NULL = the assistant; max 20 waiting each, one timer to the next one, at most 30 s naps because timers stop while the computer sleeps; past due ones are told at startup). Due: the assistant
gets a message with run_id store.ReminderRun (AssistantNudge.say: the bubble says it word for word; a toast in the pages where its chat is not open), a lead a message in its chat + its notice; a system notification as for notices (web.popUp).
