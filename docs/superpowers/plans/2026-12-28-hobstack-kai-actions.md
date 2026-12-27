# Kai's Missing Actions Implementation Plan (part 3 of 4)

**Goal:** Kai creates and deletes projects, writes to agents, answers their questions and acts on tasks, as the user's buttons do.

**Spec:** `docs/superpowers/specs/2026-12-27-hobstack-kai-general-assistant-design.md` (part 3). Following work is part 4.

**Architecture:** each action is a change tool of `internal/assistant` (one batch card: Apply / Drop / Undo), planned in
`changes_work.go` and applied through the app's own routes (`web.InternalDo`), so every check of the pages holds.

- [x] Read tools `get_task`, `get_agent_chat` (`tools_work.go`), redacted and cut; `get_project` gives the questions' ids.
- [x] Task and agent actions; `NoUndo` on the card ("Can't be undone"), `Change.Full` = the whole text sent is shown.
- [x] A decision, move or delete keeps the task's state it was proposed on (`taskState`) and is refused when it changed.
- [x] Migration 071: `messages.via`, `assistant_batches.then_text`. The history's "You ..." steps get "(via Kai)" (`web.markVia`).
- [x] `create_project` (with its team, Undo while unused: `store.ProjectUsed`) and `delete_project`; both always ask.
- [x] `then` on every change tool: the user's Apply starts a run that goes on with it (`Manager.goOn`); Drop does not.
- [x] Prompt, guide, cards, the chat's "You (via Kai)".
- [x] Whole-branch checks, browser check on an isolated copy, one fresh review, fixes.
