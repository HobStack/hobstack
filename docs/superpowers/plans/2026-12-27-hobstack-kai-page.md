# Kai's page Implementation Plan (part 1 of 4)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** the page `#/kai`: the conversation in the center, the work of every project on the right.

**Architecture:** there is one chat; its elements move between the floating panel and the page, so a draft and the cards
are never lost. One new read route gives the tasks of every project.

**Tech Stack:** Go (stdlib), vanilla JS modules, `node --test`.

**Spec:** docs/superpowers/specs/2026-12-27-hobstack-kai-general-assistant-design.md

## Global Constraints
- English in the app, code and commits. No new dependencies. Tests before code.
- Only on `worktree-kai-general`, one local commit per task, no push. The running HobStack is never touched.
- Not here: persona, new actions, the Following section (parts 2, 3, 4).

## Review Focus
- A draft typed in the panel is still there on the page, and back (Task 3).
- An answer that arrives while the page changes shows once (Task 3).
- No projects, no tasks, or the work route failing: a clear text, and the chat keeps working (Task 4).
- Hundreds of tasks and very long titles do not break the page (Tasks 2, 4).
- Kai unavailable: the page says so and the work column still works (Task 4).

### Task 1: the work of every project
Files: `internal/web/api_work.go`, `internal/web/server.go`; test `internal/web/work_test.go`.
Produces: `GET /api/work` -> `{projects: [{id, name, avatar}], tasks: [{id, projectId, ref, title, status, group, stage, agentName, updatedAt}]}`.
- [ ] Failing test: two projects, the groups, archived and old done tasks left out, empty lists are `[]`.
- [ ] `group` is `in_progress`, `review`, `queued` or `done`; own columns and `blocked` are `in_progress`; `done` = last 7 days.
- [ ] Newest change first; no descriptions or results. Commit.

### Task 2: the logic of the column
Files: `internal/web/static/js/kai-logic.js`; test `scripts/jstest/kai.test.mjs`.
Produces: `workSections(work, needs, projectId)`, `visibleRows(section, showAll)`.
- [ ] Failing tests: Needs you, In progress, Review, Queued, Done with totals; a blocked task already in Needs you is not
  repeated; 20 rows then all; Queued and Done start folded; Needs you rows are links from `needRows`. Implement, commit.

### Task 3: one chat, two places
Files: `internal/web/static/js/assistant.js`, `app.css`.
Produces: `attachChat(host, {tools}) -> detach()`.
- [ ] List, working, modes, composer, mode chip and context ring move together. On `#/kai` the button and panel hide; on
  leaving they come back as they were. ⌘K sends into the page; messages seen there are not unread. Commit.

### Task 4: the page and the navigation
Files: `internal/web/static/js/kai.js`, `app.js`, `ui.js`, `menu-logic.js`, `assistant-logic.js`, `needs-bell.js`, `app.css`.
- [ ] `kaiView(root)`: header, chat, work column with a project filter; tabs Chat / Work under 1000 px.
- [ ] Route, title, page context; Kai first in every menu.
- [ ] Reload on "projects" and resync; filter, folds and scroll stay. "N more on other machines" opens the bell.
- [ ] Stable classes `.kai-page`, `.kai-chat`, `.kai-work`. Commit.

### Task 5: guide and final check
- [ ] `help/assistant.md`, `help/routes.json`, `docs/themes.md`; every test, vet, race build, cross builds.
- [ ] Headless Chrome pictures: top, side, rail; 1440, 1000, 390 px; a light theme. Whole-branch review, fixes.
