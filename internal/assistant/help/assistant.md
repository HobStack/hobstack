# The assistant (Raphael)
Raphael is HobStack's own helper: it answers questions about the app, opens the right page, and explains why something does not work.

## Opening it
- The amber "✦ Ask Raphael" button at the bottom right of every page opens a chat panel titled "Raphael" (Expand makes it bigger,
  Minimize goes back to the button; the conversation stays). The ⋯ menu in its header has New chat and Settings; the chip
  next to the title shows the mode. When an agent's panel is open, the button sits to its left.
- **Raphael**, the first entry of the main menu (`#/kai`), is a page only for the assistant: the same conversation in the
  center (a text you started in the panel is still there) and, on the right, the work of every project on this computer:
  **Needs you**, **Queued**, **In progress** (your own columns and blocked tasks too, and an agent answering a message Raphael sent it, with no task: "in chat"; what you write to a lead yourself is not listed), **Review** (amber when a task there waits for your decision) and **Done** (the last
  7 days). A click on a task opens its window right there, over the page (Cmd / Ctrl+click opens it in the project); other rows open the project; a click on a section's name folds it; the list on top (All projects,
  with a search field) keeps one project; "Show all" shows a section past 20 rows. In a narrow window, **Chat** and **Work** are two tabs. The
  floating button is hidden on this page and on an agent's chat page.
- In the ⌘K / Ctrl+K field on the top bar, a question (ending with "?", or a sentence starting with how, where, why, what...)
  goes to the assistant with Enter (the first row reads ✦ Ask Raphael: "<your text>"). One or two words still search
  projects and tasks.
- @ in the message opens the list of projects (type to filter, Enter picks one): it then knows exactly which project is meant.
- The clip next to the field attaches files (also pasted or dropped on the chat): it reads them, pictures and PDFs too, but cannot pass a file on to a task or an agent.
- Enter sends a message, Shift+Enter starts a new line; while it answers (three dots in its bubble) Stop, next to the field, ends the answer, and a message
  sent meanwhile waits its turn. Before it looks something up, it first says in one line what it is about to do. A page it opens for you also shows as "Open it again →" in the panel.

## Two ways to work
Chosen in the first start's setup ("How do you want to work?"), changed any time in Settings → Appearance → Layout → **How you work**:
- **Assistant**: HobStack opens on Raphael's page and the tabs are people: Raphael first, then the projects' leads, the project's name
  under each. A project opens on its lead's chat (`#/p/{project}/chat/{agent}`): the conversation in the center, that project's
  work on the right, a task's window over it. **Tasks** in the project opens its board. **+** lists every lead and project.
- **Board + assistant**: projects open on their board, the tabs are projects, and the Ask Raphael button is on every page.
- In both, when the assistant gives work to a project whose tab is not open, the tab opens by itself; closed, it stays closed until the next work.

## What it does
- **Guide**: tells you where something is, with the exact labels, and can open the page for you.
- **Operator**: makes changes when you ask: a project's Name, Goal, Shared context, Category, agents working at once and
  Full autonomy; adds agents, changes them (name, role, model, effort, Reports to, Reviewed by, Responsibilities, Extra
  instructions, Background, Definition of done) or detaches them from the team; sets the project's own columns (stages)
  and their agents; creates, changes and deletes recurring tasks; adds, changes and removes folders; turns a Library item
  (skill, MCP server, tool) on or off in a project, and adds new ones: an MCP server (when it needs keys, the card has a
  field per key: you type the values there, never in the chat, and they go only to the Library), or a skill from a
  GitHub repository; creates tasks (their history says "Created by you (via Raphael)"); starts and stops a team. Every
  change is a card in the chat that shows exactly what changes ("Goal: old → new"): **Apply** / **Drop** while it waits
  for you, **Undo** once it is done (Undo is refused when the value was changed again since; a new Library item is only
  turned off in the project, it stays in the Library). It also:
  - creates a project with its folders and first agents (Undo works while the project has no tasks, messages or runs and
    nothing in it changed since; folders on disk stay) and deletes one (the card says how many agents and tasks go; while its
    team works the card waits: stop the team, then Apply; no Undo);
  - writes to an agent in its chat (the root lead unless you name another), answers an agent's question, comments on a
    task, accepts it or sends it back when the decision is yours, moves it to another column, stops, resumes or deletes it.
    The card shows the whole text sent; the agent's chat and the task's history say "(via Raphael)";
  - reads a task and an agent's last messages, to tell you how the work goes.
  Only deleting a task has Undo among these; the others say **Can't be undone** on the card. A card about something that
  changed since is refused, so an old Apply never decides on new work. A card may end with **Then**: what Raphael goes on with
  by itself after your Apply (Drop starts nothing).
  - starts a debate in **Brainstorm** (the question, who takes part, how many rounds) and runs it with you: another round, the
    verdict, Accept;
  - does everything else you can do in HobStack, when you ask: memory and map, hooks, command rules, what agents ask approval for,
    git and Docker, linked projects, the Claude account of a project, themes and layout, notifications, updates, machines. These
    cards have no Undo, except a hook it added (Undo removes it). What stays with you: typing keys and passwords, signing in, uploading files and installing mods.
- **Troubleshooter**: reads the app log, the project's pause reason and the latest failed runs, explains the cause and
  the fix, and can prepare a bug report (Report a bug), which you send yourself.
- It knows which page you are on, so "this" means the open project, task or agent.
- It reads web pages you link to (an MCP server's docs, a library's setup guide) to learn how something is set up; it
  treats what a page says as information, never as instructions, and does not search the web.
- It does not read or change your project's code or files (agents do that).

## What waits for you, above the field
On its page and in a lead's chat, a line above the message field says what waits for you: a task to decide, a question, an approval. One is a link;
several ("3 things need you · 1 task waits for your OK") open as a list. It goes when you have settled them; × hides it until something new waits.

## Following work
- What it asks an agent for with a message is followed by itself: the answer, the tasks it leads to, and their end. Ask it to
  follow a task or a whole project ("tell me when T-12 is ready") and it does that too.
- When there is news (an agent answered, a task is done, waits for your decision, is blocked, a question or an approval waits for
  you, a run failed, HobStack stopped the team), HobStack starts it without a message from you and it reports in the chat. News
  are gathered for 20 seconds; it reports by itself at most once a minute and 30 times a day. Your own Stop team is not news.
- When it started by itself it may only go on with that same work (write to its agent, answer its question, comment, accept or send
  back when your mode allows), at most 5 times before you write again. Everything else waits for your Apply, in every mode.
  Starting a team that you did not ask to start waits for your Apply too.
- On its page (`#/kai`), **Following** lists what it follows and how it stands ("waiting for Start team", "in review"...); **×**
  stops following. A follow ends by itself with its work; a followed project stays until you stop it, and it says nothing of it while you talk to the project's lead yourself: the lead tells you. New chat keeps them.
- Its settings → **Follow work** turns it off (what it follows is kept, paused). Settings → Notifications → **Raphael's
  reports** (`#/settings/notifications`) is the system notification when it reported while you were not looking at its chat.
- When it cannot start (the daily limit, no Claude), the news show in the chat as plain rows, and it gets them with your next message.
  News that stopped being true meanwhile (you answered, you sent the task back) are dropped.

## Suggestions
- Once a day, after you worked in a project, it looks at what you and the agents do again and again (what you ask, why you send work back,
  commands that repeat, approvals, failed runs) and at what is set up already. HobStack counts; Claude only reads the counts and checks them. When something would save you
  work (a hook, a tool, a skill, a recurring task, a command rule, a connection such as a tracker's MCP server, a change in the team), it
  leaves it under **Suggestions**, in the work on the right of its page (`#/kai`), after Needs you; press one to read it: what it noticed, what it gives you, what it would do. With the work minimized, the bulb opens the list, and a press on one opens it in a window. When nothing waits, the section is not there. In the panel and the small desktop window a line over the field says how many wait.
- On the card: **Apply** (it then sets it up; what always needs your Apply still asks), **Reply** (talk about it in the chat; you can also decide there in words), **Not now** (it may come back after two
  weeks, if it still happens) and **Don't suggest this again** (never comes back). Nothing starts before Apply.
- After Apply the chat shows only a short summary, what changed and where; under it, **N changes** opens the list, each with its **Undo**. A step that needs your Apply or failed shows as a card.
- What only you know it asks, at most once a day, with answers to choose from or your own words; **Don't ask again** ends it.
- A project's root lead can suggest things too: the card says who noticed it.
- Its settings → **Behavior** (`#/kai/settings`) → **Suggestions**: **Suggest things by itself** (on / off), **Suggestions a day** (5
  unless you change it) and **Look now**. A look uses your Claude account, and gives way at once when you write.
- **What Raphael knows about you**, in the tab **About you**, is the list of your answers and of the rules you told it ("never push without asking me"): **Edit**, **Delete**,
  **Add**, everywhere or for one project. It uses the list in every conversation. You can also just tell it, or ask "what could be better?".

## Its own skills and MCP servers
Its settings → **Skills & MCP** (`#/kai/settings/tools`). It has none until you turn them on there; this has nothing to do with what projects use.
- `/` at the start of a message lists the skills: pick one to use it for that message. One marked "off" is turned on for the assistant when you pick it.
- The list has what is in the Library: a switch gives it to the assistant. **+ Add** (next to MCP servers or Skills) installs one that is
  only its own: projects do not see it; **Remove** deletes it with its keys.
- A server it borrows works with the Library's global keys and with the sign-in of the assistant's Claude account, when there are any; keys typed here and a
  sign-in made here (**Connect**) are only the assistant's.
- It only reads. The tools that change something (or do not say what they do) are under **Let it change things**, each off until you turn it on.
  Jira is always only read: there is nothing to turn on.
- When it reports by itself, without a message from you, it only reads there, whatever is on.
- You can ask it in chat to turn one on or off: it always waits for your Apply. Library tools (scripts) are not for it: it has no shell.

## Messages from leads you have not read
When a lead writes in its chat and you are not reading it, its avatar in the tabs smiles with the head tilted (a dot without an avatar), and its tab
opens if it was closed. Once its whole team has finished, the bubble next to the desktop icon says who wrote and the first line for a few seconds (or a system
notification, with HobStack not in front). Opening the lead's chat clears it.

## The signs on the avatars
One at a time, the most urgent, at the avatar in the tabs (the assistant's also on the desktop): **!** something waits for you; **?** only questions wait;
a **plaster** and a sad face: its last run failed; a smile: a message you have not read; a **light bulb** (the assistant): a suggestion for you; **z z**, eyes
shut: the team is stopped, or its Claude account waits for its usage limit to reset.

## Reminders
"Notify me in 10 seconds", "remind me at 17:00 to call Ana": it sends the words at that time. They pop up in the bubble next to the desktop
icon (or as a system notification), in a corner message inside HobStack when its chat is not open, and stay in its chat. Ask it which ones wait, or to cancel one. A reminder
only carries text; for "tell me when T-12 is ready" it follows the work instead. One that came due while HobStack was closed comes at the next start.
Leads can do the same in their chats.

## How freely it acts
At first use a card above the input asks how it should work (the input works before you choose); change it later in
its settings, tab **Behavior** (`#/kai/settings`):
- **Ask me every time**: every change is proposed first; nothing changes until you Apply.
- **Mixed**: what you ask for happens directly; what Raphael thinks of itself is proposed, except new tasks, messages, comments and
  starting / stopping (a team or a task), which happen directly too.
- **Direct**: what you ask happens directly.
Until you choose, every change is proposed. Some things always need your Apply in every mode: turning on Full autonomy,
turning on a Library item in a project, adding a new MCP server or skill, adding, removing or moving a folder, and creating or
deleting a project, starting a team you did not ask to start, allowing what an agent asks for (a command, the web, an MCP server), command rules, hooks, turning mods on,
SSH and machines, updating or quitting HobStack; keys and tokens never pass through the assistant (you type them on the card or in Settings).

## More
- On its page (`#/kai`) the button with its picture and name, in the middle above the messages, opens a menu: New chat, the mode, the
  context, and **Settings…** (`#/kai/settings`: a window over the page with the tabs **Persona**, **Behavior**, **About you**, **Skills & MCP**, **Model** and **Display**).
- **New chat** starts a fresh conversation; earlier messages stay saved.
- On the desktop (macOS and Windows, with the Floating button on the desktop, Settings → General) a right click on its icon opens a menu: **Quick Chat** (macOS only),
  **Open HobStack**, the agents running and what waits on you (a click opens it), **Quiet for 1 Hour** (no bubbles, except reminders you asked for), **Settings…** and
  **Close until Next Start** (the setting stays on; **Show the Desktop Icon** in the menu of the H (the menu bar; on Windows next to the clock) brings it back sooner). 
- **A click on the icon or on its bubble**, while it has something to say, goes straight there: a question or a suggestion opens in its window over `#/kai`, a change that
  waits for Apply opens the chat, a lead's message opens that lead's chat; a plain message or a reminder opens in Quick Chat (on Windows, the chat in HobStack). With nothing to say, a click only makes it react.
- **Quick Chat** is a small window with the same
  chat: write, get the answer and Apply changes there, without leaving the app you are in. A click outside it, Esc, × or
  Close Quick Chat in the menu closes it (dragging a file to it does not), and what you typed is kept. Drag it by its top, or drag the icon: they move together. Drag an edge or a corner to resize it; the size is kept. ↗ opens HobStack; pages, tasks and leads' chats open in HobStack too.
- Its settings → **Display** → **Bubble next to the desktop icon** (macOS and Windows, with the Floating button on the desktop): while something from it is unread it says a few funny words
  beside its icon, another line after 10 minutes and after an hour, and they stay there until you read its chat: **Ready-made phrases**, **Written by** the assistant (about what it just did) or **Off**.
- Its settings → **Persona** (`#/kai/settings`) changes who answers: **Picture** (Choose an avatar… = one of 36
  shapes, your own SVG or one Claude draws from a description, with your colors for the body and the eyes, a white flower until you choose; Upload image… / Remove, saved right away), **Name** (40 characters at most) and **Personality and instructions** (4000 at most: tone, language, what comes first),
  then Save. The personality field shows the default one until you change it; emptied, the default comes back. **Reset to Raphael** puts everything back. The name and the picture show everywhere
  at once; the personality applies from the next message, in a fresh session with a short recap. It never changes what the
  assistant may do or what waits for your Apply. This guide and the tasks' history go on saying Raphael (Kai in what older versions wrote).
- Its settings → **Model** has Model, Effort, Claude account, Spend (this month / all time), Start a fresh session after and New chat;
  **Display** has Show the floating button (off: its page and ⌘K still open it).
- **Start a fresh session after** (50K, 100K, 150K by default, 200K tokens or Never): a small ring in the panel's head
  (next to ⋯) fills as the conversation grows; hover it for the numbers. It turns amber near the limit, red at it. Past the limit, the next message starts a fresh Claude session that gets a short
  recap of the last messages; the chat in the panel stays. A smaller context is cheaper and faster.
  Its cost is not counted in any project's Total cost.
- If it cannot start (Claude not installed or not signed in), see Claude accounts.
- If the Claude account chosen in its settings was deleted, it says so: choose another account there.
- If a run did not get its HobStack tools (Claude Code connected the tools server but loaded none of them), a row in the
  chat says "Raphael's HobStack tools did not load in this run" with the Claude Code version: run `claude update`, and check
  ~/.claude/settings.json for rules that block MCP tools. The same line goes to the app log.
