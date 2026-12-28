# Assistant layout: work by talking to the leads

Status: waiting for the user's approval. Builds on 2026-12-27-hobstack-kai-general-assistant-design.md (Kai's page).

## Why
Kai's page showed a way of working where the conversation is the center and the board is not needed. The user wants it as a
layout of its own, chosen on the first start: the assistant, or the kanban board with the assistant always at hand. In the
assistant layout the tabs are people: each project's lead, with the project under the name, and one talks to a lead exactly
as one talks to Kai.

## Goals
- One choice, "Assistant" or "Board + assistant", on the first start and any time later in Settings.
- Assistant: Kai is the first tab, always there; the leads are the other tabs; a lead's page looks and works like Kai's.
- Board + assistant: HobStack as it is today, with the floating "Ask Kai" button (decided by the user: the button, no fixed column).

## Not goals
- No second chat: a lead's page is the agent chat that exists, with all it can do. Kai does not relay messages.
- Nothing is removed in either layout: board, Files, Memory, Hooks, Map, Brainstorm, Stats and Settings stay one click away.
- Themes do not choose the layout; it is the user's choice, beside the theme.
- No group chat, no pictures for agents, no lead tabs for projects on other machines (those tabs stay as they are).

## Approaches
1. **The project page gets a chat view (picked).** The same chat element moves from the side panel to the center. Keeps @ files,
   / skills, pictures, replies, questions, the live block. Cost: the project page learns one more view.
2. A new page like Kai's, with the lead's chat taken out of workspace.js. Cleaner files, but a risky move of the most used part.
3. Kai passes messages on. Cheapest, but one no longer talks to the lead directly, which is the point.

## The choice
- `app.json` `workLayout`: "assistant" | "board"; missing = not chosen, which behaves as "board". Read and written with
  /api/appearance, announced by the existing "appearance" event, so every open window follows at once. No periodic checks.
- First start: the intro's first step becomes "How do you want to work?", two cards with a small sketch, then the known steps.
  Skip = Board + assistant. After "Assistant" the intro ends on Kai's page.
- People who already use HobStack: nothing changes; one card on the Projects page says once that the layout exists ("Try it" / "No, thanks").
- Later: Settings → Appearance → Layout, first row.

## Tabs in the assistant layout
```
[✦ Kai] [Orion      ×] [Atlas         ×] [+]
        [Storefront  ] [Data Pipeline  ]
```
- Kai's tab is first and has no ×. A lead's tab: the project's mark, the lead's name, the project's name smaller under it, the
  working dot and the amber number as today.
- Leads only (agents that answer to the user). A project with two leads has a tab for each. Other agents stay in the chat's agent list.
- A tab appears when its lead is opened; at most 8, the oldest leaves, as today; the "Close tabs I haven't opened for" setting applies.
  On the first switch the open project tabs become their leads' tabs. Each layout keeps its own list.
- Any page of a project (board, Files, a task) marks the tab of the lead last talked to there. A project with no lead keeps a project tab.
- "+" opens a list with search over leads and projects, as wide as it needs, with "New project" last. ⌘1 is Kai, ⌘2..9 the leads.
- With the tabs on the side or as a rail (themes) the same entries show there; the rail shows only the marks, names in the tooltip.
- "Project tabs" turned off in Settings: Kai and the current lead only.

## A lead's page
Address `#/p/<project>/chat/<agent>`; a task opens over it with the existing `?task=<id>`, never leaving the page.
```
┌────────────────────────────────────┬──────────────────┐
│ Orion · Storefront   ready  New chat│ Needs you     2  │
│                    [your bubble]   │ In progress   1  │
│ [Orion's bubble]                   │ Review        3  │
│ [• • •]                            │ Queued        0  │
│ [Write to Orion…]        [Send]    │ Done         23  │
└────────────────────────────────────┴──────────────────┘
```
- Left: the agent chat with Kai's look: bubbles on both sides, dots while the lead writes. What it is doing now and Stop stay visible,
  because a lead can work for many minutes. The messages it writes on the way already show live.
- Right: Kai's work column, only for this project, so without the project list. It comes out of kai.js into a file both pages use.
- Row 2 keeps the project's sections, with "Chat" first; "Tasks" opens the board. Start / Stop team stays on row 1.
- On the board and the other sections the side panel with the chat works as today; on the chat page it is closed, since the chat is in the center.
- Narrow windows: Chat | Work, as on Kai's page.
- The "Ask Kai" button hides on Kai's page and on a lead's page (Kai has a tab there); elsewhere it stays.
- The page works in the board layout too, by its address; it only has no "Chat" section there.

## Where things open in the assistant layout
- HobStack opens on Kai's page. "Projects" in the menu still opens the list; a project there, in ⌘K or in "+" opens its lead's chat.
- Links to a task from the bell and the notifications: the task's window over its lead's chat. Everything else opens where it does today.
- No projects yet: Kai's page, whose empty state offers "New project" and says Kai can create one from chat.

## What can go wrong
- The lead of an open tab is removed, or gets a lead of its own: the tab moves to the project's current lead; none left = a project tab.
- An address with an agent that is gone: the project's lead; no lead = the board.
- Half-written text and picked files: stay when going between Chat and the board in one project, because it is the same chat element.
- Kai not available (no Claude): the tab stays and its page says so, as today; the leads' tabs do not depend on it.
- Inside another machine's frame the layout is always the board one (its tabs are hidden there).

## Checks
- Tested without a browser: which tab an address marks, the switch of the tab list, a lead that changed, max 8, ⌘ numbers, the first-start
  choice, the setting's API (allowed values, the event), the route.
- In Chrome, with screenshots: first start with both choices, an existing user, two leads, 390 px, tabs on the side and as a rail, a task
  over a lead's chat, sending with @, / and a picture from the centered chat, and the board layout unchanged.
- The assistant's guide (help pages, route map), CLAUDE.md and the onboarding texts are updated with it.
