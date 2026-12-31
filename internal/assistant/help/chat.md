# Chat with an agent
You talk to the root lead: give it goals, ask, steer. The other agents get their work from their lead, so they take no messages from you.
Ask the lead to **stop**, **resume** or **delete** a task ("stop T-4") and it does it at once, on anyone's task; a deleted one can be restored from Deleted, on the board.

Open it: the root lead's chip on the top bar; the panel on the right has **Chat** and **Details**, and its head is a
dropdown to switch to another root lead (when there are several). Pressing Enter on ⌘K with no match sends the text to the root lead.

In the **Assistant** layout (Settings → Appearance → Layout → How you work) a lead's chat is a page of its own
(`#/p/{project}/chat/{agent}`, the project's **Chat** section, or the lead's tab): the project's work is on the right (» **Minimize** turns it into a strip of icons with counts, on Raphael's page too; an icon lists its section in a popup at the left, « opens the column again), the
button with the agent's picture and name, in the middle above the messages, opens a menu (New chat, context, Change avatar…, the other root leads when
there are any, Manage team…), and all that waits for you there and belongs to no task (questions, approvals, hooks, new agents, MCP servers, work asked by a linked project) is the last thing in the conversation and is answered there. A text you did not send waits
with its agent until HobStack is reloaded.

**Watch live** on a task opens the working agent's **Activity**: its live output, only to read (**Write to <lead>** takes you to the lead).
To steer one agent's work, comment on its task.

## What you can do
- Write a message; Attach files, paste images or files. **Open T-N**, under the field while the agent has a task, opens it.
- Buttons under the last message are **quick answers**: what you could say next ("push the commits", "yes"). A press sends that text at once, as if you had
  typed it; what is in the field stays. They use the short messages you write most often, learned from your chats of the last 60 days, and go away once you answer.
  The assistant's chat has them too.
- **Reply** (on hover over an agent's message) answers that message: a bar above the field shows what you reply to (×
  or Esc drops it); your message shows the quote above it (click it to jump to the original) and the agent gets the quote
  with your text.
- `@` opens the project's code files: choosing one writes its path, and the agent reads the file.
- `/` as the first character lists the skills turned on in the project; choosing one makes the agent load it.
- The chat opens with its last 20 messages; scroll up and the older ones come by themselves.
- Scrolled up in a chat, the round ↓ button above the message field goes back to the last message (the assistant's chat has it too).
- **New chat** starts a fresh Claude session; earlier messages stay saved and come back with "Earlier messages".
- While the agent works, a block at the end of the chat says in words what it does now ("Reading Checkout.php", "Running the tests") and what it
  wrote last; **Details** shows the raw steps, **Stop** stops only this agent (the team keeps working).
- The CONTEXT chip shows how many tokens the agent's session carries; past the project's limit the agent saves its
  lessons to memory and starts a new session (project Settings → Team → Agent sessions).

## Asking a lead to let you know
Say it in the chat: "let me know when the Docker image is ready". When it happens (or fails) the lead sends a short message that
stays unread until you open its chat:
- on the desktop, the bubble next to Raphael's icon shows the lead's name and words for 5 to 10 seconds; a click opens that lead's chat (with several, "2 messages: Lead, Quill" opens the newest);
- in HobStack, the lead gets the surprised face and an "!" on its tab (a tab opens by itself when it has none), a line under **Needs you** on Raphael's page, and a
  message in the corner with **Show**;
- without the desktop icon (or with its bubble off) and with HobStack not in front, a normal system notification.
Nothing pops up while you are reading that chat. A lead also takes a time ("remind me at 17:00", "in 10 minutes"): its words come then, also in its chat.

## What chat can and cannot do
- A chat run is read-only: the agent can look, check and answer, but changes are made on a task. When you ask for a
  change, the agent starts a task (it appears in Queued) and works there.
- Short event rows (reports, approvals, send-backs) appear in chat; the full text is in the task's Conversation tab.
- A link written as `[name](address)` shows only its name (the address is in its tooltip).
- Paths in messages become links when the file exists; code files open in the code explorer. A file an agent attached
  (the project's files, a task's files: named by its name, e.g. handoff.md) opens with its app (Markdown in your editor);
  ⌘-click shows it in Finder. A right click has **Open** and **Open its folder**.
- The name of another HobStack project in a message (written exactly, e.g. Billing Service) is a link: click it to open
  that project. The project you are in is not linked. This also works in reports, descriptions and Raphael's answers.
- Questions an agent asks you are in Needs you, not in the chat (on the chat page also at the end of the conversation).

## Common problems
- "The team is paused: agents answer your messages but don't pick up tasks until you start it.": press Start team.
- "Link the agent to message it": the agent is detached; link it on the canvas in Settings → Team.
- The agent does not answer: look for a failed run note ("Cannot start <agent>: ...") and see Troubleshooting.
