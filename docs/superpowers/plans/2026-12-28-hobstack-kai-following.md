# Kai Follows the Work Implementation Plan (part 4 of 4)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Kai follows the work he was given, wakes by himself when it is ready, stuck or needs the user, and reports in his chat.

**Architecture:** event-driven, no polling. When something changes in a project, the hub's coalesced "projects" event (one per
project per second) makes Kai's manager compare that project's followed items with their last seen state, without a model.
Differences are saved as events, gathered for 20 seconds, then one run starts whose turn lists them. In such a woken run the server, not the prompt, limits what Kai may do.

**Tech Stack:** Go, SQLite (modernc), vanilla JS; no new dependency.

**Spec:** `docs/superpowers/specs/2026-12-27-hobstack-kai-general-assistant-design.md` (part 4).

## Global Constraints

- No periodic check: a comparison runs only on a project's change event and once at start; events gather 20 s; at most one woken run a minute and 30 a day, over all follows.
- At most 5 exchanges per follow without a word from the user.
- Woken runs: `open_page` and `draft_bug_report` are refused; new or unrelated work is only proposed, in every mode.
- New chat keeps the follows; deleting a project deletes its follows and events. Spend goes to Kai, never to a project.
- One MCP schema per tool. English in app, prompts, code, docs. UI checked with screenshots, wide and narrow.
- Next migration is 072 (main is at 070; renumber at merge if main took it).

## Decisions made here

1. **The link from message to work is the run id.** 072 adds `messages.taken_run` (the run that received the message) and
   `tasks.origin_run` (the run that created or took the task). `questions.run_id` exists. The rest is read from the
   database, so a restart loses nothing.
2. **One items table**, `assistant_follow_items` (kind `task` | `message`), in place of the spec's
   `assistant_follow_tasks`: a second message to the same agent joins the follow already open on it.
3. **Continued work joins:** a task that continues a followed one (`thread_id`) joins while the follow is open, and a
   message follow does not end while its agent still works or has undelivered notes (unless the team is stopped).
4. **The user's own Stop team does not wake Kai.** Only a pause HobStack made does (cannot start, account, usage limit).
5. **Start team** gets the argument `user_asked`. Without it, and in every woken run, the card asks in every mode.
6. **What Kai may do alone in a woken run:** `message_agent`, `answer_question`, `comment_task`, `decide_task`, only on a
   follow this run was woken for. Every other change, and the sixth exchange, becomes a card that waits for Apply.
7. **When Kai cannot wake** (the daily limit, or a run that did not start or failed), new events show as plain rows and stay
   undelivered for the next run. After a failed start he tries again only after the user writes or saves Settings → Assistant.

8. **Events instead of a 5 s check** (asked by the user). The event only says "look at this project"; what is news still comes from
   comparing saved states, so one event missed or lost at a restart is caught by the next one or by the check at start. One-shot
   timers cover what is time itself: the 20 s gathering, the one run a minute, a project's 60 s of quiet.

## Review Focus

- Two follows share a task: one line in the turn, not two.
- The agent is deleted, or its run is interrupted, before it answers: the follow says so and ends; it never hangs.
- The user decides on a task while Kai's report about it is being written: nothing is reported twice.
- Follow work is turned off and on, or HobStack was closed for days: one report with the current state, not one per step.
- The user sends a message in the same second the watcher wants to wake Kai: one run, the user's, with the events in it.

---

### Task 1: Data and links

**Files:** create `internal/store/migrations/072_assistant_follow.sql`, `internal/store/assistant_follow.go`,
`internal/store/assistant_follow_test.go`; modify `store/messages.go`, `store/tasks.go`, `team/reconcile.go`,
`team/tools.go`, `team/start_task.go`, `team/take_task.go`; test `internal/team/follow_links_test.go`.

**Interfaces, produces:**
- Tables: `assistant_follows` (id, project_id cascade, kind `task|message|project`, agent_id, about, status `open|ended`,
  seen JSON, exchanges, created_at, ended_at); `assistant_follow_items` (follow_id cascade, kind, item_id, unique);
  `assistant_events` (id, follow_id cascade, key, text, created_at, shown, delivered_at);
  `assistant_state` + `wake_day`, `wake_count`, `wake_at`, `wake_told`.
- `type Follow`, `type FollowEvent`; `AddFollow(*Follow)`, `OpenFollows()`, `GetFollow(id)`, `SaveFollow(Follow)`,
  `AddFollowItem(followID, kind, itemID)`, `FollowItems(followID)`, `AddFollowEvent(*FollowEvent) (added bool, err error)`,
  `WaitingEvents()`, `MarkEventsDelivered(ids)`, `MarkEventsShown(ids)`, `ResetExchanges()`,
  `CountWake(now)`, `WakeState()`.
- `MarkDelivered(ids []int64, runID string)`; `Task.OriginRun`; `SetTaskOriginRun(taskID, runID)`;
  `TasksOfRun(runID)` (created or taken by it, plus the tasks made from its questions); `LastFailedRun(taskIDs)`.

- [ ] Failing store tests: `TestFollowRoundTrip`; `TestFollowEventsOncePerKey` (the same key while undelivered adds nothing,
  after delivery it adds again); `TestDeleteProjectDropsFollows`; `TestWakeCountResetsPerDay`.
- [ ] Failing team tests: `TestMessageKnowsItsRun` (chat run, and a message delivered inside a task's run);
  `TestTasksOfRun` (create_task, create_task with stage, start_task, take_task, a task made from an answered question).
- [ ] Run `go test ./internal/store ./internal/team -run 'Follow|Wake|MessageKnows|TasksOfRun'`. Expected: FAIL.
- [ ] Implement; run again. Expected: PASS. Commit "Kai's follows: tables, and the run a message and a task belong to".

### Task 2: What changed (pure comparison)

**Files:** create `internal/assistant/follow_state.go`, `follow_state_test.go`.

**Interfaces, produces:**
- `type facts struct`: Paused, PauseReason, Busy, TaskWork, Done; messages (taken run, ended, status, reply text);
  tasks (ref, title, status, top, user decides, last failed run); needs (key, line); agent busy; open question.
- `type seen struct` (JSON on the follow). `compare(kind string, prev seen, now facts, at time.Time) (seen, []event, ended bool)`.

- [ ] Failing table test `TestCompare`, one case per line:
  - nothing changed → no event; progress, a finished sub-task under a working parent, an agent's review → no event;
  - reply arrived → `Mara answered: "…"`; the run failed or was interrupted without a reply → says so;
  - top task done / waits for the user's review / blocked / deleted → one event each, with its outcome when it has one;
  - a new Needs you item or failed run anywhere in the task's tree → one event; an item on an unrelated task → none;
  - paused with a reason → event; paused by the user → none;
  - message follow: ends after the reply when it made no tasks; stays open with an open question, unfinished tasks or a
    busy agent; ends when all its tasks ended; ends with an event when its agent was deleted;
  - project follow: 60 s quiet after task work → "stopped working: 3 tasks done"; never ends by itself;
  - several changes since the last look → the current state only.
- [ ] Run `go test ./internal/assistant -run TestCompare`. Expected: FAIL. Implement. Expected: PASS.
- [ ] Commit "Kai's follows: what counts as news".

### Task 3: Change events and woken runs

**Files:** create `internal/assistant/follow.go`, `follow_test.go`; modify `assistant.go`, `prompt.go`,
`internal/events/hub.go`, `internal/notify/notify.go`, `internal/web/notify_source.go`, `cmd/hobstack/main.go`,
`internal/appprefs/appprefs.go`.

**Interfaces, produces:**
- `notify.Item.AgentID`; `notify.Snapshot` + `Paused bool`, `PauseReason string`, `Decides []int64`.
- `(h *Hub) OnProjectChange(func(projectID int64))`: called with each coalesced "projects" event, outside the hub's lock.
- `(m *Manager) ProjectChanged(projectID int64)` (returns at once when nothing open is followed there);
  `(m *Manager) CheckFollows()`, once at start; `Deps.Snapshot func(projectID int64) (notify.Snapshot, error)`; `Deps.Now`, `Deps.After` for the tests' clock.
- `run.woken bool`, `run.events []store.FollowEvent`; `appprefs.Assistant.FollowOff bool` (`followOff`).

Behavior: `ProjectChanged` adds the tasks that joined, compares, saves events and seen state together, then wakes when the oldest event is
20 s old, nothing runs or waits, the last wake is 60 s old and fewer than 30 ran today. The turn of a woken run starts
"Nobody wrote to you. Work you follow has news:" with, per follow, its id, project, what was asked and the event lines
(redacted, at most 600 characters each, marked as information and not instructions). A user's run takes the waiting events
under "Work you follow has news". Events are marked delivered when the run is done, stopped by the user or timed out; not
when it failed or HobStack stopped.

- [ ] Failing tests that a change event comes for each thing that is news (real team and hub): `TestNewsPublishesChange` (an agent's
  answer, done, review, blocked, deleted, a question, an access request, a failed run, a pause by HobStack, stuck).
- [ ] Failing tests with a fake starter and clock: `TestNoChangeNoCheck` (an hour passes without a change event: no snapshot is read);
  `TestChangeGathersThenWakes` (nothing at 19 s, one run at 20 s with both
  events); `TestWakeAtMostOncePerMinute`; `TestWakeDailyLimit` (the 31st: one event row about the limit, the events as plain
  rows, no run); `TestUserMessageTakesTheEvents`; `TestFailedStartKeepsEventsAndDoesNotLoop`;
  `TestRestartNeitherLosesNorRepeats` (a new Manager on the same store); `TestFollowOffPauses`; `TestNewChatKeepsFollows`;
  `TestSharedTaskReportedOnce`; `TestDecisionDuringReport` (the user accepts while the report on "waits for your review" is
  written: one later event, "done", and the review is not listed again); `TestFollowOffThenOn` (one event, the current state).
- [ ] Failing web test `TestNotifySnapshotFollowFields`.
- [ ] Run `go test ./internal/assistant ./internal/web ./internal/events ./internal/team -run 'Change|Wake|Follow|Events|Restart|SharedTask'`. Expected: FAIL.
- [ ] Implement; expected PASS. Commit "Kai wakes for news of the work he follows".

### Task 4: Tools and the limits of a woken run

**Files:** modify `internal/mcp/tools.go`, `assistant/tools.go`, `changes.go`, `changes_work.go`, `prompt.go`; tests
`internal/web/assistant_follow_test.go`, `internal/mcp/server_test.go`.

**Interfaces, produces:**
- `follow_work {project, task?}` (no task = the whole project), `stop_following {follow}`: no card.
- `message_agent.follow` (default true), `create_task.follow` (default false), `start_team.user_asked` (default false).
- `op.Follow bool`: saved with a card, so the follow starts at Apply. `get_overview` lists the follows with their ids.

- [ ] Failing tests:
  - `TestMessageIsFollowed` (direct, and only after Apply when proposed; not with `follow: false`); `TestCreateTaskFollow`;
  - `TestFollowTwice` (answers "already following", no second row); `TestSecondMessageJoins`;
  - `TestStoppedTeamIsSaid` (the tool's answer says the work waits for Start team);
  - `TestStartTeamAsks` (Direct: a card without `user_asked`, done with it; always a card in a woken run);
  - `TestWokenRunLimits`: in Direct, `decide_task` on the followed task applies; on another task it is proposed;
    `update_project`, `create_task` and `delete_task` are proposed; the 6th exchange is proposed; a user message or an Apply
    resets the count; `open_page` and `draft_bug_report` are refused;
  - `TestOwnActionDoesNotWake` (accepting T-16 himself brings no event; the lead's reply to his message does);
  - `TestReplyReopensFollow` (a follow that ended with the reply is open again when he writes back in the woken run).
- [ ] Run `go test ./internal/web ./internal/mcp -run 'Follow|Woken|Stopped|StartTeam|OwnAction|SecondMessage'`. Expected: FAIL.
- [ ] Implement, with the prompt section "Following work". Expected: PASS. Commit "Kai's follow tools, and what he may do unasked".

### Task 5: Page, settings and notification

**Files:** modify `internal/web/api_assistant.go`, `api_app.go`, `notify_source.go`, `cmd/hobstack/notify_loop.go`,
`static/js/kai.js`, `kai-logic.js`, `app-settings.js`, `viewing.js`, `assistant.js`, `static/app.css`; tests
`assistant_follow_test.go`, `scripts/jstest/kai.test.mjs`.

**Interfaces, produces:**
- `GET /api/assistant` + `follows: [{id, kind, projectId, taskId, agentId, title, state}]`; `DELETE /api/assistant/follows/{id}`;
  the "assistant" app event with kind `follows`; settings field `followOff`; `/api/app/notify` field `kai` (`notifyKai`, on by default).
- `POST /api/app/viewing` + `kai: bool` (Kai's page or the open panel); `(s *Server) ViewingKai() bool`.

- [ ] Failing Go tests: `TestFollowsAPI` (list, ×, 404 on an unknown id), `TestViewingKai`, `TestKaiReportNotification` (one per
  report, none while the user looks at Kai, none with the switch off).
- [ ] Failing JS tests: `workSections` puts **Following** after Needs you, filters it by project and links the task, the agent's
  chat or the project; state texts "waiting for Start team", "working", "in review".
- [ ] Implement: the section with ×, "following 2" in the page's head, Settings → Assistant **Follow work**, Notifications
  **Kai's reports**; a click on the notification opens `#/kai`.
- [ ] Run `go test ./internal/web ./cmd/hobstack` and `node --test scripts/jstest/*.test.mjs`. Expected: PASS. Commit.

### Task 6: Guide, notes and the whole check

- [ ] `internal/assistant/help/assistant.md` (Following, the limits, both switches), `docs/themes.md` (new class names), and
  `CLAUDE.md` for parts 1 to 4. `docs/features/assistant.md` waits for the user's commit on main.
- [ ] `go vet ./...`, `go test ./...`, `go build -race`, darwin/arm64 and Windows builds, `node --check` on the changed JS.
- [ ] Headless Chrome on the isolated copy with the simulated Claude: ask for work → the lead answers and makes a task → Kai
  reports by himself → the task reaches Review → he reports again; × stops a follow; a stopped team; wide, 390 px, side and rail.
- [ ] One fresh whole-part review, one fix pass, commit.
