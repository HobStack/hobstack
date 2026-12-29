# Agent engines: one internal runner, more than one CLI

## Intent
Some agents of a project should run on another provider (Grok now; Codex too; OpenCode for Ollama / OpenAI later) while the
others stay on Claude Code. Chosen per agent. Every provider is driven through its own command line tool and the user's own
sign-in, the way Claude Code is. No OpenRouter.

Changed on 2026-12-29 by the user: Claude Code is optional. The start page asks what to work with, and with Grok only the wizard, the map,
code notes, the moderator, agent drafts and Kai run on Grok too.
Changed again the same day by the user: the start page asks for one provider, not both; others, and the accounts of each, are in
Settings > AI providers, which replaces Claude accounts (docs/features/engines.md).

## Approaches
1. **A neutral run description in Go and one adapter ("engine") per CLI (chosen).** The callers say what the run needs; the
   engine writes the command line and translates the output back. The UI, the tracker and the logs see one format.
2. A text command `hs ...` parsed by a second process: the same translation, plus a parser and a process that add nothing.
3. Pointing Claude Code at another provider's API: needs a gateway, and loses the provider's own sign-in and tools.

## Design
- `runner.Spec` holds the neutral description: engine, model, effort, system prompt, allow / deny rules, MCP servers, extra
  folders, plugin folders, hooks, budget, session to resume, fork. No caller builds CLI flags anymore.
- Rules are written in one syntax, the one HobStack already uses (`Bash(git push:*)`, `Edit(//dir/**)`, `mcp__team__*`).
- The common event format is Claude Code's stream-json, which the logs, `tracker` and the UI already read. An engine turns its
  own lines into it (tool names, inputs and results included).
- An engine that cannot enforce a rule of the run refuses to start it, with the reason. It never runs with fewer limits.
- A session belongs to its engine: another engine starts a new session.
- An account problem on another engine (limit, sign-in) concerns its agents only, not the whole project.

## Grok (checked with grok 2.0.31)
- `grok -p --output-format streaming-messages-json`, the turn on stdin. The events already have Claude's shape; tool names,
  tool results and refusals differ. `permission_denials` is never sent: the engine rebuilds it from the refused results.
- Grok has no flag for MCP servers or hooks, and by default it reads the user's Claude and Cursor settings, **allow rules
  included**. So each agent gets its own `GROK_HOME` under `~/.hobstack/grok/`, with a `config.toml` (0600) written before each
  run: the MCP servers, everything from Claude / Cursor off, `[claude_compat] imported = true` (without it the allow rules of
  `~/.claude/settings*.json` apply). `GROK_AUTH_PATH` points at the user's own sign-in. Sessions live in that home.
- In headless mode a call that needs an approval **ends the whole turn**; a call refused by a rule or a hook does not. So a
  `PreToolUse` hook (`failClosed`) asks HobStack's guard about every call, and the same rules also go as `--allow` / `--deny`:
  a call runs only when both agree.
- The engine is part of the agent's model id (`grok/grok-4.7`), so no new column, API field or select.
- No budget option and no cost: a Grok run counts as $0, so a project's budget never stops it.

## Order
1. The neutral description, with Claude moved on it (no visible change). 2. Grok. 3. Codex (done, details in docs/features/engines.md). Later: OpenCode.
