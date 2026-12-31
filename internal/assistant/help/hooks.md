# Hooks
Per-project rules: when something happens (an agent uses a tool, a task moves), run a command or give the agent an instruction.

Open it: the project's **Hooks** section (`#/p/{project}/hooks`).

Every new project starts with one rule, turned off: **Document new endpoints on Done** (When a task enters Done, an instruction to
its agent: if the task added or changed HTTP endpoints, write or update one Markdown file per route in `documentation/`,
with the flow, parameters, responses and curl examples). It is a normal rule: turn it on with its switch, edit it or delete it.
Projects created before it existed do not get it.

## Adding a hook
**+ Add hook** (at most 50 per project). The form: Name, Event, the event's filters, "What it does": **Command** (a shell
command on this machine) or **Instruction** (a text the agent receives), then **Add hook** / Save. Rules are saved as
you change them; the switch turns one on or off, Delete removes it, drag reorders within an event.

## Events
While an agent works (Claude Code), in every agent run of the project, chat included:
- **Before a tool**: a command can deny the call (exit 2). "Tools · optional" ticks which tools (nothing ticked: every tool).
- **After a tool**: e.g. a formatter or linter after an edit.
- **Agent stops**: can make the agent continue. **Session start**. **Message to the agent**.
- **Before compaction**: command only.
On tasks (HobStack):
- **Task created**, **Report sent**, **Sent back**, **Needs you** (a task starts waiting for you), **Run failed**.
- **Before move**: From / To column (or Any column); the move waits for the command.
- **Entered column**: one Column; runs after the task arrived.
Git (in the project's folders):
- **Before commit** / **Before push**: run before an agent's `git commit` / `git push` (and before the git bar's Push). A failing
  command stops the commit or the push, and the agent gets the command's output.
- **After commit** / **After push**: after an agent made a commit or pushed (and after the git bar's Push).
- **New commits on remote**: the remote branch got commits from somewhere else (someone else's push). HobStack looks every
  10 minutes, only for projects with such a rule, and also after a Fetch in the git bar.
- **New version**: a new tag appeared on the remote (pushed by an agent, the git bar or anyone else).
Each git rule has an optional **Branch** (e.g. `main`, `release/*`; `*` matches within a part, `**` across parts; for pushes it is
the branch pushed to), for New version a **Tag** pattern instead (e.g. `v*`), and, when the project has several folders, a
**Folder** (Any folder by default). A git rule's row lists its **Last runs** (status, branch, when, how long, the output).

## What to expect
- A command runs with your user's permissions, without asking. A hook can block a tool, never approve one.
- On tasks a command runs in the assignee's folder; the card shows "Hook: <name> running…" (with Stop), "Hook waiting"
  (more than 4 at once), or a red "Hook failed: <name>" until the task's next move. Output is in the task's Hooks tab.
- A command on a Claude Code event (Before / After a tool, Agent stops...) that runs longer than half a second shows in
  the agent's chat ("Hook Lint running after Edit", in the "is working" block) and on its task's card ("Hook: Lint
  running…", no Stop: it ends with the agent's run). A non-zero exit goes into the task's history ("Hook Lint failed
  (PostToolUse Edit) · exit 1 · 3.2s: <last stderr line>"; exit 2 reads as what the hook did: blocked the tool, kept the
  agent going, gave it feedback), or as a row in the agent's chat for a run with no task.
- While a Before move command runs, the task stays drawn in its old column and other moves are refused
  ("A hook is running on T-N").
- An instruction on a task is a note to the assignee; with no assignee it is skipped.
- Commands get HOBSTACK_PROJECT, HOBSTACK_TASK, HOBSTACK_AGENT and similar variables.
- Git commands also get HOBSTACK_GIT_FOLDER, HOBSTACK_GIT_BRANCH (New version: HOBSTACK_GIT_TAG), HOBSTACK_GIT_REMOTE,
  HOBSTACK_GIT_FROM, HOBSTACK_GIT_TO and HOBSTACK_GIT_COMMITS; a git rule can fire with no task (the git bar, the remote), then
  an instruction goes to the root lead.
- What git rules do not see: git run inside a script the agent starts (Before rules read the command line), git in your own
  terminal or editor, and a commit made while one of the folder's After commands still runs. Remote events can lag up to 10 minutes.

## After a deploy
A command hook that puts the project in production (its name or command says "deploy", or it updates the project on another
computer over SSH) is known as the deploy. The first time one goes through, the root lead asks you, in Needs you, for the address
where the live version can be tested, also with Full autonomy; Dismiss = it does not ask again. The answer is kept in the Memory
tab as `deploy.address` (change it there) and the lead tests the last deploy at it. After each later deploy HobStack opens the
address by itself; the lead hears of it, and tells you, only when it does not work.

## Agents and hooks
Agents know the project's hooks that are on (on tasks and git): what each one does happens by itself, so they do not ask you to
do it by hand.
Agents can list hooks, and change them when you ask in chat. A hook an agent wants that runs a command always comes to
Needs you with the exact command (Approve / Decline), even with Full autonomy.

## Common problems
- "Hook failed: <name>": open the task → Hooks tab to read the output; fix the command on the Hooks page; the label
  clears on the next move.
- A move seems stuck: a Before move command is still running; Stop it from the card or the task's Hooks tab.
- "This column was removed. Choose another.": the rule points to a column you deleted.
- "Push stopped by hook <name>" in the git bar's Git panel: a Before push command failed; its output is shown under it. Fix
  the problem (or the rule) and push again. **Stop** next to "Running hooks…" ends a slow Before push command (no push).
