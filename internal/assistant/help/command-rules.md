# Command rules
Allow / Ask / Block rules for the terminal commands agents run, for all projects and per project.

Open them: Settings → Commands for all projects (`#/settings/commands`); a project's own overrides in its Settings →
Commands (`#/p/{project}/edit?tab=commands`).

## How they work
- A rule covers what a command does, however it is written: `rm -rf` also covers `rm -r` and `bash -c "rm -rf x"`,
  `git push --force` covers `-f` and `--force-with-lease`, `docker compose down -v` covers `docker-compose -f x.yml down
  --volumes`. The most specific rule decides; Block always wins.
- By default a plain `git push` runs. These ask: a forced push, `git reset --hard`, `git clean`, `rm -rf`,
  `docker compose down -v`, `docker volume rm`, `php artisan migrate:fresh` and `db:wipe`, `ssh`, `scp`, `rsync` to
  another computer, `brew install`. `sudo` is blocked.
- An Ask rule lets through what loses nothing: deleting what can be made again (node_modules, dist, build, caches,
  scratch and temporary files, inside the project or the temporary folder), a local rsync, `git clean --dry-run`,
  `migrate:fresh --env=testing`. A Block rule has no exceptions.
- **Allow** runs it; **Ask** refuses it and asks you in Needs you; **Block** refuses it. When a task cannot be finished
  without a blocked command, the agent says so and the task waits for you in Needs you (Allow on T-N, Allow in this
  project, Keep blocked).
- Rules are a safety net, not a sandbox: an agent could get around them (for example with a script).
- Some commands are always refused (e.g. package installs unless the agent has the "Install packages" tool).
- Global page: + Add command, the Allow / Ask / Block switch, Remove, Reset to defaults.
- Project page: "Defaults come from Settings. Override them here for this project, or add commands only this project
  has. Changes save immediately."

## When an agent hits an Ask rule
A COMMAND card in Needs you shows the command and:
- **Allow "<prefix>" on T-N** (for that task; "in this chat" for a chat): allowed for all the agent's runs on it.
- **Allow "<prefix>" in this project**: a project rule.
- **Block**: a project rule that refuses it. **Dismiss**: nothing changes.
The agent wakes and continues after you allow.

## Common problems
- Package installs (npm install, composer require, pip install, go get) are refused: turn on the agent's
  "Install packages" tool, or press Allow package installs for <agent> in Needs you.
- A complex command (for example with `$(...)` or `bash -c`) can be refused by Claude Code itself even when allowed;
  the agent is told to split it or use a script. There is no card for it.
