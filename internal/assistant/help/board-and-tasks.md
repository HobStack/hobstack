# Board and tasks
The Tasks section of a project is a board where tasks move from Queued to Done; click a card for the whole story.

Open it: `#/p/{project}/tasks` (the Tasks section; it is also what `#/p/{project}` opens). One task: `#/p/{project}/tasks/{task}`
(the task's id, not its T-number).

## Columns
Needs you (things waiting for you, see Needs you) | Queued | In progress | your own columns (see Stages) | Review | Done.
- Blocked tasks sit in Review with a red "Blocked" line.
- Done shows the latest cards that fit on the screen (at most 12, at least 3), so the board does not scroll unless another column is long; "Show N more" brings the rest. The search box (title or T-number) filters every column.
- The buttons above the board: **Columns** (your own columns), **↻ Recurring** (recurring tasks), **Deleted (N)**
  (deleted tasks, with Restore).
- The bar at the bottom of the page shows the folders' git branch and Docker services (see Git and Docker bar).

## Creating a task
**+ Task** (top right), or "+ Add a task" under Queued or under one of your columns.
The New task form has Title, Description, Done when (one item per line, at most 5, 120 characters each), the
assignee or "Column (first free agent)", and Attach files (or paste / drop files). The agent picks it up by itself
while the team is running.

## Moving tasks (drag and drop)
Dropping a card does the column's action:
- onto Done: Accept (from Review / Blocked) or Close (from Queued);
- onto Queued: Send back (from Review, asks for a reason), Unblock (from Blocked), Reopen (from Done, asks for a reason),
  Resume (a task you stopped), Approve (one that waits for your OK);
- onto one of your columns: Move, Send back or Reopen into that column.
In progress and Review take no drops ("Tasks get here only through the agents' work."). A task an agent is working
on cannot be moved ("An agent is working on T-N; wait for it to finish."). The card's ⋯ menu has Stop / Resume,
Move to… and Delete.

## The task window
Opens with the summary: the state and a status line (who works on it or what it waits for), Goal, Done when,
Outcome, Verified, Not done, How it works and Left for you. Then "Full description" / "Full report", the Changes
list (files the task changed; click one to see the file and its diff) and the tabs Activity, Conversation,
Commands (when commands ran), Files, Hooks (when hooks ran), Flow (the delegation tree).
Actions, depending on the state: Accept / Send back (when you decide; with Decide questions and quick reasons),
Accept / Unblock (Blocked), Stop / Resume, Nudge (nobody is moving it), Restore (deleted), Delete, and the
Comment box (reply to the agent; its answer comes back as a comment on the task, in Conversation, never in the chat).
Copy link copies the task's address.

## Deleting
Delete archives the task (its run stops); the toast has Undo, and Deleted (N) above the board lists them with Restore.

## Common problems
- "Waits for your OK" on a card: it was added with **Wait for my OK** (New task), or by the assistant when you asked for a task not to be started
  yet. It stays in Queued, no agent starts it; **Approve** (⋯ or in the task), or tell the assistant to start it.
- "Starts after T-5" on a card: the lead made it wait for another task. It stays in Queued and starts by itself once that one is Done
  (or deleted); **Start now** in the task lets it start at once.
- "Stopped by you" on a card: you stopped it; Resume from ⋯ or drag it to Queued.
- "No one is moving this task": see Troubleshooting (a task stuck In progress).
- "Team paused" / tasks do not start: the team is stopped; press Start team on the top bar.
- "Hook failed: <name>": a project hook's command failed on this task (see Hooks).
- "Waiting on <project>" (blue) with "⇢ <project> · T-N" tags: the task asked a linked project for work and stays In
  progress until that project delivers it (then it goes back to Queued with the report). A tag reading "approval" waits
  for you to approve the request in that project's Needs you; a click on a tag opens that project's task (or board).

## A long command (Docker build, long tests, import)
An agent on a task can hand a long command to HobStack and end its turn: it uses nothing while the command runs. The card says
"Waiting: docker build · 12 min" with **Stop**; the task stays in In progress. When the command ends, the agent is woken with the result and
goes on (or tells its lead that it failed). If you asked the lead to let you know, it does so then.
- The command rules (Settings → Commands) apply as for any command; what HobStack cannot check for sure the agent runs itself, as usual.
- At most 3 run at once in a project, one per task. After 2 hours the task goes to **Needs you**: **Leave it** or **Stop**.
- It goes on while HobStack is closed or updated. After a restart of the computer the agent is told that it was interrupted.
- **Stop** (or deleting the task) ends the command; the task waits in Queued until **Resume**. Stop team lets a running command end.
