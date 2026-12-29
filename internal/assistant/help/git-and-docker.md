# Git and Docker bar
A thin bar at the bottom of every section of a project shows each folder's git branch and its Docker services; click a part for a panel with actions.

Open it: it is on every project page (`#/p/{project}/tasks` and the other sections). It hides when no folder is a git repository, none has a compose file and there is no terminal (the **>_ Terminal** button at its right end: see Terminal).
With several folders, each folder has its own segment, labeled with the folder's name.

## The bar
- The branch (click = the Git panel), then an amber "N files changed" (uncommitted), and the remote: "↑1 to push", "↓2 on origin", "up to date with origin" (as of the last fetch), "nothing on remote" (no upstream yet), "no remote" (the repository has none).
  "2 worktrees" = the repository's other worktrees (click = their tab in the Git panel).
- "Docker <profile> ● running": the active profile and whether the project is up: running (green), "1 of 2 running" (amber), stopped (red) or not started (grey). Instead of that:
  "Docker not running", "Docker not installed", "Docker Compose v2 needed" or "Compose error".
- It refreshes every 20 s, when the window gets focus and after every action; on entering a project it shows the last known state at once.

## Git panel
- A repository with no remote shows **Put it on GitHub or another git server**: make an empty repository there (no README), paste its address, **Connect and push**. "Commit the N changed files first" puts the
  uncommitted work in it too (ticked at first). If it does not work the panel says why, and the address can be changed.
- **Worktrees** (only when there are some): each one's branch, folder, last commit and how many files are changed there; a click copies its path.
- The branch, how far it is from the main one in words ("98 commits not in develop": not something to push; the main branch is the remote's default, main or master) and the worktree. Two tabs: **Local** (each local branch; the current one with ↑ / ↓ against its own remote branch: what is left to push and to pull; who committed last and when, and the task
  (T-N) of the agent's latest run on it) and **Remote** (the remote's branches as of the last fetch, who and when, and
  "local: <branch>" or "not local"). The panel opens at once with what it showed last (also after a reload), then refreshes in the background and redraws only when something changed.
- Click a branch to switch to it, after a confirm. A remote branch that is "not local" is checked out as a new local branch tracking it.
  Refused while files are changed: "Commit or stash the N changed file(s) first.".
- The bin at the end of a local branch's row (on hover) deletes it, after a confirm (not the current branch; the remote branch
  stays). A branch with commits that are not merged asks a second time (**Delete anyway**) before it is deleted.
- The buttons at the bottom: Fetch, Pull (fast-forward only), Push (sets the upstream on origin the first time), **Changed files**
  with the number of uncommitted files and their +/- lines; a click opens a window with only what changed in each file, the files on the left, ↑ / ↓ to
  move, **Open file** for the whole file in the code explorer.
- HobStack fetches by itself in the background when the last fetch is over 10 minutes old.

## Docker panel
- **OPEN IN BROWSER** at the top lists the running web services with their address (e.g. "web localhost:8080"): a click opens the
  page in the browser. A service counts as web when its image is a web server (nginx, Caddy, Apache / httpd, Traefik, FrankenPHP...),
  or when its container port is 80, 443, 8080 or 8443 (443 / 8443 open as https). Those ports in the PORT column are links too.
- Whether the project is up (running, partly running · N of M, stopped, not started; or Docker is not running / not installed), **Profile: <name>** (opens the picker), the services with port, status, since and **Logs** (the last 200 lines,
  Refresh, Copy).
- A stopped service shows its last log line; the buttons: **Start <service>**, **Restart all**, **Ask <agent> to fix it** (puts the
  service's state and its last log lines in that agent's chat, ready to send) and **Stop all** (asks first; shown only while a service of the folder is running).

The Docker panel opens the same way: at once with what it found last, while HobStack looks again in the background; a compose file found elsewhere or a service that started shows up in place, with no "Loading…".

## What starts (the profile picker)
- PROFILE: your saved profiles and Default (HobStack's proposal: the compose project already running, else the base file with its own
  override). FILES: the folder's compose files, marked base, override or separate stack (a separate stack starts as its own compose
  project). When the folder itself has no compose file, the nearest subfolder that has one (e.g. `docker/` or `platform/`) holds
  the base and overrides; subfolders are searched up to 5 levels down (not node_modules, vendor or hidden folders). COMPOSE PROFILES (when the files define any). SERVICES: the services of the ticked files, each with the files that define it.
- COMMAND THAT RUNS shows the exact `docker compose` command. **Save as profile** (a name; it becomes active), **Stop unchecked**,
  **Start N services**. "modified, unsaved" when the ticks differ from the saved profile; `Save "<name>"` updates it.
- **Agents start this same profile**: agents get the profile's start / stop commands in their turn while it is active.

## Git hooks
The project's git rules (Hooks section, Git group) also run on the bar's **Push**: "Running hooks…" with Stop while the Before push
commands run, "Push stopped by hook <name>" with the output when one fails, and the After push rules after a push that worked.
A **Fetch** that brings commits from elsewhere fires New commits on remote.

## While an agent works
Pull, Push, switching branches and Docker's Stop and Restart are refused while an agent (or a project hook) works in the same folder:
"An agent is working in <folder>: wait until it finishes (or Stop it)." The panels show "agent working" and keep Fetch and Docker's **Start**: it only starts what is
stopped and leaves the running services alone (a change in the compose file reaches them at the next Start with no agent working).
While you run an action, HobStack waits before starting an agent in that folder.
