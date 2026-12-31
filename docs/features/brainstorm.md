# Brainstorm

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

Brainstorm is on again (since v1.6.0): config.Brainstorm and workspace.js BRAINSTORM are true, and the onboarding tip is back. Turning both off hides it
(Go: its routes answer 404 through web.brainstormOn, Reconcile starts no card; no tab, #/p/<id>/brainstorm falls back to Tasks); the code, the tables and the data stay.

Done (Brainstorm as a debate, spec in docs/superpowers/specs/2026-12-16-hobstack-brainstorm-debate-design.md; it replaces the ideas / wild / questions / Combine / Pick
tiles of 2026-11-11 and 2026-11-12): the Brainstorm tab (#/p/<pid>/brainstorm/<topic>, the verdict at .../<topic>/verdict; static/js/brainstorm.js, brainstorm-read.js = the
"Read all" modal, brainstorm-verdict.js, brainstorm-logic.js tested; topics listed like channels). Flow: the topic's question is round 1 (kind ask); every participant
answers with a stance, title, summary and 1-8 fragments; when the round's cards are all terminal the HobStack moderator writes the Consensus (headline, points common /
single / disputed, a dispute with 2-4 options, up to 3 prompt chips); the user ticks fragments, decides the dispute ("You decide", toggle, or One more round), asks for the
verdict ("Written by" = the root lead, else the participant highest in the team, else the first), every participant signs it, Accept creates the tasks, Undo reverts.
Data (migration 064, store/brainstorm*.go): brainstorm_topics auto_rounds / status open|decided / decided_at; brainstorm_rounds kind ask|react / auto / selection;
brainstorm_cards kinds answer | reaction | verdict | signoff (+ the old idea / wild / question / combined rows, kept), verdict_id, superseded, stance, summary, data JSON;
brainstorm_fragments (card, pos, label 60, text 600, selected); brainstorm_moderations (round, status, headline, points, dispute, prompts, choice, stale, run, cost);
brainstorm_verdicts (author, card_id = the verdict card, headline, decisions, excluded, tasks, edited, accepted_at, task_ids). Old topics are mapped at view time (a done
idea / wild / combined = an answer with no stance, its text one fragment; an old question read-only with its answer), nothing migrated; they get no automatic rounds.
MCP tools, one fixed schema each, the set varies by card kind: brainstorm_answer, brainstorm_react (to must be another participant, tone agree | partial | dispute),
brainstorm_signoff (agree | reserve, note required with a reserve, optional one task), brainstorm_verdict (owners must be participants); brainstorm_moderate is only for the
moderator run (Caller.ModerationID); brainstorm_reply is gone. Validation returns every problem in one error. A run that ends without its tool: an answer takes the final text
as one fragment; reaction / signoff / verdict / moderation = failed with Retry. The per-(topic, agent) brainstorm_sessions continue.
Scheduling (team/brainstorm.go, brainstorm_debate.go, debate.go): a waiting card starts as soon as its agent has no active run, ahead of its queued tasks and notes, and
is exempt from max_parallel; it never interrupts a run; the agent's queued work waits for its cards of the moment. Still: works with the team stopped, Run now, Stop / Retry,
team.cardHold after an account failure, Recover puts running cards / moderations / verdicts back. Reaction cards of a round are released one at a time in team order
(root first, then by depth, then by agent id). The moderator (internal/moderator, modeled on codenotes / cartograph): sonnet, every built-in tool denied, only
brainstorm_moderate, the project's account, no session (the turn has the latest 3 rounds in full, older ones as headlines), 5 min, works with the team stopped, its cost on
the moderation row and not in Total cost; a failure = the moderation failed with Retry and the automatic sequence stops; Refresh (stale = an answer or reaction of the round finished after it ran: Another answer, a Retry)
re-runs it. One more round is refused (button disabled, brainstorm-logic moreGate) while an answer / reaction or the moderator is still working; a verdict in the latest round ends the automatic sequence; unarchiving (team.UpdateTopic, which also checks autoRounds under t.work) resumes the topic's moderation / next automatic round; with config.Brainstorm off no moderation starts or recovers. Automatic rounds (1-5, default 3, counting the first answers; PATCH autoRounds changing the value is refused with "The automatic rounds already ended." once the sequence ended; allowed before it starts or while it runs): only
after the topic's first question, only while the moderator reports a disputed or single-agent point and fewer auto rounds than the limit were used; user messages start an
ask round (all participants or the @-mentioned ones) with the moderator but no automatic reactions; a round added by Another answer to a moderated round does not start the
moderator nor hold the sequence (the old moderation turns stale). Selection: fragments with selected, "Work only on the selection" = an ask round (selection 1) whose turn lists
only them; Make a task from the selection (New task modal), Save to Memory (key decision.<slug>). Verdict: its card goes through Reconcile (the author's session, model, effort,
Stop / Run now / Retry); sign-off cards run in parallel when it is saved and never count toward a round; every done sign-off counts, Accept does not wait for them; Edit the verdict
marks "signed before your edit", nothing re-runs. Accept (team/debate_actions.go): creates the ticked tasks (verdict + accepted reserve tasks) in Queued for their owners,
ByUser, description with the decision lines and the topic link, topic = decided; an owner gone -> the root lead; Undo archives them and reopens the topic, refused once any left
Queued; a decided topic still takes messages, One more round and a new verdict (back to open). Save to Files / Send to lead write the question + the latest verdict (or the
latest consensus). API: /api/projects/{id}/brainstorm (POST takes autoRounds), /api/brainstorm/{id} (GET, PATCH, DELETE: team.DeleteTopic stops the topic's card and moderator runs, the rows cascade, the files folder goes; Delete next to Edit in the topic's header, after a confirm; tasks made from it stay), /rounds {text, agents?, selection?}, /more, /files,
PUT /fragments/{id}, POST /cards/{id}/select-all, POST /{id}/clear-selection, PUT /moderations/{id}/choice, POST /moderations/{id}/retry|refresh, POST /{id}/verdict {authorId},
PUT /verdicts/{id}, POST /verdicts/{id}/accept|undo|retry, /cards/{id}/{action} (stop, run-now, retry, another), /save, /send (combine, pick, answer, edit removed); the SSE event
"brainstorm" {topicId}. UI: head pill "Round N of M: ...", Consensus box, agent cards (Agree / Dispute / Ask fill the composer with "@<name> " and a lead-in; prompt chips fill it too),
Your selection, reactions per round, You decide, composer + Ask for the verdict, topic badges (1 to decide, ready for a verdict, verdict ready, decided); the tab badge counts
topics waiting on the user (an undecided dispute or a verdict done and not accepted). Help: internal/assistant/help/brainstorm.md, routes.json has the verdict route ({topic}
placeholder).
