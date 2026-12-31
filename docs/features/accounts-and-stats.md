# Claude accounts, usage limits and Stats

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

Done (Stats, spec in docs/superpowers/specs/2026-10-08-foreman-project-stats-design.md): the Stats tab on the project
(Today / 7d / 30d / All): spend and tokens per agent and per day, tasks created/finished, median to Done,
runs' success rate, files and commands, questions; store.ProjectStats + GET /api/projects/{id}/stats, SVG charts in stats.js.

Done (what a run costs): claude's total_cost_usd is the cost of the whole conversation so far, also on --resume (verified on the run
logs of 2026-12-14..31), so it is never added up: store.SessionCost(session, total) gives what the run added (table session_costs,
migration 071: the last total of each conversation) and is what runs.cost_usd and the assistant's spend get. The migration also corrects
the runs saved before, whose conversation is not known, by the totals of the same agent (the rule is in the file; on the 2,137 runs with a
log that go on in a conversation it gives $927 against $924). Older runs stay an estimate. The assistant's spend so far is not
corrected, and its open conversation is counted whole once more. runner.Outcome.CostUSD stays as claude reports it.

Done (Claude account per project, spec in docs/superpowers/specs/2026-10-09-foreman-claude-accounts-design.md):
claude_accounts (migration 025; token from `claude setup-token`, a private field, it does not leave the API) + projects.account_id (NULL =
Default, the logged-in CLI). runner.Spec.Env sets CLAUDE_CODE_OAUTH_TOKEN and removes the inherited account variables (only on
projects with an account; Default inherits the environment untouched). Settings > Claude accounts: Check (runner.Check, haiku without the
user's settings, under a tenth of a cent) and claude auth status for Default. Changing the account requires the team stopped and
resets the sessions (like New chat); an authentication error (runner.IsAuthError) pauses the project, puts the task back in
Queued and the card "Claude account failed" in Needs you. The wizard picks the account at step 1; the draft and the wizard per folder
use the project's account.

Done (account limits on Stats): the runner keeps the last rate_limit_event from stream-json (the 5-hour window and the
weekly one: utilization + resetsAt, status allowed/allowed_warning/rejected) in Outcome.RateLimit; team.finish saves it
on the project's account (account_usage, migration 028, account_id 0 = Default); GET /api/projects/{id}/stats has "usage" and
"account"; the "Claude usage" card at the top of Stats (bars, % left, reset time, "Updated … ago").

Done (usage limits, switch and back): a run that fails with "You've hit your 5-hour / session / weekly limit · resets 9:50pm
(Europe/Bucharest)" (runner.IsLimitError, LimitReset; IsAccountError covers it) no longer goes to Review as "Run failed": team.limitHit
(team/account_limit.go; also for handover and brainstorm runs) marks the account used up (account_usage.limited_until, migration 067; the time
from the message, else the last rate_limit_event, else 30 min), puts the task back in Queued and pauses the project with store.PauseForLimit
(projects.limit_wait + the reason; a project paused by the user is left alone). Every minute team.CheckLimits starts a limit-paused project
again once its account resets and moves a project back to its own account (projects.home_account, 0 = Default) once that resets.
team.SwitchAccount (POST /api/projects/{id}/switch-account {accountId} -> {later}) records the way back and is applied only between runs
(t.switches: Reconcile starts nothing for the project and applies it once no run is active); store.SetProjectAccount starts new sessions as a
manual change does; a project paused by the limit starts again on the new account. While moved, the project keeps its own account's MCP
sign-ins (store.SignInAccountID = COALESCE(home_account, account_id): Atlassian's OAuth has nothing to do with the Claude account). Choosing the account in Settings drops the way back
(DropSwitch); deleting an account clears it as a home. saveUsage now records the run's own account. GET /api/projects/{id} and /api/needs carry
usage (web/account_limit.go: account, until, waiting, home, switchTo with each one's until); UI: the USAGE LIMIT card in Needs you
(workspace.js limitNode, Switch to <account>, used-up accounts disabled), the board's line ("Paused: Claude usage limit on X · resets at
21:50…" + Switch to; "On Y while X is used up · back … at 21:50" + Switch back now), the bell row u:<pid> (one click per working account);
usage-logic.js (tested) resetText / switchChoices / usageLine. Notifications key u:<pid>.
