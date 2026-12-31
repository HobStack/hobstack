# Library: tools, skills and MCP servers

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

Done (Library, spec in docs/superpowers/specs/2026-10-08-foreman-library-design.md): tools, skills and MCP servers
reused between projects. The library_* tables (migration 022); package internal/library: proposals copied with OpenRoot,
read-only versions, a plugin per project by hash (--plugin-dir), MCP servers through --mcp-config (a 0600 file with
secrets), probes at Publish (30 s; no probes for user-made items; "Publish without test" after confirmation).
The MCP tool propose_library_item (local MCP only with Shell). API + UI #/library,
Instructions > Library with secrets per project, "Recent use" on the item's page (with the task's project, linked; tool anchored on <build>/<pid>-<hash>/bin/<name>/ in the
Bash commands, MCP by mcp__<name>__*, only runs on a task).

Done (MCP install from the registry, spec in docs/superpowers/specs/2026-10-09-foreman-mcp-install-design.md): the package
internal/mcpregistry searches the official registry (GET /v0/servers, cache 10 min, timeout 10 s, HOBSTACK_MCP_REGISTRY_URL
only http/https) and builds the command (npx/uvx/docker, without optional runtimeArguments; required arguments or headers
= not installable) and reads the servers from ~/.claude.json and Claude Desktop with the credential values hidden
(<hidden>, the server becomes not installable). Library > MCP > + Add server (#/library/mcp/add[?project=]): search, From
your Claude, Install with a name, the exact command confirmed, the key values for the project (secretValues, used for the
probe) and Install without test; POST /api/library/install-mcp creates the published item and installs it in the project
atomically.
The Add manually form (library.js newForm) takes the arguments and the secret names one per field (row-list.js rowList: remove, "+ Add", Enter adds a row); a pasted command line fills the rows (row-list-logic.js splitArgs, quotes and backslashes kept, tested), a pasted "NAME=value" keeps NAME, and a whole command pasted into Command splits into command + arguments.
A remote server's secrets are HTTP headers (library.ValidHeaderName, any case; the ones the client sets are refused), sent with the value exactly as written (mcpServer); AUTH_TOKEN stays the shortcut for "Authorization: Bearer <value>". The form has Headers rows with name + value (row-list.js headerList, headerOf / parseHeader tested: a pasted "Name: value" or curl -H fills both); POST /api/library takes secretValues, saved as global keys. Own headers win over OAuth (no probe, no sign-in).

Done (local MCP catalog, spec in docs/superpowers/specs/2026-10-10-hobstack-mcp-catalog-design.md): the official registry
answers in 5-40 s to new searches, so mcpregistry.Catalog keeps the latest version of each server in
~/.hobstack/mcp-registry.db (a separate file, schema with user_version, rebuilt if broken). The first full sync
goes page by page (full_cursor + full_started in meta, resumed after a restart; a rejected cursor = restart from page 1), then
an update with updated_since = last_sync_at - 1 h (deleted/deprecated and the versions refused by normalize remove the row).
A goroutine in cmd/hobstack: at startup and every hour if Due (24 h). GET /api/library/registry searches locally when it is
ready (words with instr, exact name first, 30 per page), otherwise at the registry with a 60 s timeout; the response has catalog
(state/count/updatedAt/syncing/lastError); /registry/status and POST /registry/sync (202/409). UI: the status row
with Update now (poll every 3 s while it runs), cancellable search (api() takes signal; errors have status and data).

Done (Add skill from Claude and skills.sh, spec in docs/superpowers/specs/2026-10-10-hobstack-skill-install-design.md): limits of
200 files / 10 MB for skills; library_sources (migration 031) keeps the item's source. Package internal/skillsrc: skills.sh search,
the Official list from anthropics/skills, Fetch in two passes pinned to the folder's commit, local sources (Claude Code, claude.ai
synced, plugins), Fingerprint. Endpoints /api/library/skills/*; the prepared folders have a 30-min token; the install
publishes the item and optionally enables it; source/check|prepare|update replace the version with PublishReplaceStaged under the
item's lock. UI #/library/skill/add (Official / From your Claude), warnings for scripts and sensitive content, "Update
available" with a diff, daily check of the sources (CheckSources, at startup and hourly; ErrRateLimited stops the loop).

Done (refused skills): claude allows by itself the skills from plugins (Library) without allowed-tools and refuses
the ones that come with Claude Code (e.g. claude-api) or give themselves tools through allowed-tools. "Skill" does NOT go into allow: a skill
with allowed-tools would bypass the permissions (verified with claude 2.1.328, an agent without Shell ran Bash through a skill). One card
per skill (detail normalized to {"skill":"<name>"}, team.SkillOfDenial / SkillDetail, merged by detail in store);
the card "<agent> wanted the skill "x"" has "Add "x" to this project": POST /api/access/{id}/install-skill if it is in Library,
otherwise #/library/skill/add?project=<pid>&q=<name>. Any install of the skill in the project (card, Add skill, PUT library)
calls team.SkillAvailable: its cards close and the agent gets the note with "hobstack-library:<name>".
"Open <agent>" from Needs you (access requests, blocked tasks) stays on the page and opens the agent's panel on Details.

Done (agents ask for MCP servers, spec in docs/superpowers/specs/2026-11-08-hobstack-agent-mcp-install-design.md): the MCP tool
install_mcp (all agents) makes a request (mcp_requests, migration 036; max 5 open, a name from Library = enabling it);
the user ALWAYS approves it in Needs you, even with Full autonomy (the exact command, optional keys, Install / Decline; Install =
web.createMCP, the same path as Library > MCP > Add server, only in the request's project); the agent learns through a note in the queue.
Exception: a lead / a root in a run started from a user message in chat (requestOf, like create_recurring;
Full autonomy does not count) installs directly, if the server needs no keys (team.SetMCPInstaller -> web.installForAgent, with the probe;
a failed probe = team.MCPTestError, the request still goes to Needs you; a name from Library is only enabled). The new item has
MadeBy = the lead and source_project_id = the project (set after publishing); the item's page shows "Made by <agent> in <project>".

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

Done (always-loaded skills): a skill otherwise loads only when its description matches (verified: the 3 defaults
had not been called at all). "Always load": the global flag library_items.always_load (on the skill's page, under Default for all projects;
PUT /api/library/{id}/default {alwaysLoad}) and the project's choice library_always (migration 042; Instructions > Skills, "global" /
Reset; PUT /api/projects/{id}/library/{item}/always {on: true|false|null}, null = follows the flag). store.AlwaysLoadIn decides;
library.Build puts in the turn the line AlwaysLoadLine ("load each of these with the Skill tool, unless it is already loaded in this
conversation": in a resumed session it does not reload). Only the skills turned on in the project. Verified with claude 2.1.332: it calls Skill first.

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

Done (Atlassian in Library): at startup web.SeedLibrary adds once per installation the published remote MCP item
atlassian-mcp-server (https://mcp.atlassian.com/v2/mcp, auth oauth, no project install, not a default), unless an MCP item on
the host mcp.atlassian.com already exists; the seeds table (migration 048) records it, so an item the user deletes is not added again.

Done (Delete instead of Unpublish): an item's page has Delete (DELETE /api/library/{id}, library.DeleteItem; 409 for a proposal, which is
declined): the rows go by cascade (versions, installs, keys, sign-ins), then its folders, and the server's open sign-in cards are closed; every
project loses it from the next run. The status "unpublished" is only left on items of older versions: hidden, and when no project has them
installed they do not hold their name (library.NameHolder / ReleaseName; itemsHoldingName for "In library"). Item names are lowercased
on save (library.ValidateInput), so capital letters are not an error.

Done (skills at odds or of no use): the root agent has the text of the always-on skills in context, so it reports what does not work out
through the MCP tool report_skill_problem (roots only; problem conflict | not_useful, skills, why): a card in Needs you (skill_problems,
migration 072; team/skill_problems.go, web/api_skill_problems.go, js/skill-problems.js; also the bell and notifications, key sk:<id>), also
with Full autonomy. It is asked by a line in the turn (skillCheckLine), once per change of the project's always-on skills and versions
(skill_checks, saved only when the run ends well), so it costs one line on one run, not one on every turn.
Conflict: only always-on skills; Stop = no longer always on (the skill's global flag when it is set there, so in every project; and the
project's own choice), the skill stays installed for / in chat; with three skills the card stays for the other two. Not useful: Turn off here =
off in this project; until it is decided, the skill is left out of the conflicts there. Keep = never reported again (a conflict: in no project, the skills are the same everywhere). A report the user settled from
Settings is no longer shown. No note wakes the agent: for 14 days the turns name the stopped skills, so conversations that already loaded one drop it.
Kai sees the same cards (GET /api/needs) but does not look for problems itself.
