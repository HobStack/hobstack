# Machines (HobStack on another computer)
Use the HobStack that runs on another computer (a desktop at home, a server, a second laptop) from this one.

Open it: Settings → Machines (`#/settings/machines`). Once a machine exists, the ⇄ button on the top bar lists the
machines with their state; the number on it counts the connected ones.

## How it works
- HobStack connects with your own `ssh` (the same keys, ssh-agent, ~/.ssh/config Host aliases, ProxyJump and
  known_hosts) and opens a tunnel to the other machine's HobStack on its 127.0.0.1. Nothing is opened to the network:
  whoever can ssh into that machine can use its HobStack, nobody else.
- **Open** shows that machine's whole HobStack here, under this top bar; **↗**
  opens it in a browser tab instead, at http://127.0.0.1:<port>. The port is chosen once per machine and stays the same.
- A project of another machine opens as a project tab here, with "⇄" before its name: the first row (tabs, bell) stays
  this computer's, the second row (Tasks, Team, ..., its search) and the page are the other machine's. Moving around in
  it updates the address and the tabs; ⌘1..9 and closing work as for any tab. With the machine off, its tab shows why,
  with Connect / Start HobStack there.
- The tunnel closes when HobStack here quits. It reconnects by itself when the connection drops.

## Projects on other machines
The Projects page (`#/`) also lists the projects of every connected machine, after this computer's, each with a blue
"⇄ <machine>" label. Clicking one opens it as a tab here. Above the list, **All** /
**This computer** / **⇄ <machine>** shows only the projects of one place (kept between visits). Machines that are not
connected are named in a line under it, with why (click = Settings → Machines). Their star stays on the other machine.

## Needs you and ⌘K across machines
- The Needs you bell on the top bar counts what waits on every connected machine too. Their projects carry the
  "⇄ <machine>" label in the panel, and the one-click buttons (answers, Approve, Allow, Nudge...) act on that machine
  directly; Open and the project's name open it as a tab here. A new item there brings a toast
  "<Project> (<machine>): ...".
- ⌘K finds the other machines' projects when you type (after this computer's, with the "⇄ <machine>" label); Enter opens
  them as a tab here. The empty field keeps this computer's recent projects.

## Adding a machine
**+ Add machine**: **Name**, **SSH target** (`me@desktop.local`, or a Host from ~/.ssh/config), **HobStack port there**
(empty = 7777) and **Connect when HobStack starts** (on by default).

## States and fixes
- **Connected · vX**: **Open** works.
- **Connecting…**: ssh is starting.
- **HobStack is not running there**: the tunnel is up but nothing answers. **Start HobStack there** starts it over ssh
  (macOS: the HobStack app; Linux: `hobstack` from PATH or ~/.local/bin). On Linux with systemd, a HobStack started
  this way may stop when you log out of that machine; turn on start at login there instead.
- **Failed** with ssh's message:
  - "Host key verification failed": run `ssh <target>` once in a terminal and accept the key.
  - "Permission denied": HobStack cannot type a password; use a key (ssh-agent or IdentityFile in ~/.ssh/config).
  - "not HobStack": the port on that machine is another program; fix **HobStack port there**.
  - **Retry now** reconnects at once (otherwise HobStack retries by itself, waiting up to a minute).
- "No ssh client found": install OpenSSH (built into macOS, Linux and Windows 10+).
