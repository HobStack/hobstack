package assistant

// actions.go: do_action, everything else the user can do in HobStack. The pages' own routes, from one list: each entry says
// what it does, the fields its body takes and how careful to be. Routes with a tool of their own point to it; the few that
// are not for the assistant say why. TestAssistantKnowsEveryRoute (internal/web) fails when a new route is in no list.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"hobstack/internal/store"
)

const (
	opAction = "action" // a route of the list below
	opDebate = "debate" // POST /api/projects/{id}/brainstorm; CreatedID = the topic
)

// when an action waits for the user's Apply, besides what the mode says
const (
	unlessAsked = "Waits for you: you did not ask for it in the chat" // in every mode, unless the user asked for it
	guard       = "Needs your OK: it changes what agents may do on this computer"
	code        = "Needs your OK: it can run commands on your computer by itself"
	reach       = "Needs your OK: it changes how this computer or another one can be reached"
	restarts    = "Needs your OK: HobStack stops or restarts"
)

type action struct {
	Route string // "METHOD /api/path/{x}"
	What  string
	Body  string // "field: what; field: what"; "[]" in front = the body is a list of such objects
	Wait  string // "" = as the mode says; unlessAsked; else always, and why
}

type actionGroup struct {
	Name    string
	Actions []action
}

const hookBody = "name: 1-60 characters; event: PreToolUse, PostToolUse, Stop, SessionStart, UserPromptSubmit, PreCompact, task_created, report_sent, " +
	"sent_back, needs_you, run_failed, before_move, entered_column or a git event (see the hooks topic); matcher: tool name pattern; from: column; to: column; " +
	"column: for entered_column; action: command | instruction; text: the command or the instruction; branch: git events; folderId: git events; enabled: true / false"

const composeBody = "folderId: the folder's id; name: its name; files: list of compose files; composeProfiles: list; services: list; forAgents: true = agents are told about it"

var actionGroups = []actionGroup{
	{"Brainstorm (a new debate: the start_debate tool; ids from GET /api/projects/{id}/brainstorm and /api/brainstorm/{topic})", []action{
		{"PATCH /api/brainstorm/{topic}", "Edit a debate", "name: title; description: text; participants: list of agent ids; archived: true / false; autoRounds: 1-5", ""},
		{"DELETE /api/brainstorm/{topic}", "Delete a debate", "", unlessAsked},
		{"POST /api/brainstorm/{topic}/rounds", "Write a message in a debate", "text: the message; agents: ids of who answers, empty = all; selection: true = only on the selected fragments", ""},
		{"POST /api/brainstorm/{topic}/more", "One more round", "", ""},
		{"PUT /api/brainstorm/fragments/{id}", "Select a fragment", "selected: true / false", ""},
		{"POST /api/brainstorm/cards/{id}/select-all", "Select a whole answer", "on: true / false", ""},
		{"POST /api/brainstorm/{topic}/clear-selection", "Clear the selection", "", ""},
		{"POST /api/brainstorm/cards/{id}/{action}", "Answer card: stop, run-now, retry or another", "", ""},
		{"PUT /api/brainstorm/moderations/{id}/choice", "Decide a dispute", "choice: the option's number from 0, null = undecided", ""},
		{"POST /api/brainstorm/moderations/{id}/retry", "Retry the consensus", "", ""},
		{"POST /api/brainstorm/moderations/{id}/refresh", "Refresh the consensus", "", ""},
		{"POST /api/brainstorm/{topic}/verdict", "Ask for the verdict", "authorId: the agent that writes it, 0 = the default", ""},
		{"PUT /api/brainstorm/verdicts/{id}", "Edit the verdict", "headline: text; decisions: list of texts; task: {key, off}; reserveCardId: id", ""},
		{"POST /api/brainstorm/verdicts/{id}/accept", "Accept the verdict (creates its tasks)", "", ""},
		{"POST /api/brainstorm/verdicts/{id}/undo", "Undo an accepted verdict", "", ""},
		{"POST /api/brainstorm/verdicts/{id}/retry", "Retry the verdict", "", ""},
		{"POST /api/brainstorm/{topic}/save", "Save the debate to the project's Files", "", ""},
		{"POST /api/brainstorm/{topic}/send", "Send the debate to a lead", "leadId: the agent's id", ""},
		{"DELETE /api/brainstorm/{topic}/files/{id}", "Remove a debate's file", "", unlessAsked},
	}},
	{"Tasks", []action{
		{"POST /api/tasks/{task}/assign", "Assign a task", "agentId: the agent's id, 0 = nobody", ""},
		{"POST /api/tasks/{task}/restore", "Restore a deleted task", "", ""},
		{"POST /api/tasks/{task}/unblock", "Unblock a task", "feedback: what to do now", ""},
		{"POST /api/tasks/{task}/nudge", "Nudge a stuck task", "", ""},
		{"PUT /api/tasks/{task}/todos/{pos}", "Tick a step left for the user", "done: true / false", ""},
		{"POST /api/projects/{project}/fill-ins/done", "Mark every step left for the user as done", "", ""},
		{"POST /api/tasks/{task}/command/leave", "Leave a long command running", "", ""},
		{"POST /api/recurring/{id}/run", "Run a recurring task now", "", ""},
	}},
	{"Agents", []action{
		{"DELETE /api/agents/{agent}", "Delete an agent", "", unlessAsked},
		{"POST /api/agents/{agent}/stop", "Stop an agent's run", "", ""},
		{"POST /api/agents/{agent}/new-chat", "Start a new chat with an agent", "", ""},
		{"PUT /api/agents/{agent}/avatar", "Change an agent's avatar", "avatar: \"bot:<shape>:<body #rrggbb>:<eyes #rrggbb>\", \"\" = the letter", ""},
		{"DELETE /api/avatar-shapes/{id}", "Delete an own avatar shape", "", unlessAsked},
	}},
	{"What agents ask for (ids from GET /api/needs or get_project)", []action{
		{"POST /api/access/{access}/allow-task", "Allow the command on this task", "", guard},
		{"POST /api/access/{access}/allow-project", "Allow it in this project", "", guard},
		{"POST /api/access/{access}/block-project", "Block it in this project", "", ""},
		{"POST /api/access/{access}/dismiss", "Dismiss / don't allow", "", ""},
		{"POST /api/access/{access}/enable-packages", "Allow package installs", "", guard},
		{"POST /api/access/{access}/enable-web", "Allow the web for the agent", "", guard},
		{"POST /api/access/{access}/allow-web-task", "Allow the web on this task", "", guard},
		{"POST /api/access/{access}/install-skill", "Add the skill it wanted", "", guard},
		{"POST /api/questions/{question}/dismiss", "Dismiss an agent's question", "", ""},
		{"POST /api/agent-requests/{agentRequest}/approve", "Approve a new agent", "", unlessAsked},
		{"POST /api/agent-requests/{agentRequest}/dismiss", "Decline a new agent", "", ""},
		{"POST /api/project-requests/{projectRequest}/approve", "Approve work asked by a linked project", "", unlessAsked},
		{"POST /api/project-requests/{projectRequest}/dismiss", "Decline work asked by a linked project", "", ""},
		{"POST /api/mcp-requests/{mcpRequest}/install", "Install the MCP server an agent asked for (one that needs keys: open Needs you, the user types them)", "skipTest: true / false", code},
		{"POST /api/mcp-requests/{mcpRequest}/decline", "Decline an MCP server", "", ""},
		{"POST /api/hook-requests/{hookRequest}/approve", "Approve an agent's hook", "", code},
		{"POST /api/hook-requests/{hookRequest}/decline", "Decline an agent's hook", "", ""},
		{"POST /api/mod-requests/{modRequest}/decline", "Decline an agent's mod", "", ""},
	}},
	{"Projects", []action{
		{"PUT /api/projects/{project}/favorite", "Star a project", "favorite: true / false", ""},
		{"DELETE /api/projects/{project}/avatar", "Remove the project's picture", "", ""},
		{"PUT /api/projects/{project}/notify", "The project's notifications", "on: true / false", ""},
		{"POST /api/projects/{project}/switch-account", "Work on another Claude account until this one resets", "accountId: the account's id, 0 = Default", ""},
		{"POST /api/projects/{project}/links", "Link a project", "projectId: the other project's id", ""},
		{"DELETE /api/projects/{project}/links/{other}", "Unlink a project", "", ""},
		{"POST /api/projects/{project}/open", "Open the folder, the page or the editor on this computer", "target: folder | browser | editor; editor: the editor's id; folderId: the folder's id", ""},
		{"POST /api/projects/{project}/reveal", "Show a file in Finder / Explorer", "path: the file; agent: the agent's id; open: true = open it", ""},
		{"DELETE /api/files/{file}", "Delete a project file", "", unlessAsked},
		{"POST /api/files/{file}/open", "Open a project file", "", ""},
		{"POST /api/files/{file}/reveal", "Show a project file in its folder", "", ""},
		{"POST /api/task-files/{id}/open", "Open a task's file", "", ""},
		{"POST /api/task-files/{id}/reveal", "Show a task's file in its folder", "", ""},
	}},
	{"Memory and map (entries: GET /api/projects/{id}/memory; diagrams: /map)", []action{
		{"POST /api/projects/{project}/memory", "Add to the project's memory", "key: area.topic; summary: max 140; body: max 4000; locked: true = agents cannot change it; ttlDays: 0 = permanent; kind: rule | code; paths: code notes, list of {folder: id, path}", ""},
		{"PUT /api/memory/{memory}", "Change a memory entry (send all: what is missing becomes empty)", "summary: max 140; body: max 4000; ttlDays: 0 = permanent; paths: code notes", ""},
		{"DELETE /api/memory/{memory}", "Delete a memory entry", "", ""},
		{"POST /api/memory/{memory}/restore", "Restore a memory entry", "", ""},
		{"PUT /api/memory/{memory}/lock", "Lock a memory entry", "locked: true / false", ""},
		{"POST /api/memory/{memory}/confirm", "Mark a code note as checked", "", ""},
		{"POST /api/projects/{project}/memory/map", "Map the code into memory", "", ""},
		{"POST /api/projects/{project}/memory/map/stop", "Stop mapping the code", "", ""},
		{"POST /api/projects/{project}/map", "Draw the project's map", "mode: full | one | ask | fix; key: the diagram; ask: what to draw; error: for fix; model: model id", ""},
		{"POST /api/projects/{project}/map/stop", "Stop drawing the map", "", ""},
		{"DELETE /api/projects/{project}/map/diagrams/{key}", "Delete a diagram", "", unlessAsked},
	}},
	{"Hooks (rules: GET /api/projects/{id}/hooks)", []action{
		{"POST /api/projects/{project}/hooks", "Add a hook", hookBody, code},
		{"PUT /api/hooks/{hook}", "Change a hook (send every field)", hookBody, code},
		{"DELETE /api/hooks/{hook}", "Delete a hook", "", unlessAsked},
		{"PUT /api/projects/{project}/hooks/order", "Reorder the hooks", "ids: every hook id, in order", ""},
		{"POST /api/hook-runs/{id}/stop", "Stop a running hook", "", ""},
	}},
	{"Command rules (read the level first and send its whole list: GET /api/settings/commands, /api/settings/dangers, /api/projects/{id}/commands)", []action{
		{"PUT /api/settings/commands", "Command rules for every project", "[]prefix: the command; mode: allow | ask | block", guard},
		{"POST /api/settings/commands/reset", "Reset the command rules", "", guard},
		{"PUT /api/settings/dangers", "What is risky, for every project", "[]key: built-in key or own-<hex>; text: the description; mode: allow | ask | block; own: true for the user's; commands: list", guard},
		{"PUT /api/projects/{project}/commands", "Command rules of a project", "[]prefix: the command; mode: allow | ask | block", guard},
		{"PUT /api/projects/{project}/dangers", "What is risky, in a project", "[]key: key; text: the description; mode: allow | ask | block; own: true for the user's; commands: list", guard},
	}},
	{"Git and Docker ({folder} = the folder's id, from GET /api/projects/{id}/devstate)", []action{
		{"POST /api/projects/{project}/git/{folder}/{action}", "Git: fetch, pull, push, switch, delete-branch, or connect (a repository with no remote: adds the address as origin and pushes)", "url, commit (true = commit the changed files first): connect; branch: switch, delete-branch; remote: true = a remote branch; force: delete-branch of an unmerged one", unlessAsked},
		{"POST /api/projects/{project}/git/{folder}/push/stop", "Stop a push", "", ""},
		{"POST /api/projects/{project}/docker/{folder}/{action}", "Docker: up, stop, restart or stop-unchecked", "profileId: a saved profile; files: list; composeProfiles: list; services: list, empty = all", unlessAsked},
		{"PUT /api/projects/{project}/docker/{folder}/active", "Choose the Docker profile", "profileId: id, null = Default", ""},
		{"POST /api/projects/{project}/compose-profiles", "Save a Docker profile", composeBody, ""},
		{"PUT /api/compose-profiles/{id}", "Change a Docker profile", composeBody, ""},
		{"DELETE /api/compose-profiles/{id}", "Delete a Docker profile", "", unlessAsked},
	}},
	{"Library (items: GET /api/library; on / off in a project and new items: set_library_item, install_mcp, install_skill)", []action{
		{"PUT /api/projects/{project}/library/{item}/always", "Always load a skill in a project", "on: true | false | null = as the skill's own setting", ""},
		{"PUT /api/library/{item}/default", "Default for all projects / Always load", "default: true / false; alwaysLoad: true / false", guard},
		{"POST /api/library/{item}/publish", "Publish an item", "note: text; skipTest: true / false", code},
		{"POST /api/library/{item}/decline", "Decline a proposed item", "keep: true = keep the published version; skipTest: true / false", ""},
		{"POST /api/library/{item}/unpublish", "Unpublish an item", "", unlessAsked},
		{"POST /api/library/{item}/go-back", "Use an older version of a tool again", "versionId: from GET /api/library/{item}", unlessAsked},
		{"POST /api/library/items/{item}/source/check", "Check a skill for updates", "", ""},
	}},
	{"Your own skills and MCP servers (GET /api/assistant/library lists what you have and can have; adding a new one: open #/kai/settings/tools)", []action{
		{"PUT /api/assistant/library/{item}", "Turn a skill or MCP server on or off for yourself, and which of its changing tools you may use", "on: true / false; allowed: the names of the changing tools, the whole list", guard},
		{"DELETE /api/assistant/library/{item}", "Remove a skill or MCP server that is only yours", "", unlessAsked},
		{"POST /api/assistant/library/{item}/check", "Read an MCP server's tools again", "", ""},
	}},
	{"Look and app", []action{
		{"PUT /api/appearance", "Theme and layout (GET /api/themes lists the themes)", "theme: slug, \"\" = Default; overrides: {nav, board, chat, card, density, projects, brand, menu}, the whole object; workLayout: assistant | board", ""},
		{"POST /api/themes", "Import a theme from GitHub", "url: owner/repo/folder or its address", ""},
		{"DELETE /api/themes/{slug}", "Remove an imported theme", "", unlessAsked},
		{"PUT /api/app/notify", "System notifications", "done: true / false; needs: true / false; kai: true / false", ""},
		{"PUT /api/app/floating", "The icon on the desktop", "on: true / false", ""},
		{"PUT /api/app/autostart", "Start HobStack at login", "enabled: true / false", ""},
		{"PUT /api/app/open-in", "Where HobStack opens", "openIn: window | browser", ""},
		{"PUT /api/assistant/settings", "Your own settings", "model: model id; effort: effort; hidden: true = no Ask button; followOff: true / false; ideasOff: true / false; ideasMax: suggestions a day, 1 to 20; bubble: \"\" | ai | off; contextLimit: tokens; name: your name; persona: your personality", ""},
		{"PUT /api/feedback", "The weekly feedback question", "ask: true / false; snooze: true", ""},
	}},
	{"Mods (GET /api/mods; installing one: open #/mods)", []action{
		{"PUT /api/mods", "Load mods or not", "load: true / false", code},
		{"PUT /api/mods/{slug}", "Turn a mod on or off", "enabled: true / false", code},
		{"DELETE /api/mods/{slug}", "Remove a mod", "", unlessAsked},
		{"POST /api/mods/{slug}/update/check", "Check a mod for updates", "", ""},
	}},
	{"Claude accounts, updates and machines (GET /api/accounts, /api/update, /api/machines)", []action{
		{"POST /api/accounts/{account}/check", "Check a Claude account", "", ""},
		{"DELETE /api/accounts/{account}", "Delete a Claude account", "", "Needs your OK: its sign-in is lost"},
		{"POST /api/claude/check", "Look for Claude Code again", "", ""},
		{"POST /api/update/check", "Check for a new version", "", ""},
		{"POST /api/update", "Update HobStack", "", restarts},
		{"POST /api/update/cancel", "Cancel the update", "", ""},
		{"PUT /api/update/auto", "Update automatically", "on: true / false", ""},
		{"PUT /api/update/skip", "Skip a version", "version: vX.Y.Z", ""},
		{"POST /api/app/quit", "Quit HobStack", "force: true = also with agents working", restarts},
		{"POST /api/machines", "Add a machine", "name: name; target: user@host; remotePort: 0 = 7777; auto: connect at startup", reach},
		{"PUT /api/machines/{machine}", "Change a machine", "name: name; target: user@host; remotePort: 0 = 7777; auto: connect at startup", reach},
		{"DELETE /api/machines/{machine}", "Remove a machine", "", unlessAsked},
		{"POST /api/machines/{machine}/{action}", "Machine: connect, disconnect or start-remote (pair: the user types the password in Settings → Machines)", "", ""},
		{"POST /api/machines/here/ssh", "Turn on SSH on this computer", "", reach},
		{"DELETE /api/machines/here/ssh", "Stop waiting for SSH", "", ""},
		{"POST /api/machines/here/ssh/off", "Turn off SSH on this computer", "", reach},
	}},
}

// elsewhere: routes that do_action refuses, and what to do instead
var elsewhere = map[string]string{
	"POST /api/projects":                                 "use create_project",
	"POST /api/projects/setup":                           "use create_project",
	"PUT /api/projects/{id}":                             "use update_project, add_folder, update_folder or remove_folder",
	"DELETE /api/projects/{id}":                          "use delete_project",
	"POST /api/projects/{id}/stop":                       "use stop_team",
	"POST /api/projects/{id}/resume":                     "use start_team",
	"POST /api/projects/{id}/agents":                     "use add_agent",
	"PUT /api/agents/{id}":                               "use update_agent",
	"POST /api/agents/{id}/messages":                     "use message_agent",
	"POST /api/projects/{id}/terminals":                  "the terminal is the user's own: they open it in the HobStack window",
	"DELETE /api/projects/{id}/terminals/{term}":         "the terminal is the user's own: they close it themselves",
	"PUT /api/projects/{id}/stages":                      "use set_stages",
	"POST /api/projects/{id}/tasks":                      "use create_task",
	"POST /api/projects/{id}/recurring":                  "use create_recurring",
	"PUT /api/recurring/{id}":                            "use update_recurring",
	"DELETE /api/recurring/{id}":                         "use delete_recurring",
	"POST /api/projects/{id}/brainstorm":                 "use start_debate",
	"POST /api/tasks/{id}/decide":                        "use decide_task",
	"POST /api/tasks/{id}/accept":                        "use decide_task",
	"POST /api/tasks/{id}/move":                          "use move_task",
	"POST /api/tasks/{id}/stop":                          "use stop_task",
	"POST /api/tasks/{id}/resume":                        "use resume_task",
	"POST /api/tasks/{id}/comments":                      "use comment_task",
	"DELETE /api/tasks/{id}":                             "use delete_task",
	"POST /api/questions/{id}/answer":                    "use answer_question",
	"PUT /api/projects/{id}/library/{item}":              "use set_library_item",
	"POST /api/library/install-mcp":                      "use install_mcp",
	"POST /api/library/skills/prepare":                   "use install_skill",
	"DELETE /api/library/skills/prepare/{token}":         "use install_skill",
	"POST /api/library/skills/install":                   "use install_skill",
	"POST /api/assistant/batches/{id}/never":             yours,
	"POST /api/assistant/batches/{id}/answer":            yours,
	"POST /api/assistant/ideas/look":                     "use get_habits and suggest_idea",
	"POST /api/assistant/facts":                          "use remember_fact",
	"PUT /api/assistant/facts/{id}":                      "use remember_fact with replaces",
	"DELETE /api/assistant/facts/{id}":                   "use forget_fact",
	"DELETE /api/assistant/follows/{id}":                 "use stop_following",
	"POST /api/assistant/messages":                       yours,
	"POST /api/assistant/stop":                           yours,
	"POST /api/assistant/new-chat":                       yours,
	"POST /api/assistant/batches/{id}/apply":             yours,
	"POST /api/assistant/batches/{id}/drop":              yours,
	"POST /api/assistant/batches/{id}/undo":              yours,
	"POST /api/assistant/files/{file}/open":              yours,
	"POST /api/assistant/files/{file}/reveal":            yours,
	"PUT /api/assistant/avatar":                          "the user picks your picture: open #/kai/settings",
	"DELETE /api/assistant/avatar":                       "the user picks your picture: open #/kai/settings",
	"PUT /api/projects/{id}/avatar":                      needsFile,
	"POST /api/projects/{id}/files":                      needsFile,
	"POST /api/tasks/{id}/files":                         needsFile,
	"POST /api/brainstorm/{id}/files":                    needsFile,
	"POST /api/accounts":                                 needsKey,
	"PUT /api/accounts/{id}":                             needsKey,
	"POST /api/projects/{id}/library/{item}/oauth/start": "the user signs in: open the project's Settings → MCP servers",
	"DELETE /api/projects/{id}/library/{item}/oauth":     "the user signs out: open the project's Settings → MCP servers",
	"POST /api/assistant/library/{item}/oauth/start":     "the user signs in: open #/kai/settings/tools",
	"DELETE /api/assistant/library/{item}/oauth":         "the user signs out: open #/kai/settings/tools",
	"POST /api/claude/install":                           "the user does it on HobStack's own page about Claude Code",
	"POST /api/claude/login":                             "the user signs in",
	"POST /api/claude/path":                              "the user does it on HobStack's own page about Claude Code",
	"POST /api/library":                                  "open #/library: the user writes the item there",
	"POST /api/library/items/{id}/source/prepare":        "open the item's page: the user reads the changes first",
	"POST /api/library/items/{id}/source/update":         "open the item's page: the user reads the changes first",
	"POST /api/mod-requests/{id}/install":                "open Needs you: the user reads what the mod may do first",
	"POST /api/mods":                                     "open #/mods: the user reads what the mod may do first",
	"POST /api/mods/install":                             "open #/mods: the user reads what the mod may do first",
	"POST /api/mods/link":                                "open #/mods: the user reads what the mod may do first",
	"POST /api/mods/{slug}/update/prepare":               "open #/settings/mods: the user reads the changes first",
	"PUT /api/mods/{slug}/settings":                      "open #/settings/mods: a mod's settings may hold keys",
	"POST /api/setup":                                    "open #/setup, the New project page",
	"DELETE /api/setup/{id}":                             "open #/setup, the New project page",
	"POST /api/setup/clone":                              "open #/setup, the New project page",
	"POST /api/setup/{id}/stop":                          "open #/setup, the New project page",
	"POST /api/setup/{id}/chat":                          "open #/setup, the New project page",
	"POST /api/setup/{id}/undo":                          "open #/setup, the New project page",
	"POST /api/projects/{id}/folders/{fid}/setup":        "use add_agent",
	"POST /api/projects/{id}/agents/setup":               "use add_agent",
	"POST /api/projects/{id}/agents/draft":               "use add_agent",
	"POST /api/drafts/{id}/stop":                         "use add_agent",
	"POST /api/avatar-shapes":                            "open the avatar window: the user checks the drawing",
	"POST /api/avatar-drawings":                          "open the avatar window: the user checks the drawing",
	"POST /api/avatar-drawings/{id}/stop":                "open the avatar window: the user checks the drawing",
	"PUT /api/agents/{id}/position":                      inside,
	"POST /api/prompt-preview":                           inside,
	"POST /api/projects/{id}/paths":                      inside,
	"POST /api/assistant/paths":                          inside,
	"POST /api/assistant/reveal":                         inside,
	"POST /api/pick-folder":                              inside,
	"POST /api/clipboard/files":                          inside,
	"POST /api/clipboard/file":                           inside,
	"POST /api/app/viewing":                              inside,
	"POST /api/app/show":                                 inside,
	"POST /api/app/download":                             inside,
	"POST /api/app/reveal":                               inside,
	"POST /api/feedback/log/reveal":                      inside,
	"POST /api/appearance/migrate":                       inside,
	"POST /api/hook-report/{secret}/start":               inside,
	"POST /api/hook-report/{secret}/end":                 inside,
	"POST /api/mods/{slug}/error":                        inside,
	"POST /api/mods/{slug}/ok":                           inside,
	"POST /api/mods/{slug}/exec":                         inside,
	"POST /api/mods/{slug}/fetch":                        inside,
	"POST /api/mods/{slug}/notify":                       inside,
	"PUT /api/mods/{slug}/data/{key}":                    inside,
	"DELETE /api/mods/{slug}/data/{key}":                 inside,
}

const (
	yours     = "it is the user's own side of this conversation"
	needsFile = "it takes a file: the user uploads it on the page"
	needsKey  = "it takes a sign-in token: the user types it in Settings → Claude accounts"
	inside    = "only HobStack's own pages use it"
)

// KnowsRoute: a route ("PUT /api/x/{id}", as registered) is in the list of actions or among the refused ones.
func KnowsRoute(route string) bool {
	method, path, _ := strings.Cut(route, " ")
	if _, _, ok := findAction(method, path); ok {
		return true
	}
	return refusedAction(method, path) != ""
}

// ActionRoutes: the routes of the list, for the test that looks them up in the server
func ActionRoutes() []string {
	var out []string
	for _, g := range actionGroups {
		for _, a := range g.Actions {
			out = append(out, a.Route)
		}
	}
	return out
}

// matchRoute: path against "METHOD /api/x/{id}"; the values of the placeholders by name.
func matchRoute(route, method, path string) (map[string]string, bool) {
	m, pattern, _ := strings.Cut(route, " ")
	want, got := strings.Split(pattern, "/"), strings.Split(path, "/")
	if m != method || len(want) != len(got) {
		return nil, false
	}
	vars := map[string]string{}
	for i, w := range want {
		if strings.HasPrefix(w, "{") {
			if got[i] == "" {
				return nil, false
			}
			vars[strings.Trim(w, "{}")] = got[i]
		} else if w != got[i] {
			return nil, false
		}
	}
	return vars, true
}

// bestMatch: the route with the fewest placeholders wins, as in the server (/machines/here/ssh before /machines/{id}/{action}).
func bestMatch(routes []string, method, path string) (string, map[string]string) {
	best, bestVars := "", map[string]string(nil)
	for _, r := range routes {
		if vars, ok := matchRoute(r, method, path); ok && (best == "" || len(vars) < len(bestVars)) {
			best, bestVars = r, vars
		}
	}
	return best, bestVars
}

func refusedAction(method, path string) string {
	routes := make([]string, 0, len(elsewhere))
	for r := range elsewhere {
		routes = append(routes, r)
	}
	r, _ := bestMatch(routes, method, path)
	return elsewhere[r]
}

func findAction(method, path string) (action, map[string]string, bool) {
	route, vars := bestMatch(ActionRoutes(), method, path)
	for _, g := range actionGroups {
		for _, a := range g.Actions {
			if a.Route == route {
				// a refused route that says more about this path (POST /api/mods/install) wins
				routes := []string{}
				for r := range elsewhere {
					routes = append(routes, r)
				}
				if r, v := bestMatch(routes, method, path); r != "" && len(v) < len(vars) {
					return action{}, nil, false
				}
				return a, vars, true
			}
		}
	}
	return action{}, nil, false
}

// ActionsHelp: the list as the assistant reads it (read_help "actions").
func ActionsHelp() string {
	var b strings.Builder
	b.WriteString("# Everything else you can do in HobStack\nCall do_action with the method, the path (real ids in place of the {names}) and the body. " +
		"Read the current state first with api_get: the ids are in it. Fields of a body are optional unless the thing makes no sense without them.\n")
	for _, g := range actionGroups {
		b.WriteString("\n## " + g.Name + "\n")
		for _, a := range g.Actions {
			b.WriteString("- " + a.Route + ": " + a.What + ".")
			switch {
			case strings.HasPrefix(a.Body, "[]"):
				b.WriteString(" Body, a list of {" + a.Body[2:] + "}.")
			case a.Body != "":
				b.WriteString(" Body {" + a.Body + "}.")
			}
			if a.Wait != "" && a.Wait != unlessAsked {
				b.WriteString(" Always waits for the user's Apply.")
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// bodyFields: the names a body takes
func bodyFields(spec string) []string {
	var out []string
	for _, part := range strings.Split(strings.TrimPrefix(spec, "[]"), "; ") {
		if name, _, ok := strings.Cut(part, ":"); ok {
			out = append(out, strings.TrimSpace(name))
		}
	}
	return out
}

// checkBody: the body as an object or a list, with only the fields the action takes (the routes ignore the others in
// silence, and the assistant would believe it changed something).
func checkBody(a action, v any) (any, error) {
	if s, ok := v.(string); ok && strings.TrimSpace(s) != "" { // JSON sent as text
		if json.Unmarshal([]byte(s), &v) != nil {
			return nil, errors.New("body must be a JSON object")
		}
	}
	if v == nil || v == "" {
		v = map[string]any{}
	}
	fields := bodyFields(a.Body)
	check := func(x any) error {
		obj, ok := x.(map[string]any)
		if !ok {
			return errors.New("body must be a JSON object")
		}
		for k := range obj {
			if !slices.Contains(fields, k) {
				if len(fields) == 0 {
					return fmt.Errorf("%s takes no body", a.Route)
				}
				return fmt.Errorf("unknown field %q; it takes: %s", k, strings.Join(fields, ", "))
			}
		}
		return nil
	}
	if strings.HasPrefix(a.Body, "[]") {
		list, ok := v.([]any)
		if !ok {
			return nil, errors.New("body must be the whole list")
		}
		for _, x := range list {
			if err := check(x); err != nil {
				return nil, err
			}
		}
		return list, nil
	}
	return v, check(v)
}

// planAction: do_action
func (m *Manager) planAction(args map[string]any) (planned, error) {
	method, path := strings.ToUpper(argString(args, "method")), argString(args, "path")
	if clean, err := url.PathUnescape(path); err != nil || clean != path || strings.ContainsAny(path, "?#\\ ") || strings.Contains(path, "..") {
		return planned{}, errors.New("give a plain path, such as /api/projects/3/links")
	}
	a, vars, ok := findAction(method, path)
	if !ok {
		if why := refusedAction(method, path); why != "" {
			return planned{}, fmt.Errorf("%s %s is not for do_action: %s", method, path, why)
		}
		return planned{}, fmt.Errorf("%s %s is not in the list; read_help \"actions\" has it", method, path)
	}
	if strings.Contains(path, "/machines/") && vars["action"] == "pair" {
		return planned{}, errors.New("the user types the password in Settings → Machines: open #/settings/machines")
	}
	body, err := checkBody(a, args["body"])
	if err != nil {
		return planned{}, err
	}
	project, lines, err := m.target(vars)
	if err != nil {
		return planned{}, err
	}
	what := a.What
	if i := strings.Index(what, " ("); i > 0 { // the notes in brackets are for the assistant
		what = what[:i]
	}
	if kind, _, ok := strings.Cut(what, ": "); ok && vars["action"] != "" {
		what = kind + ": " + vars["action"]
	}
	changes := append([]Change{}, lines...)
	hook, isHook := body.(map[string]any)
	isHook = isHook && (a.Route == "POST /api/projects/{project}/hooks" || a.Route == "PUT /api/hooks/{hook}")
	if isHook {
		changes = append(changes, m.hookLines(project, hook)...)
	} else {
		changes = append(changes, m.bodyLines(project, body)...)
	}
	if len(changes) == 0 {
		changes = []Change{{Label: "Action", To: what}}
	}
	title := what
	if p, err := m.d.DB.GetProject(project); project != 0 && err == nil {
		title += " (" + p.Name + ")"
	}
	always := a.Wait
	if always == unlessAsked && args["user_asked"] == true {
		always = ""
	}
	if a.Route == "POST /api/projects/{project}/git/{folder}/{action}" && vars["action"] == "fetch" {
		always = "" // it only reads the remote
	}
	if isHook {
		always = hookAsks(hook)
	}
	o := op{Kind: opAction, ProjectID: project, Path: method + " " + path, Send: body}
	if len(lines) > 0 {
		o.Before = map[string]any{"target": targetText(lines)}
	}
	return planned{title: title, project: project, always: always, ops: []op{o}, changes: changes}, nil
}

func targetText(lines []Change) string {
	data, _ := json.Marshal(lines)
	return string(data)
}

// target: what the ids of the path are, as card lines, and the project they belong to. The card must say it in words: the
// user approves a command or a hook, not a number.
func (m *Manager) target(vars map[string]string) (int64, []Change, error) {
	db := m.d.DB
	var project int64
	var lines []Change
	add := func(label, to string) { lines = append(lines, Change{Label: label, To: to, Full: true}) }
	// a fixed order: project first
	for _, name := range []string{"project", "other", "folder", "task", "agent", "topic", "access", "question", "agentRequest",
		"projectRequest", "mcpRequest", "hookRequest", "modRequest", "memory", "hook", "file", "item", "account", "id", "key", "pos", "slug", "machine"} {
		raw, ok := vars[name]
		if !ok {
			continue
		}
		switch name {
		case "key", "slug", "machine":
			add(strings.ToUpper(name[:1])+name[1:], raw)
			continue
		case "id", "pos":
			add("Number", raw)
			continue
		}
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return 0, nil, fmt.Errorf("%s must be a numeric id, not %q", name, raw)
		}
		gone := func(err error) error {
			if errors.Is(err, store.ErrNotFound) {
				return fmt.Errorf("no %s with id %d", name, id)
			}
			return err
		}
		switch name {
		case "project":
			if _, err := db.GetProject(id); err != nil {
				return 0, nil, gone(err)
			}
			project = id
		case "other":
			p, err := db.GetProject(id)
			if err != nil {
				return 0, nil, gone(err)
			}
			add("Other project", p.Name)
		case "folder":
			folders, err := db.ListFolders(project)
			if err != nil {
				return 0, nil, err
			}
			i := slices.IndexFunc(folders, func(f store.Folder) bool { return f.ID == id })
			if i < 0 {
				return 0, nil, fmt.Errorf("the project has no folder with id %d", id)
			}
			add("Folder", folders[i].Name+" ("+folders[i].Path+")")
		case "task":
			t, err := db.GetTask(id)
			if err != nil {
				return 0, nil, gone(err)
			}
			project = t.ProjectID
			add("Task", t.Ref()+" "+t.Title)
		case "agent":
			a, err := db.GetAgent(id)
			if err != nil {
				return 0, nil, gone(err)
			}
			project = a.ProjectID
			add("Agent", a.Name)
		case "topic":
			t, err := db.GetTopic(id)
			if err != nil {
				return 0, nil, gone(err)
			}
			project = t.ProjectID
			add("Debate", t.Name)
		case "access":
			r, err := db.GetAccessRequest(id)
			if err != nil {
				return 0, nil, gone(err)
			}
			project = r.ProjectID
			add("Agent", m.agentName(&r.AgentID))
			add("Asked for", r.Tool+": "+r.Detail)
			if r.Prefix != "" && r.Kind != store.AccessDanger {
				add("Rule", r.Prefix)
			}
			if r.Effect != "" {
				add("What it does", r.Effect)
			}
			if r.Reason != "" {
				add("Why", r.Reason)
			}
		case "question":
			q, err := db.GetQuestion(id)
			if err != nil {
				return 0, nil, gone(err)
			}
			project = q.ProjectID
			add("Question", q.Text)
		case "agentRequest":
			r, err := db.GetAgentRequest(id)
			if err != nil {
				return 0, nil, gone(err)
			}
			project = r.ProjectID
			add("New agent", r.Spec.Name+", "+r.Spec.Role)
			add("Why", r.Reason)
		case "projectRequest":
			r, err := db.GetProjectRequest(id)
			if err != nil {
				return 0, nil, gone(err)
			}
			project = r.ToProject
			add("Asked for", strings.TrimSpace(r.Title+"\n"+r.Text))
		case "mcpRequest":
			r, err := db.GetMCPRequest(id)
			if err != nil {
				return 0, nil, gone(err)
			}
			project = r.ProjectID
			add("MCP server", r.Name)
			add("Runs", strings.TrimSpace(r.Command+" "+strings.Join(r.Args, " ")+" "+r.URL))
			if len(r.Secrets) > 0 {
				add("Keys", strings.Join(r.Secrets, ", ")+" (typed by you in Needs you)")
			}
		case "hookRequest":
			r, err := db.GetHookRequest(id)
			if err != nil {
				return 0, nil, gone(err)
			}
			project = r.ProjectID
			lines = append(lines, hookLines(r.Hook)...)
		case "hook":
			h, err := db.GetHook(id)
			if err != nil {
				return 0, nil, gone(err)
			}
			project = h.ProjectID
			lines = append(lines, hookLines(h)...)
		case "modRequest":
			r, err := db.GetModRequest(id)
			if err != nil {
				return 0, nil, gone(err)
			}
			project = r.ProjectID
			add("Mod", r.Name+" "+r.Version)
		case "memory":
			e, err := db.GetMemory(id)
			if err != nil {
				return 0, nil, gone(err)
			}
			project = e.ProjectID
			add("Entry", e.Key+": "+e.Summary)
		case "file":
			f, err := db.GetAttachment(id)
			if err != nil {
				return 0, nil, gone(err)
			}
			project = f.ProjectID
			add("File", f.Name)
		case "item":
			it, err := db.GetLibraryItem(id)
			if err != nil {
				return 0, nil, gone(err)
			}
			add("Library item", it.Name)
		case "account":
			a, err := db.Account(id)
			if err != nil {
				return 0, nil, gone(err)
			}
			add("Claude account", a.Name)
		}
	}
	return project, lines, nil
}

func hookLines(h store.Hook) []Change {
	return []Change{{Label: "Hook", To: h.Name + " · " + h.Event}, {Label: strings.ToUpper(h.Action[:1]) + h.Action[1:], To: h.Text, Full: true}}
}

func (m *Manager) agentName(id *int64) string {
	if id == nil {
		return ""
	}
	a, err := m.d.DB.GetAgent(*id)
	if err != nil {
		return fmt.Sprintf("agent #%d", *id)
	}
	return a.Name
}

// bodyLines: the body as card lines, in the order the action lists its fields; ids of agents and projects as names
func (m *Manager) bodyLines(project int64, body any) []Change {
	obj, ok := body.(map[string]any)
	if !ok {
		list, _ := body.([]any)
		out := []Change{{Label: "New list", To: fmt.Sprintf("%d rules, instead of the ones there now", len(list))}}
		for _, x := range list {
			o, _ := x.(map[string]any)
			label := show(o["prefix"])
			if _, ok := o["prefix"]; !ok {
				if label, _ = o["text"].(string); label == "" {
					label = show(o["key"])
				}
			}
			out = append(out, Change{Label: label, To: show(o["mode"])})
		}
		return out
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var out []Change
	for _, k := range keys {
		v := obj[k]
		to := show(v)
		id := int64(toFloat(v))
		switch k {
		case "agentId", "leadId", "authorId":
			if to = m.agentName(&id); id == 0 {
				to = "(nobody chosen)"
			}
		case "agents", "participants":
			var names []string
			list, _ := v.([]any)
			for _, x := range list {
				n := int64(toFloat(x))
				names = append(names, m.agentName(&n))
			}
			to = strings.Join(names, ", ")
		case "projectId":
			if p, err := m.d.DB.GetProject(id); err == nil {
				to = p.Name
			}
		case "accountId":
			to = "Default"
			if a, err := m.d.DB.Account(id); id != 0 && err == nil {
				to = a.Name
			}
		}
		label := strings.TrimSuffix(k, "Id") // projectId is shown as the project's name
		out = append(out, Change{Label: strings.ToUpper(label[:1]) + label[1:], To: to, Full: true})
	}
	return out
}

func (m *Manager) applyAction(o *op) error {
	method, path, _ := strings.Cut(o.Path, " ")
	_, vars, ok := findAction(method, path)
	if !ok {
		return errors.New("this is no longer possible")
	}
	_, lines, err := m.target(vars)
	if err != nil {
		return err
	}
	if was, _ := o.Before["target"].(string); was != "" && was != targetText(lines) {
		return errors.New("it changed since the card was made; ask again")
	}
	out, err := m.api(method, path, o.Send)
	if err != nil {
		return err
	}
	if len(out) > 0 && json.Valid(out) {
		o.Result = cut(redactJSON(dropSecretFields(out)), 800) // git's words, the id of what was made
	}
	return nil
}

// planDebate: start_debate
func (m *Manager) planDebate(p store.Project, args map[string]any) (planned, error) {
	name, err := textArg(args, "title", 60)
	if err != nil {
		return planned{}, err
	}
	question, err := textArg(args, "question", 4000)
	if err != nil {
		return planned{}, err
	}
	agents, err := m.d.DB.ListAgents(p.ID)
	if err != nil {
		return planned{}, err
	}
	list, _ := args["participants"].([]any)
	var ids []int64
	var names []string
	for _, x := range list {
		s, _ := x.(string)
		a, ok := agentNamed(agents, s)
		if !ok {
			return planned{}, fmt.Errorf("no agent named %q in %s; agents: %s", s, p.Name, agentNames(agents))
		}
		if !slices.Contains(ids, a.ID) {
			ids, names = append(ids, a.ID), append(names, a.Name)
		}
	}
	if len(ids) == 0 {
		return planned{}, fmt.Errorf("participants: name at least one agent of %s: %s", p.Name, agentNames(agents))
	}
	rounds := 3.0
	if v, ok := args["rounds"]; ok && v != nil {
		if rounds = toFloat(v); rounds != float64(int(rounds)) || rounds < 1 || rounds > 5 {
			return planned{}, errors.New("rounds must be 1 to 5")
		}
	}
	return planned{title: "Debate in " + p.Name + ": " + name, project: p.ID,
		ops: []op{{Kind: opDebate, ProjectID: p.ID, Body: normalizeMap(map[string]any{"name": name, "description": question,
			"participants": ids, "autoRounds": int(rounds)})}},
		changes: []Change{{Label: "Question", To: question, Full: true}, {Label: "Who takes part", To: strings.Join(names, ", ")},
			{Label: "Rounds", To: fmt.Sprintf("up to %d", int(rounds))}}}, nil
}

func (m *Manager) applyDebate(o *op) error {
	out, err := m.api("POST", fmt.Sprintf("/api/projects/%d/brainstorm", o.ProjectID), o.Body)
	if err != nil {
		return err
	}
	if o.CreatedID = idOf(out); o.CreatedID == 0 {
		return errors.New("HobStack did not say which debate it made")
	}
	o.Result = fmt.Sprintf("it is running: #/p/%d/brainstorm/%d", o.ProjectID, o.CreatedID)
	return nil
}
