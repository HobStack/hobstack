# Kai as the general assistant: his own page, a persona, the missing actions, following work

Status: approved by the user (2026-12-27). Extends 2026-12-16-hobstack-assistant-design.md and replaces two of its
non-goals: Kai may now pass work to a project's lead, and he may speak without being asked, but only about something
the user gave him to follow.

Marks: **[user]** = the user decided it; **[call]** = proposed here, the user can change it when reading.

## Intent and why
[user] Kai becomes the general assistant, able to manage the projects and the work in them. Today he explains the app
and changes its configuration, but the user still opens each project to talk to a lead, decide on a task or see whether
the work ended. After this, one conversation covers it: "add a search box to Fernly and tell me when it is ready".

## Goals
1. [user] A page only for Kai, similar to the reference picture: projects on the left, chat in the center, tasks on the right.
2. [user] A persona the user shapes as they like.
3. [user] The missing actions: create / delete projects, decide on tasks, write to agents, answer their questions.
4. [user] Kai follows what he was given and comes back when it is ready, stuck, or needs the user.

## Non-goals
- Kai does not read or write project code, run commands or plan inside a project; the lead does that.
- He does not watch everything. No reaction to work nobody asked him to follow.
- No new tools for hooks, secrets, accounts, linked projects or mods; he still opens their page.
- One conversation and one persona. No several assistants, no voice. Projects on remote machines are not covered.

## Anti-goals (a failure even if it works)
- Tokens spent while nothing happened.
- Kai and a lead giving agents conflicting work.
- A persona that loosens a safety rule.
- A flood of messages: ten small events must not become ten answers.

## Approaches
How Kai learns that work moved:
1. **Follow what he was given** (chosen by the user): the server watches the followed items without a model and wakes
   Kai only for an event that matters. Needs a small table and a watcher.
2. Supervise everything: more autonomous, but costly, noisy, and it competes with the leads.
3. Check on an interval: simplest, but late, and it pays for checks that find nothing.

## Part 1: the page
Route `#/kai` (fixed, whatever the persona's name). [call]

```
┌────────────┬────────────────────────────────┬───────────────────┐
│ navigation │ (K) Kai · following 2   [New]  │ Needs you       3 │
│ of the     │                                │  Fernly · Mara    │
│ active     │  chat, change cards,           │ Following       2 │
│ theme,     │  reports from followed work    │  Fernly · T-16  × │
│ with ✦ Kai │                                │ In progress     5 │
│ on top     │                                │ Review          4 │
│            │ [Write to Kai…]         [Send] │ Queued ›  Done ›  │
└────────────┴────────────────────────────────┴───────────────────┘
```

- The navigation stays the active theme's (top, side or rail). The page does not force a sidebar; with the sidebar
  layout it looks like the picture. Kai is the first entry of the main menu in every layout. [call]
- Same conversation as the floating panel: one state, two places. The rendering of messages, cards, mode choice,
  context ring and composer in assistant.js is split from the panel so both use it. On `#/kai` the floating button and
  panel are hidden; leaving the page brings back the button. ⌘K "Ask Kai" on this page sends into the page's chat.
- The page works also when the floating button is turned off in Settings.
- Right column, over all local projects, newest change first; each row shows the project's mark, the title, the state
  and the agent, and opens the task or the item in its project:
  - **Needs you**: the bell's items for this machine's projects, from the same source. Items of remote machines stay in
    the bell only; when there are some, a last line says "N more on other machines" and opens the bell. [call]
  - **Following**: what Kai follows, with × to stop.
  - **In progress**, **Review**, **Queued**, **Done** (the last 7 days). A task in a project's own column goes under In
    progress. A blocked task shows in Needs you when it is there, otherwise under In progress as "blocked".
    Queued and Done start folded; each section shows 20 rows, then "Show all".
- A project filter on top of the column (All / one project) filters only the column, never the conversation.
- Data: one new read route returning these tasks for all projects in one answer, reloaded on the app stream's
  "projects" event, which is already grouped per second.
- Under 1000 px the right column becomes a second tab, "Work", beside "Chat".
- Requests from agents (commands, access, hooks, MCP servers) are decided with their existing buttons in the project.
  A row opens that place; the buttons are not duplicated here. [call]

## Part 2: the persona
Settings → Assistant gets a **Persona** group, also reached from the avatar on Kai's page:
- **Name** (1 to 40 characters, default Kai). Replaces "Kai" wherever the UI names him: button, page, menu, ⌘K, panel,
  placeholders. The history on tasks stays "(via Kai)" so it does not change meaning when the name does. [call]
- **Avatar**: an image, with the same upload, checks and re-encoding as a project's avatar. Default ✦.
- **Personality and instructions**: free text, up to 4000 characters: tone, language, what to put first, habits
  ("short, dry humor, always start with what is blocked"). An empty field = today's behavior.
- **Reset to Kai**, after a confirm.

Name and text live in app.json `assistant`; the image in the data folder, outside Kai's run folder.
The persona goes into the system prompt in its own marked block, before the rules, with the line that the rules win on
any conflict. The session hash covers the whole prompt, so saving a persona starts a fresh session at the next message,
with the existing recap. Limits are enforced by the server, not by the prompt: a persona cannot change the mode, the
tool list or what always asks.

## Part 3: the missing actions
All are change tools: one card per call, through the app's own routes, one schema whatever the mode.

| Tool | Does | Mixed mode | Undo |
|---|---|---|---|
| create_project | name, goal, context, category, folders, optional first agents (name, role, model, lead, folder) | always asks | removes the project only while it has no tasks, messages or runs; folders on disk stay |
| delete_project | deletes from HobStack; working folders stay | always asks, in every mode | none |
| message_agent | writes in an agent's chat as the user; `follow` true by default | direct | none |
| answer_question | answers an open question | asks | none |
| decide_task | accept, or send back with feedback, when the decision is the user's | asks | none |
| move_task | to another column, with the reason the route asks for | asks | none |
| comment_task | adds a comment | direct | none |
| stop_task / resume_task | as the task's buttons | direct | none |
| delete_task | archives the task | asks | restores it |

- Ask mode proposes all of them. Direct applies all except create_project and delete_project.
- create_project always asks because it can create folders on disk. Its card lists folders and agents. The project
  and its team are created together (store.CreateProjectWithTeam, as the setup wizard does): on any error nothing stays
  in HobStack. With no agents given, the team is one agent named Lead, as for a project made by hand. [call]
- A card without Undo says "Can't be undone" before Apply and after.
- delete_project shows the counts of agents and tasks, and is refused while the team works, as on the page.
- Text sent to an agent is shown in full on the card. The agent's chat and the task's history mark it "via Kai", as
  tasks created by Kai are marked today.
- Kai writes to the root lead unless the user names another agent, and never gives the same work both as a message and
  as a task. Large or unclear work goes to the lead as a message; a clear single task may be created directly.
- Kai answers an agent's question himself only when the conversation or the project's data holds the answer. Otherwise
  he asks the user. Requests for access, commands, hooks and MCP servers have no tool in any mode.
- New read tool get_task (summary, state, last activity, result, open questions) and get_agent_chat (the last 20
  messages), redacted and cut like the others, so he can report without guessing.

- **After Apply** [call]: today a decision on a card reaches Kai only with the user's next message. A change tool gets an
  optional `then` text: what Kai still has to do once the change is applied ("ask its lead to add the search box"). Apply
  on such a card starts a run with that text; Drop does not. It is the user's click, so it is outside the limits of
  woken runs. A proposed task or message also keeps its follow intent, and the follow starts at Apply. The answer of a
  tool that creates something names it (project, T-N, message), so Kai can use it at once.

## Part 4: following work
**What can be followed:** a task (with its sub-tasks), a message sent to an agent, or a whole project when the user asks
for it. Tools follow_work and stop_following; they change nothing in a project, so they need no card. A task Kai creates
is followed when the user asked to hear back; message_agent follows by default.

**From message to tasks:** the agent's reply is the first event. Tasks created by the run that answered the message are
added to the same follow by the server, so "tell me when it is ready" covers the work and not only the reply. Also [call]:
- a question the agent asks while it answers keeps the follow open, and the task made from its answer joins it;
- when the message is delivered inside a task that is already running, that task joins the follow;
- the link from message to run and tasks is saved, so it survives a restart.

**A stopped team** [call]: when Kai gives work to a project whose team is stopped, or follows work there, he says that it
waits and proposes Start team. That card always asks, in every mode, unless the user asked for the start: the user may
have stopped the team on purpose. The follow shows "waiting for Start team" and stays open.

**Events that wake Kai:**
- an agent replied to the message;
- a followed task is done, waits for the user's review, is blocked, or was archived;
- a followed task or its agent has a new item in Needs you, or a failed run;
- the project's team was paused, with the reason;
- for a whole project: work stopped (the same quiet period as "finished" notifications), or a new Needs you item.
Normal progress, sub-tasks finishing while the parent works, and agents reviewing each other do not wake him.

**How** [user]: by events, not by a periodic check. When something changes in a project, the server compares what Kai
follows there with its last seen state, without a model. News wait 20 seconds to gather,
then start one run whose turn lists them ("Since you last looked: …"). The events are saved before the run and marked
delivered after it, so a restart does not lose or repeat them. A user message goes first; events waiting then join its
turn. Work that changed while HobStack was closed is found at start by the same comparison.

**In a woken run** Kai reports in the conversation: what happened, the result, what he needs from the user. The mode
applies unchanged: in Direct he may accept or send back, in Ask and Mixed he proposes. open_page and draft_bug_report
are refused, because no page asked for them.

**What he may start by himself in a woken run** [user]: he may continue what the user asked
for, not begin something new. He can answer the lead, send work back or accept it, as the mode allows, and the reply
wakes him again, up to 5 exchanges per follow without a word from the user. Then he stops and reports. Creating or
deleting projects, changing settings and starting unrelated work are only proposed, in every mode. The server enforces
the count and this list. The direct effect of his own action (the task he just accepted is done) does not wake him.

**Ending:** a task follow ends when the task is done or archived; a message follow when the reply came and all its tasks
ended; a project follow only when the user stops it. New chat keeps the follows. Deleting a project ends its follows.

**Limits:** [call] at most one woken run a minute and 30 a day, counted over all follows. At the daily limit an event
row says so once; events still appear in the chat as plain rows, without a model. A run that cannot start (sign-in,
missing claude) keeps its events for the next run and shows the existing error, without retrying in a loop.
Settings → Assistant has **Follow work** (on by default); off = no woken runs, and follows are kept but paused.

**Telling the user:** the unread dot, plus one system notification per report when the user is not looking at Kai (page
or open panel). Clicking opens `#/kai`. A switch **Kai's reports** sits with the other notification switches. The
project's own notifications are unchanged.

## Data
Migrations take the next free numbers: `assistant_follows` (kind, project, task or agent message, status, last seen
state, dates), `assistant_follow_tasks` (tasks added to a follow) and `assistant_events` (follow, kind, text,
created, delivered). Follows and events are deleted with their project. Woken runs add to Kai's spend, never a project's.

## Constraints
- English in the app, prompts, code and docs; Kai answers in the user's language.
- One MCP schema per tool, minimal dependencies, vanilla JS, no Docker.
- The guide in internal/assistant/help, the route map, docs/themes.md (stable class names for the page) and the feature
  notes are updated with each part.
- UI checked with headless Chrome screenshots, in the top, side and rail layouts, wide and narrow.
- Tests use temporary data. A running HobStack is never restarted over working agents.

## Order and size
Large: four parts, each usable alone, each with its own plan: page, persona, actions, following. All on the branch
`worktree-kai-general`. The feature notes (docs/features) are still uncommitted on `main`; the branch takes them in once
the user commits them.

## Left to the builder
- Exact sizes, spacing and the empty states of the page.
- Internal names, the shape of the new read route, and how the watcher shares code with internal/notify.
- Wording of prompts, cards and help pages, as long as labels match the screen.
