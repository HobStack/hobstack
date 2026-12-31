# Remote machines over SSH

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

Done (remote machines over SSH, spec in docs/superpowers/specs/2026-12-21-hobstack-remote-access-design.md): Settings > Machines
(#/settings/machines) opens the HobStack of another computer here. The remote one is untouched (its own 127.0.0.1, no auth); package
internal/remote runs the system `ssh -N -T -o BatchMode=yes -o ExitOnForwardFailure=yes ... -L 127.0.0.1:<local>:127.0.0.1:<remote> -- <target>`
(keys, agent, ~/.ssh/config from the user; no Go SSH dependency), so SSH is the only boundary. app.json machines [{id, name, target, remotePort
(0 = 7777), localPort (picked once from 7801, kept so the remote UI keeps its origin / localStorage), auto (nil = on: connect at startup)}].
Manager: one loop per machine (its own process group; Windows CREATE_NO_WINDOW), probes /api/info through the tunnel (name HobStack =
connected; /api/info now has version + host), states off / connecting / connected / noapp (tunnel up, nothing answers, after 15 s) /
failed (ssh's last stderr line + a hint for host key / Permission denied / port in use; reconnect 2 s doubling to 60 s; a port that is not
HobStack stops); Close at every exit / restart. Start HobStack there = `ssh <target> sh -s` with a script (macOS app via open -g -a, else
hobstack from PATH / ~/.local/bin with nohup --no-open). API /api/machines (GET {machines, sshFound}, POST, PUT/DELETE {id},
POST {id}/connect|disconnect|start-remote), the app SSE event "machines" with the whole list. UI machines.js (+ machines-logic.js, tested):
the Settings section and a ⇄ button on the top bar's row 1 (ui.setTopbarMachines, before the bell; hidden with no machines; teal count of
the connected ones) with a menu; Open is a plain target=_blank link to http://127.0.0.1:<local>/ (the app window sends another origin to
the system browser). Help: internal/assistant/help/machines.md. Verified end to end with two local instances and a forwarding fake ssh;
not yet with a real sshd. Remote projects on the Projects page: GET /api/machines/projects (remote.FetchAll: every machine, the
connected ones read GET /api/projects through their tunnel in parallel, 8 s, 8 MB, JSON only; remote.Fetch takes only /api/ paths) ->
[{machine, data, error}]; machines-logic.js remoteProjects marks p.remote {machineId, machine, url} (avatar and favorite dropped),
projectHref opens them at <url>#/p/<id> in a new tab, the "⇄ <machine>" badge (.badge-remote), no star; the location filter All /
This computer / ⇄ <machine> (localStorage "hobstack-where", only when a machine brought projects) and a line naming the machines
whose projects are missing (unreachable). The bell and ⌘K across machines: GET /api/machines/needs (FetchAll of /api/needs) and the
proxy /api/machines/{id}/api/{path...} (GET / POST / PUT / DELETE; remote.Proxy forwards the escaped path + query as JSON with Host
127.0.0.1, so the remote's own guard applies; never /api/machines*, /api/events or */events (403), body 1 MB, answer 8 MB, 8 s).
needs-bell-logic.js mergeRemote (uid "<machine>:<pid>", total summed) / bellRows (keys "<machine>/<key>", action and answer paths through
the proxy) / projectLink; the panel shows the "⇄ <machine>" badge, links open the remote UI in a new tab, the toast names the machine;
the app event "machines" refreshes the bell. ⌘K: project-cache.js keeps the remote list too (cachedRemoteProjects / loadRemoteProjects,
refreshed by the Projects page); omnibox-logic rankProjects puts remote ones after this computer's, never as recent / current, only
with text; enterAction carries route. Remote projects as tabs: route #/m/<machine id>/<its own route> (app.js, key "m:<id>"; update moves
the frame by its hash, no reload) draws remote-view.js: this top bar's row 1, then the machine's UI in an iframe at <url>?embed=1<hash>
(html[data-remote-view] hides our row 2, --topbar-h 53px / 0 with nav side|rail; not connected = the state with Connect / Start
HobStack there). The framed side, embed.js (started in app.js): only with ?embed=1 and a parent on http://127.0.0.1|localhost
(location.ancestorOrigins / referrer), html[data-embed] hides its row 1, the recent rail and Kai, theme.js keeps data-nav / data-menu top,
and every hashchange / title is posted {type "hobstack-embed", hash, title} to that origin only; the parent accepts it only from the
machine's origin and its own frame (machines-logic.js embedMessage), replaceStates #/m/<id>/..., opens the tab and sets the title
"<page> · <machine>". Project tabs (project-tabs.js) take "<machine>:<pid>" ids (parseTabId / remoteTabId) beside the numbers, read the
remote list for names / need you, keep an offline machine's tab ("Project N"), mark it ⇄. projectHref, the bell's projectLink and ⌘K
now open #/m/<id>/p/<pid> here; Settings > Machines / the ⇄ menu have Open (here); the ↗ browser-tab link was removed (the tunnel's URL stays: the frame uses it).
Setup without a terminal (internal/remote/key.go, sshd.go): HobStack's own key <data>/ssh/id_ed25519 (ssh-keygen next to ssh, made on
first Pair); the tunnel adds -i <it> when it exists and -o StrictHostKeyChecking=accept-new (a changed host key still fails). Pair
(POST /api/machines/{id}/pair {password}; "" = the user's own keys, BatchMode) signs in with the password through SSH_ASKPASS = this
binary (main checks remote.IsAskPass first: HOBSTACK_ASKPASS=1, the password in HOBSTACK_ASKPASS_SECRET, SSH_ASKPASS_REQUIRE=force +
DISPLAY, Setsid so an old ssh does not read the terminal; PubkeyAuthentication=no, one prompt; never saved or logged), runs `uname -s`
(answers = Unix: `sh -s` with unixInstall; fails = Windows: powershell -EncodedCommand windowsInstall, Administrators ->
%ProgramData%\ssh\administrators_authorized_keys + icacls) and writes the line restrict,port-forwarding,permitopen="127.0.0.1:<port>",
command="exit 1" <key> (an older line of the same key replaced). Verified with a user-mode /usr/sbin/sshd (OpenSSH, macOS): the
tunnel works with only that key, a command / sftp / a forward to another port are refused; `restrict` alone still ran commands,
hence command="exit 1" (valid in sh, cmd and PowerShell). The real ssh called the askpass (sshd logged "Failed password": a
non-root sshd cannot check passwords, so a password sign-in itself is unverified). app.json machines paired / pairedPort; Status
paired, rePair (the port changed since): actions offer "pair" (Set up access) on failed / rePair and drop "start" when paired.
This computer (GET /api/machines "here", POST /api/machines/here/ssh 202): listening = a dial to 127.0.0.1:22; EnableSSH in the
background: macOS osascript "with administrator privileges" launchctl enable + bootstrap com.openssh.sshd (on failure opens System
Settings > Sharing), Windows Start-Process -Verb RunAs PowerShell (hidden): OpenSSH.Server capability, sshd automatic + started, firewall
rule; the elevated script writes "step: ..." / "done" / "error: <message>" to a temp file that HobStack reads every 500 ms (parseEnableLog),
so Here.step shows the current step and a failure shows Windows' own message; DELETE /api/machines/here/ssh (Stop waiting, StopEnableSSH)
cancels the wait (the elevated install may still finish); each result goes to hobstack.log. Turn off SSH (POST /api/machines/here/ssh/off,
DisableSSH, after a confirm; the same switchSSH path): macOS launchctl bootout + disable com.openssh.sshd, Windows Stop-Service sshd +
StartupType Disabled (OpenSSH Server and the firewall rule stay); Here.disabling. Linux: the distro's command to copy (linuxSSHCommand). Addresses: up non-loopback IPv4 labelled by interface (addrLabel): Local network (Wi-Fi / Ethernet, macOS bridge0), Tailscale (100.64.0.0/10), VPN (point-to-point, utun / wg / tun / tap, a Windows name with WireGuard / VPN), else the interface's name, in that order; VM / container networks (bridge*, vmnet, docker0, br-, veth, virbr, vEthernet, VirtualBox...) hidden. UI: the Add form's optional password (add, then pair), the row's Set up access form, the box "Let other
computers connect to this one" (Turn on SSH, user@address with Copy, the port from location.port when not 7777). Unverified:
EnableSSH on macOS 15 / Windows, the password sign-in on a real sshd, Windows ssh.exe with SSH_ASKPASS. Start HobStack there on Windows (start_remote.go windowsStart): a one-off Task Scheduler task starts the installed exe in the signed-in user's session (a child of sshd would end with the connection), deleted at once; offered on every noapp row, signs in with the user's own keys, only for port 7777. The tunnel offers HobStack's key only for a port it was installed for (keyArgs / pairedPorts: sshd takes the first key it knows, and this one opens nothing else); Pair keeps the ports of the computer's other rows. Before each ssh start the tunnel checks its local port (portFree): ssh binds it only after reaching the machine, so a probe would take another program on it (a second HobStack) for the machine; a busy port moves to a free one, saved in app.json (Manager.movePort, logged). A remote project tab keeps its last name (localStorage "hobstack-remote-tab-info"); after a start, while its machine has not answered (2 min), it shows that name (or "Connecting…") with a spinner (.ptab.connecting) and its projects are asked again every 3 s, then fades (.ptab.offline, "<machine> is not connected"). The Projects page's categories follow the location filter (machines-logic categoryOptions). Inside another machine's frame (embed.js EMBEDDED) the project's row 1 is hidden, so ui.projectTopbar moves the team box (the root lead's chip that opens the chat, Start / Stop team) to row 2, before Open / Settings / + Task.
