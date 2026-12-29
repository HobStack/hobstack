# Engines: agents on Claude Code, Grok or Codex

How it works and why. Read before changing this area; keep it up to date. Spec: docs/superpowers/specs/2026-12-29-agent-engines-design.md.

Done (one internal runner): every run is a `runner.Spec` in HobStack's words (engine, model, system prompt, Allow / Deny rules, MCP servers,
folders, hooks, session); an engine (runner/engine.go) writes the tool's command line and, when its output differs, translates it to Claude
Code's stream-json, the only event format the tracker, the run logs and the UI know. Callers never build flags. Claude: runner/claude.go
(`Spec.ClaudeArgs`); moving to it changed no command line (compared for 279 runs made by the tests, before and after).

Done (Grok): an agent whose model is `grok/<name>` runs on the user's own `grok` command and sign-in (runner/grok.go; checked with grok 2.0.31).
The engine comes from the model id (models.Split), so there is no column for it. The model list comes from `grok models`, asked at startup and
hourly (web/tools.go), without its `claude-*` ones; which exist depends on the account, so a name is checked only for its form and grok refuses
unknown ones. `grok/default` sends no --model: grok picks.
- Each agent has its own GROK_HOME, `~/.hobstack/grok/agent-<id>` (about 16 MB, sessions included; the ones of deleted agents go at startup).
  HobStack's own runs have one too; Spec.OneShot deletes it when the run ends, the rest go at startup, the assistant's stays.
  Before each run HobStack writes in it config.toml (0600, removed after the run: it can hold secrets), hooks/hobstack.json and hobstack-rules.json.
  GROK_AUTH_PATH points at the user's `~/.grok/auth.json`, or at the project's account. The user's own `~/.grok/config.toml` is not read or changed.
- `[claude_compat] imported = true` and the `[compat.*]` switches keep out the user's Claude and Cursor settings. Without the first, grok
  applies the allow rules of `~/.claude/settings*.json`, permissions HobStack did not give.
- Permissions have two layers, and a call runs only if both agree: the same rules as `--allow` / `--deny`, and a PreToolUse hook with
  `failClosed`, `hobstack grok-guard <rules>` (internal/toolguard), which refuses whatever no rule allows. The guard is needed because in
  headless mode a call that would need an approval ends grok's whole turn, while one refused by a hook comes back to the agent as an error.
  If a turn still ends that way, the run counts as finished with a denial, not as failed.
- A shell command grok cannot check against the rules (`$(...)`, a variable in it) is refused and the turn goes on; it follows the same path as
  Claude Code's unverified commands (docs/features/permissions.md).
- Tool names, inputs and results are translated (runner/grok_events.go): `run_terminal_command` is Bash, `use_tool team__x` is `mcp__team__x`.
  Grok does not list refusals in its result; they are collected from the refused calls, so Needs you works the same.
- The project's Claude Code hooks run too; the tool name in their input is grok's own (`run_terminal_command`), matchers understand both. Grok
  sends Stop again when it closes (`reason: shutdown`); hook-run ignores that one.
- The agent's session belongs to its engine: changing from Claude to Grok or back starts a new one (the hash holds the engine).
- A Grok run that fails or cannot start (not installed, signed out, over its limit) is a failed run of that agent. It does not pause the project
  and does not mark its Claude account.
- No cost: a Grok run counts as $0, so a project's budget per run never stops it (user decision). Tokens are in Stats.
- No context: grok does not report it, so it is hidden for Grok agents only (chat, task window), what a Claude session left on the agent is
  cleared at its first Grok run, and the project's context threshold does not apply (grok compacts by itself). The same for Kai on Grok.
- Effort Max is sent as xhigh; a command left in the background is stopped when the run ends. Not checked on Windows.

Done (Codex): an agent whose model is `codex/<name>` runs on the user's own `codex` command and sign-in, a ChatGPT subscription or an OpenAI key
(runner/codex.go, codex_events.go; checked with codex-cli 0.180.0). Models: `codex debug models`; `codex/default` sends no --model.
- `codex exec --json`, the turn on stdin, `resume` / `fork <thread>` for the session. Each agent has its own CODEX_HOME,
  `~/.hobstack/codex/agent-<id>`, handled like Grok's: config.toml (0600, removed after the run), hooks.json, the rules, skills as links.
  The user's own `~/.codex/config.toml`, plugins and MCP servers are not read.
- The sign-in (`auth.json` and its lock files) is linked, not copied: codex renews it in place, through the link. A sign-in kept in the system
  keychain cannot be used; the error says what to set.
- **The guard is the only check** (`hobstack codex-guard <rules>`, internal/toolguard): codex has no allow / deny flags for this. Its
  hooks fail open (a guard that is missing let the command run), except for exit code 2, so the command is `<guard> || exit 2` and everything
  the guard cannot read is refused. It sees shell commands, apply_patch (every file in the patch is checked, moves included) and MCP calls.
  A patch typed in the shell (`apply_patch <<EOF`) is refused: codex would apply it without naming its files to the hook.
- What no hook sees is off: hosted web search unless the agent has Web search, subagents, plugins, a shell with a terminal
  (`unified_exec_tty`; commands could be typed into it after the check).
- Codex's own sandbox is off for agents that write or run commands (it would block the caches of go, npm, composer), as on Claude Code;
  runs with neither (Kai, some helpers) have it read-only.
- Its events do not show refused calls or the lines of a patch: the guard writes both in hobstack-calls.jsonl (runner.CodexCall) and the
  translator reads them, so Needs you and the task's changes work the same. Line numbers are looked up in the file after the change.
- Tokens: codex reports the total of the whole session, so the run's are the difference from what the session's file had before. No cost: $0.
- Context: it is in the session's file (`token_count`), so unlike on Grok it is shown and the project's context threshold applies
  (models.ReportsContext).
- Not on Windows yet: the guard's command line was not checked there, and hooks fail open. The card says so (`available`), the start page leaves it out.
- Checked live, with only codex on the machine: Kai, the wizard, an agent that edits, tests and reports, `git push` and a patch outside the
  folder refused, memory across chat messages, a fork, Stop (the command it was running stops too).

Done (AI providers; Claude Code, Grok and Codex are equal, none is required): app.json has the main one (`provider`) and the others that are on
(`providers`). The start page (claude-setup.js) asks a new user for one, the main one, then shows its install and login steps; there is no
"both" (user decision). The rest is in Settings > AI providers (providers.js, web/api_providers.go): on / off, Set up, Make main, accounts.
A new user (no projects) or one without a working Claude Code is asked; somebody who already works with it is not (`provider` stays empty =
Claude Code).
- The main provider runs what the user chose no model for: models.Default / models.Adapt turn HobStack's own Claude models (a new project's
  lead, the team the wizard proposes, agents added by leads, drafts, the moderator, code notes) into that provider's default (`grok/default`, `codex/default`) when it is not Claude. A model the
  user picked for the wizard, the map or Kai stays while its provider is on (models.Usable). The model of an agent is never changed.
- Make main leaves the old one on. The main one cannot be turned off, nor one that agents use (409 with their number).
- The model lists show only the providers that are on, the main one's first.
- Runs wait (team.Hold) only while no provider that is on is installed (Server.syncHold). An agent whose own tool is missing fails its run;
  the project goes on.
- Checked live with no claude on the machine: the wizard, a draft, the map, Kai, and an agent in a project with a budget.

Done (accounts of Grok and Codex): `tool_accounts` (migration 071) + projects.tool_accounts (`{"grok": 3}`; missing = Default, the machine's
sign-in) + the assistant's in app.json. An account is a separate `grok login` / `codex login`, opened in a terminal with GROK_HOME / CODEX_HOME =
`~/.hobstack/<provider>/accounts/<id>`; the tool keeps the sign-in there, HobStack only passes its path. Check lists the models, which costs
nothing. One table, one set of routes (`/api/providers/{provider}/...`) and one list in the UI for all of them.
- Store.ProjectEnv gives a run the accounts of every provider and the engine takes only its own (runner engineEnv), so grok never sees Claude's
  token. XAI_API_KEY wins over a sign-in in grok (checked), so it is removed from the runs of an account; Default inherits it. The same for CODEX_API_KEY.
- Another account starts new sessions (it is in the session's hash). API keys as accounts: not done.
- An agent on an account could read its sign-in file, as it could the machine's own.

Next: OpenCode (Ollama, OpenAI by API key).
