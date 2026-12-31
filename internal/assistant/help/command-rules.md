# Command rules
What agents must ask about before they run it, described in words, for all projects and per project.

Open them: Settings → Commands for all projects (`#/settings/commands`); a project's own answers in its Settings →
Commands (`#/p/{project}/edit?tab=commands`).

## How they work
- The list describes what is risky, not commands: deletes files that cannot be made again; deletes, empties or resets a database;
  loses uncommitted git work or rewrites the history on the server; connects to another computer; publishes or changes production;
  installs programs on the computer; runs as administrator. **+ Add** takes your own, e.g. "Sends emails to customers".
- Agents get the list with each run and judge every command against it, in any language or framework.
- **Ask**: the agent explains what the command does and waits for your OK. **Block**: it does not run it (when a task cannot
  be finished without it, it may still ask you). **Allow**: it runs.
- Under a description is what HobStack itself stops, even when the agent does not ask, however it is written (`rm -r`
  counts as `rm -rf`, `git push -f` as `git push --force`).
- No question for a plain `git push`, for what can be made again (node_modules, build output, caches, temporary
  files) and for what the agent created itself on the task.
- A short order is only that order: after "push it" or "commit", an agent that also tries a merge, a tag, a release (or, after "commit", a push) is
  refused by HobStack and offers the step at the end instead. Name the step ("merge and push"), or where it goes ("push to main"), and it may do it.
- It is a safety net, not a sandbox: a command the agent misjudges, or a script that hides one, can still run.
- **Exact commands** (folded, under the list): a rule for one command, e.g. `docker`. It wins over the descriptions; of two the
  longer decides, and Block always wins.
- Some commands are always refused (package installs unless the agent has the "Install packages" tool).
- A project's page: Inherit, or its own answer, and descriptions only this project has. Changes save immediately.

## When an agent wants your OK
A card in Needs you, on the task or above the lead's chat, says what the command does and shows it exactly:
- **Allow**: only that command, on that task (or in that chat).
- **Don't allow**: the agent is told, and looks for another way or says what is left.
- **Allow in this project**: no more questions here about that description.
The agent stops while it waits and goes on by itself after your answer. For an exact command on Ask the card has Allow "<command>"
on T-N / in this project, Block and Dismiss; for one on Block, Allow or Keep blocked.

## Common problems
- Package installs (npm install, composer require, pip install, go get) are refused: turn on the agent's
  "Install packages" tool, or press Allow package installs for <agent> in Needs you.
- A complex command (for example with `$(...)` or `bash -c`) can be refused by Claude Code itself even when allowed;
  the agent is told to split it or use a script. There is no card for it.
