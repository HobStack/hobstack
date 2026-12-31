# Machines (HobStack on another computer)
Use the HobStack that runs on another computer (a desktop at home, a server, a second laptop) from this one.

Open it: Settings → Machines (`#/settings/machines`). Once a machine exists, the ⇄ button on the top bar lists the
machines with their state; the number on it counts the connected ones.

## How it works
- HobStack connects with your own `ssh` (the same keys, ssh-agent, ~/.ssh/config Host aliases, ProxyJump and
  known_hosts) and opens a tunnel to the other machine's HobStack on its 127.0.0.1. Nothing is opened to the network:
  whoever can ssh into that machine can use its HobStack, nobody else. A machine seen for the first time is
  trusted and remembered (known_hosts); a changed host key is refused.
- **Open** shows that machine's whole HobStack here, under this top bar.
- A project of another machine opens as a project tab here, with "⇄" before its name: the first row (tabs) stays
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
- What waits on you on a connected machine shows here too: its project gets a tab by itself with how many things wait, and the
  assistant's page lists it under Needs you. Opening it shows that machine's page. A new item there brings a toast
  "<Project> (<machine>): ...".
- ⌘K finds the other machines' projects when you type (after this computer's, with the "⇄ <machine>" label); Enter opens
  them as a tab here. The empty field keeps this computer's recent projects.

## Giving work to a lead there through the assistant
Ask the assistant (`#/kai`), for example "ask the lead of HobStack on Home Desktop to test this branch and tell me when it is ready". It
writes to that project's root lead and follows the work: the answer, the tasks it leads to, a question or a decision that waits for you, the
end. The work shows under **Following** on its page, with "⇄ <machine>"; a click opens it there. If that computer goes away, the row says
"not connected" and the news come once it is connected again.
- The machine must be connected, and the HobStack there needs this version or a newer one; with an older one the message still goes, but
  the assistant says that it will not hear back.
- The code does not travel with the message: push the branch first, so the agents there can get it.
- Decisions on tasks there, approvals and Start team are made on that machine's page.

## Setting up both computers (no terminal needed)
1. On the other computer, in its own Settings → Machines, the box **Let other computers connect to this one** shows
   whether SSH is on. **Turn on SSH** turns it on: macOS asks for an administrator password (if macOS refuses, System
   Settings → General → Sharing opens, where Remote Login is the switch); Windows asks to allow the change and installs
   OpenSSH Server (a few minutes, sometimes longer through Windows Update). While it works, the box says which step it is
   on (the Windows prompt, installing OpenSSH Server, starting the service, the firewall rule); **Stop waiting** stops
   waiting (Windows may still finish in the background), and a failure shows Windows' own message. **Turn off SSH**
   (after a confirm) turns it off the same way; any SSH use of that computer stops, not only HobStack's. On Linux it shows the command to run in a terminal. Once SSH is on, the box lists what
   to type here: `user@address` per network (Local network, Tailscale, VPN; the virtual networks of VMs and containers are left out) with Copy, and the HobStack port when it is not 7777.
2. Here, **+ Add machine**: **Name**, **SSH target** (what the other computer showed, or a Host from ~/.ssh/config),
   **HobStack port there** (empty = 7777), **Password (optional)** and **Connect when HobStack starts** (on by default).
   With the password, HobStack signs in once and installs its own SSH key there; the password is not saved anywhere.
   Without it, HobStack uses your own SSH keys (and can still install its key with them: **Set up access**, empty password).

Only SSH (port 22) has to be reachable on the other computer; HobStack's own port is never opened. Across different
networks use a VPN such as Tailscale (its addresses are listed), or forward port 22 on the router.

## HobStack's key
HobStack makes its own key once (in its data folder, ssh/id_ed25519) and installs it on each machine you set up, in
`~/.ssh/authorized_keys` (Windows administrators: `C:\ProgramData\ssh\administrators_authorized_keys`), restricted:
it can only open the tunnel to that machine's HobStack port. A shell, a command, file transfer or any other port is
refused, so a copy of the key gives nobody a shell there. The row then says "HobStack key", and **Start HobStack there** does
not work with it (it needs your own SSH key there): HobStack starts at login on that machine anyway. Changing **HobStack port there** later
needs **Set up access** again (the key only reaches the old port). Two HobStacks on one computer are two rows, one per port. Your own keys keep working beside it.

## States and fixes
- **Connected · vX**: **Open** works.
- **Connecting…**: ssh is starting.
- **HobStack is not running there**: the tunnel is up but nothing answers. **Start HobStack there** (with your own SSH
  keys, not with HobStack's) starts the installed one over ssh, on port 7777
  (macOS: the HobStack app; Linux: `hobstack` from PATH or ~/.local/bin; Windows: the installed HobStack, in the session of the
  signed-in user, so somebody must be signed in to Windows there). On Linux with systemd, a HobStack started
  this way may stop when you log out of that machine; turn on start at login there instead.
- **Failed** with ssh's message:
  - "Permission denied": **Set up access** asks for your password on that computer once (or none, to use your own
    keys) and installs HobStack's key.
  - "Host key verification failed": a machine seen for the first time is remembered by itself; this means its key
    changed since. If that is expected (reinstalled), remove the old key with `ssh-keygen -R <host>` and retry.
  - "not HobStack": the port on that machine is another program; fix **HobStack port there**.
  - **Retry now** reconnects at once (otherwise HobStack retries by itself, waiting up to a minute).
- "No ssh client found": install OpenSSH (built into macOS, Linux and Windows 10+).
