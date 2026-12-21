# Remote access between machines (over SSH)

## Goal
Use the HobStack that runs on another machine (a desktop at home, a server, a second laptop) from this one,
without exposing anything to the network and without a new authentication system.

## Decisions
- The remote HobStack stays exactly as it is: it listens only on its own 127.0.0.1:7777, no auth.
- This HobStack opens an SSH tunnel with the system `ssh` client (no Go SSH dependency): keys, ssh-agent,
  ProxyJump, known_hosts and Host aliases all come from the user's ~/.ssh/config. Whoever can SSH into the
  machine can already reach its 127.0.0.1, so SSH is the only security boundary.
- `ssh -N -T -o BatchMode=yes -o ExitOnForwardFailure=yes -o ServerAliveInterval=15 -o ServerAliveCountMax=3
  -o ConnectTimeout=10 -L 127.0.0.1:<local>:127.0.0.1:<remote> <target>`. BatchMode: HobStack cannot answer a
  password or a host key question, so those fail with ssh's own message and a hint ("run `ssh <target>` once in
  a terminal").
- The local port is chosen once per machine (first free from 7801) and saved, so the remote UI keeps the same
  origin (and so its own localStorage: tabs, drawer, recent projects) between connections.
- The remote server's host guard accepts the tunnel as is: the browser talks to 127.0.0.1:<local>.
- Opening a machine = its full UI on http://127.0.0.1:<local>/ in a new browser tab. In the app window the
  link goes through the existing rule (another origin = the system browser).
- After ssh starts, HobStack probes GET /api/info through the tunnel (every 500 ms for 15 s, then every 5 s):
  `name == "HobStack"` = connected (version / hostname shown, from new /api/info fields; older versions show
  no version). The tunnel answering nothing = "HobStack is not running there", with "Start HobStack there".
  A port that answers something else = failed ("not a HobStack on port N").
- ssh exiting = failed with its last stderr line, then a reconnect with backoff (2 s doubling to 60 s), until
  the user disconnects or removes the machine. A machine with `auto` connects at startup (on by default).
- Start HobStack there (best effort, Unix remotes): `ssh <target> sh -s` with a script: on macOS with
  /Applications/HobStack.app `open -g -a HobStack --args --no-open`, else the first executable of
  `command -v hobstack`, ~/.local/bin/hobstack, nohup'd in the background with --no-open.
- The ssh processes run in their own process group (Unix) and are killed on Disconnect, Remove and shutdown.

## Data
app.json `machines`: [{id, name, target, remotePort (0 = 7777), localPort, auto (nil = on)}]. No migration.
Validation: name 1-40, target 1-200 without spaces or a leading "-" (it is an ssh argument), ports 1-65535,
max 20 machines, unique names.

## Package internal/remote
Manager: Load from appprefs, Connect / Disconnect / Remove / StartThere, States(), OnChange callback
(the web layer publishes the app SSE event "machines"), Close. Pure helpers tested: sshArgs, the probe result,
the backoff, the port choice, Clean. The tunnel loop is tested with a fake `ssh` script.

## API
GET /api/machines -> {machines: [{id, name, target, remotePort, localPort, auto, state, error, version,
host, url}], sshFound}; POST /api/machines {name, target, remotePort, auto}; PUT /api/machines/{id};
DELETE /api/machines/{id}; POST /api/machines/{id}/connect | disconnect | start-remote.
States: off, connecting, connected, noapp, failed.

## UI
Settings > Machines (#/settings/machines): the list with a status dot, Open / Connect / Disconnect /
Start HobStack there / Edit / Remove, and the Add form. Row 1 of the top bar: a "Machines" button (only when at
least one machine exists) with a menu of machines and their dots; click = open (connects first if needed).
Help: internal/assistant/help/machines.md + routes.json.

## Later
An aggregated Needs you bell / Projects list across machines (the local server reads the remote APIs through
the tunnel); remote projects as tabs inside the local UI; Windows remote start.
