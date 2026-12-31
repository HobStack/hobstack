# Git and Docker bar

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

Done (git and Docker bar, spec in docs/superpowers/specs/2026-12-21-hobstack-git-docker-bar-design.md, plan in docs/superpowers/plans/2026-12-21-hobstack-git-docker-bar.md):
a status bar at the bottom of every project section (static/js/devbar.js, devbar-docker.js, devbar-picker.js, devbar-logic.js tested; static/devbar.css),
drawn at once from the project's last answer (localStorage "hobstack-devbar-<pid>"), one segment per folder: branch, ↑/↓ vs the base (main / master / origin's HEAD), N files changed, the remote ("↑1 to push", "nothing on remote"),
and "Docker <profile> ● <state>" (devbar-logic.js barState from the summary's running / stopped / services: running, "1 of 2 running", stopped, not started) (or Docker not running / not installed / Compose v2 needed / Compose error). Package internal/devstate (no
store, no web): git.go (ReadGit, Branches max 30, Changes max 200 with Rel to the folder, GIT_OPTIONAL_LOCKS=0), compose.go (FindComposeFiles:
base / override / stack; the base and overrides are the folder's own, or, when it has none, those of the nearest subfolder that has some (breadth first, up to 5 levels down, paths like "platform/docker-compose.yml"); the other subfolders' compose files are stacks; DefaultSelection: the running compose project's files, then .env COMPOSE_FILE, then base + its own override, then one
dev/local override; ComposeConfig (answered by config_cache.go ConfigCache until the selection's files, the folder's compose files or its .env change, by size + mtime; 30 min backstop for include / extends / env_file; errors not kept), ComposePS + inspect for Since; ParsePS marks each published tcp port of a web service as Service.Web {port, https, url} (a web server image: nginx, caddy, httpd, apache, traefik, openresty, lighttpd, haproxy, frankenphp; or container port 80 / 443 / 8080 / 8443; https on 443 / 8443; localhost unless bound to one address), shown in the Docker panel as OPEN IN BROWSER links and linked ports, opened in the browser; COMPOSE_FILE / COMPOSE_PROFILES removed from the env; Parts splits a
selection into the main compose project and one per separate stack, used by every read, action, log and the agents' line; proc.go: each git / docker
command in its own process group, killed whole at the timeout, WaitDelay 3 s, ssh in BatchMode unless GIT_SSH_COMMAND is set), paths.go SameCheckout
(nested or equal, symlinks resolved, case-folded on macOS / Windows). Migration 068: runs.git_branch (the agent's branch at run start, for
"who, when, T-N" on branches), compose_profiles (folder, name, files, compose profiles, services, for_agents) and project_folders.compose_profile_id
(the active one; NULL = Default). Web (devstate.go, devstate_actions.go): GET /api/projects/{id}/devstate (a 5 s cache per checkout, parallel per
folder), /git/{folder} (branches with agent / task, changes, a background fetch after 10 min), /docker/{folder} (daemon, files, fileServices,
selection, command, services, lastLine), /docker/{folder}/logs, /git/{folder}/diff?path= (devstate.FileDiff: one changed file against HEAD, untracked = all
added, only paths among the changed files; Changed files opens devbar-diff.js with it); POST /git/{folder}/fetch|pull|push|switch (pull --ff-only; push -u origin the
first time; switch refused with changed files; {remote: true} checks out a remote branch from devstate.RemoteBranches as a local branch
tracking it; POST /git/{folder}/delete-branch {branch, force} deletes a listed local branch other than the current one with git branch -d, answers
{ok: false, notMerged: true} when git refuses an unmerged one and the panel asks again before force (-D); no hold, only a ref changes); the Git panel has Local / Remote tabs (GET /git/{folder} carries remotes; ↑ / ↓ only on the current branch, from the panel's own state: one rev-list per branch took seconds on big repos; the Git and Docker panels draw their last answer at once (devbar.js panelCache: memory + localStorage "hobstack-devbar-panel-<git|docker>-<pid>-<folder>"), read again in the background and redraw only when the answer changed, or always after an action) and a click on a branch switches after a confirm, POST /docker/{folder}/up|stop|restart|stop-unchecked (services only = Start <one service>, the
active profile kept), PUT /docker/{folder}/active, /api/projects/{id}/compose-profiles, /api/compose-profiles/{id}; each action logs the command and
publishes SSE devstate to every project on the checkout. The guard: an action is refused (409 "An agent is working in <folder>: wait until it
finishes (or Stop it).") while a run or a B hook works in the same checkout (team.WorkingIn, hooks RunningDirs), and team.HoldFolder holds new runs
there (Reconcile's busy) while the action runs; HoldFolder takes t.work, so a run start in flight finishes first and is then refused; Fetch is never held. Agents get "Local services: start them with `docker compose ...`" in the turn
(team/devstate_turn.go) when the folder's active profile has for_agents. The Docker panel's head says whether the project is up (devbar-logic.js projectState: running / partly running · N of M / stopped / not started), not the daemon; the daemon only when it is down or missing. Help page internal/assistant/help/git-and-docker.md.
