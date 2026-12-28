# Assistant layout: implementation plan

> For agentic workers: REQUIRED SUB-SKILL: superpowers:executing-plans (the user chose inline, to the end). Steps use `- [ ]`.

**Goal:** a layout, chosen on the first start, where the tabs are Kai and the projects' leads and a lead's page works like Kai's.
**Architecture:** the choice is `workLayout` in app.json, carried by /api/appearance and its event. The project page gets a `chat` section that
takes the existing chat element out of the side panel. Kai's work column moves to its own file, used by both pages.
**Spec:** docs/superpowers/specs/2026-12-28-hobstack-assistant-layout-design.md
**Constraints:** English in the project; no new dependency; no polling; the board layout looks and works as before.

## Task 1: the choice on the server
- [ ] Test `TestWorkLayout` (web): GET has `workLayout` "", PUT "assistant" / "board" is kept and sends "appearance", another value = 400,
  a PUT without it keeps it.
- [ ] `appprefs.Prefs.WorkLayout`, `appearanceView.WorkLayout`, `putAppearance`.

## Task 2: the pure rules, `lead-logic.js` + `scripts/jstest/lead.test.mjs`
- [ ] `leadsOf(project)`, `leadFor(project, wanted)`, `leadTabId(pid, agent)`, `parseLeadTab(id)`.
- [ ] `leadTabs(ids, projects)`: project ids become their lead's tab, a lead that is gone the current one, none left = the project; no doubles.
- [ ] `leadAddress(hash, prev, {assistant, projects, last})` -> "" (stay) | the address to go to | null (needs the projects' list).
  `#/p/3` -> its lead's chat; `#/p/3/tasks/9` -> over the chat, except when coming from project 3's board; over the open chat in any layout.
- [ ] `plusChoices(projects, recent)`: the rows of "+"; `homeHash(assistant)`.

## Task 3: tabs, "+", opening
- [ ] `work-layout.js` (`assistantLayout()`, `layoutChosen()`, `setWorkLayout()`, `onWorkLayout(fn)`, `html[data-work]`), fed by theme.js; always board inside
  another machine's frame.
- [ ] project-tabs.js: own lists for the assistant layout, Kai first, ⌘1..9, max 8, age limit. `agent-picker.js` takes a button and a foot for "+".
- [ ] app.js: the first page waits for the layout only when it is not cached; `leadAddress` before each route.

## Task 4: a lead's page
- [ ] kai-work.js out of kai.js (Kai's page unchanged); one project = no project names and no picker.
- [ ] workspace.js: section `chat` (`#/p/<id>/chat/<agent>`), the chat element moved there and back, the draft kept per agent, no side panel there.
- [ ] The lead's open chat questions and access requests above the field, so everything it asks in chat is answered there.
- [ ] Needs you links with no task go to the board (`#/p/<id>/tasks`), never back to the chat.

## Task 5: choosing
- [ ] First step of the intro, the one-time card on Projects, the row in Settings → Appearance → Layout.

## Task 6: guide, docs, checks
- [ ] routes.json, help pages, docs/themes.md, CLAUDE.md; all suites; Chrome with screenshots; one fresh review of the branch part; fixes; restart of the user's copy.

## Review focus
- A project created a moment ago is not in the cached list; the lead is deleted while its tab is open; two windows with different tabs.
- Back / Forward through redirected addresses; a refresh on `?task=`; text typed for one lead never lands in another's field.
