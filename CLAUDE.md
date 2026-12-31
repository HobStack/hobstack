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
- Live output through SSE (not websockets; the terminal panel is the one exception). UI: HTML + vanilla JS, embedded with `embed`.
  The project's stream sends a ping every 15 s as an event ({"type":"ping"}, not a comment); workspace.js reopens it
  and reloads everything (resync) after 45 s with nothing (also checked on visibilitychange / online). A subscriber with a full buffer is
  removed by events.Hub (channel closed, the stream ends, the browser reconnects), no longer losing events silently.
- No Docker at runtime; Docker only for dev if needed.
- A single active run per agent. Stop kills the whole process group.
- In -p, claude does not exit after "result" while it has a command in the background (dev server): the runner stops it (SIGKILL on
  its group, the background command has its own group and stays) after runner.AfterResultGrace (10 s); the run stays done.
- Listens only on localhost, no authentication.
- Preference: minimal dependencies. SQLite through modernc.org/sqlite (pure Go, no CGO).

## Feature map
What every feature does, its decisions, limits and what was verified, is in docs/features/ (not loaded by itself). Before changing
an area, read its file; a feature that crosses areas: read each one. To find something by name: `grep -rn "<word>" docs/features`.

| File | Covers | Packages |
|---|---|---|
| [projects-and-setup](docs/features/projects-and-setup.md) | new project / folder wizard, folders, categories, project Settings tabs, agent draft and names | setup, draft, agentnames |
| [team-and-agents](docs/features/team-and-agents.md) | hierarchy, canvas, Full autonomy, linked projects, start / stop / pause, sessions and context, effort | team, runner, prompt |
| [tasks-and-board](docs/features/tasks-and-board.md) | task window, columns, recurring tasks, review, files on a task, task changes, summary, New task form | team, store, schedule, taskfiles, gitsnap |
| [needs-you](docs/features/needs-you.md) | questions from agents, stuck tasks, the bell | team, web |
| [permissions](docs/features/permissions.md) | what agents may run or write, command rules, grants, read-only chat, blocked commands | prompt, team |
| [chat-and-code](docs/features/chat-and-code.md) | agent chat, @ and / pickers, pasted and visual files, paths, code explorer, file window | web/static/js, codefiles, clipfiles |
| [hooks](docs/features/hooks.md) | rules on Claude Code events and on task moves | hooks, team |
| [brainstorm](docs/features/brainstorm.md) | the debate, moderator, verdicts | team, moderator |
| [assistant](docs/features/assistant.md) | Raphael (named Kai in the code): its page and panel, tools, changes with Apply / Undo, following work, suggestions, reminders | assistant |
| [library-and-mcp](docs/features/library-and-mcp.md) | Library items, installs, defaults, recommended MCP servers, own tools, skills.sh, MCP sign-in (OAuth) | library, mcpconfig, mcpauth, skillsrc |
| [memory-and-map](docs/features/memory-and-map.md) | remember / recall, code notes, Mermaid map | store, codenotes, cartograph |
| [accounts-and-stats](docs/features/accounts-and-stats.md) | account per project, limits and switching, the Stats tab | runner, team, store |
| [avatars](docs/features/avatars.md) | shapes, colors, faces and motion of the agents' and the assistant's avatars | web/static/js, avatars, avatardraw |
| [desktop-icon](docs/features/desktop-icon.md) | the assistant on the desktop (macOS, Windows), its bubble, Quick Chat | cmd/hobstack |
| [navigation-and-ui](docs/features/navigation-and-ui.md) | top bar, Cmd+K, project tabs, avatars, dialogs, onboarding | web/static/js |
| [themes-and-mods](docs/features/themes-and-mods.md) | themes and layouts, mods, examples (contracts: docs/themes.md, docs/mods.md) | themes, mods, gallery |
| [git-and-docker](docs/features/git-and-docker.md) | the status bar at the bottom of a project | devstate |
| [terminal](docs/features/terminal.md) | the user's shell in a panel above that bar, only in the app window | term |
| [remote-machines](docs/features/remote-machines.md) | Settings > Machines, tunnels, remote projects | remote |
| [desktop-and-updates](docs/features/desktop-and-updates.md) | app window, tray / menu bar, notifications, logs, feedback, releases, signing, in-app update | cmd/hobstack, selfupdate, claudecli, notify, autostart, appprefs |
| [demo-kits](docs/features/demo-kits.md) | isolated demo instances in .demo/, landing page shots, README pictures | .demo |

The design specs are in docs/superpowers/specs, the plans in docs/superpowers/plans.

## Later
Next (separate sub-projects, each with spec + plan):
2. Library of agents reused between projects
3. Live approvals (--permission-prompt-tool), global "Live activity" feed
4. Runs & logs, Settings
After: service install, goreleaser, git worktrees.
Saved ideas (no spec): self-hosted company admin, only limits and settings, no commands on machines (docs/ideas/2026-10-07-company-admin.md);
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
- A finished feature or a changed behavior is written in its docs/features file, not here. This file gets at most one line: a new area in the Feature map, or a rule that holds for the whole project. Keep it under ~15,000 characters.
