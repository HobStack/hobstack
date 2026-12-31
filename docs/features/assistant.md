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
<route> (<project> › <section> › T-N…)", "Mode: …"), so changing it keeps the session. The account's env comes from Settings → Assistant; a sign-in
failure or a missing claude becomes an event row and status.error with the way to fix it, nothing else pauses. The cost goes only into the assistant's
spend (never a project's Total cost). Context limit: app.json assistant.contextLimit (0 = 150K, appprefs.DefaultAssistantContext; -1 = never;
else 10000..1000000), Settings → Assistant "Start a fresh session after"; finish checks the run's init event (runner Outcome.Init: claude_code_version, tools, each MCP server's status): a run that got no mcp__team__ tool and called none (assistant.toolsMissing; seen with claude 2.1.318 on Windows, server connected, zero tools) adds the event row "Kai's HobStack tools did not load in this run (Claude Code <v>; tools server: <status>)..." and a log line; assistant_state.context_tokens (migration 063) keeps the last
run's runner ContextTokens; past the limit finish drops the session and adds the event row "Context reached NK tokens; the next message
starts a fresh session.", and a run that does not resume gets a recap of the last 6 visible messages (400 characters each) before its
turn (Manager.recap); Status has context / contextLimit, drawn as a quiet ring in the panel's head (assistant.js drawContext: muted, amber from 80%, red at the limit; the numbers in its tooltip). Routes: GET /api/assistant {status, mode, prefs, spend, messages since chat_from}, POST /api/assistant/messages
{text (max 8000), page} -> {message, status} (the status read after Send: a run that could not start is already working false + error; 503 after
Manager.Close), POST /stop, POST /new-chat (409 only on assistant.ErrWorking), PUT /api/assistant/settings (publishes "settings" with the prefs + "status",
so every open tab follows). The app event "assistant" on /api/events: message, status, settings, navigate {route, clientId} and bug_report {title, body,
includeLog, clientId}; navigate and bug_report act only in the tab whose clientId (sessionStorage "hobstack-client-id") sent the run's own last
message (run.clientID), not a message queued behind it. finish saves the answer, session and spend before it drops the run; cmd/hobstack calls
Manager.Close before the runner's Shutdown on every exit / restart (no queued message starts a run after it). A deleted account chosen in
Settings → Assistant gives the row "...was deleted; choose another: #/settings/assistant", and the select shows "(deleted account)". Phase 1 has
no change tools: the first-use card and Settings → Assistant add "For now I guide you and open pages; making changes for you comes in a later version." UI: assistant.js (the amber "✦ Ask Kai" pill .hs-assistant-button, round under 760 px with a red dot for an unread answer, and the floating panel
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
