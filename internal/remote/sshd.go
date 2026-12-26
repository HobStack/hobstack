package remote

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// This computer as the machine others connect to: is its SSH server on, turn it on (one admin prompt), and the
// addresses to type on the other computer. Settings > Machines shows it as "Let other computers connect".

// Address: one way to reach this computer.
type Address struct {
	IP    string `json:"ip"`
	Label string `json:"label"` // Local network | Tailscale | <interface>
}

// Here: what Settings shows about this computer.
type Here struct {
	OS        string    `json:"os"`
	Listening bool      `json:"listening"`         // something answers on port 22
	Enabling  bool      `json:"enabling"`          // Turn on is running (an admin prompt may be open)
	Disabling bool      `json:"disabling"`         // Turn off is running
	Step      string    `json:"step,omitempty"`    // what Turn on is doing now
	Error     string    `json:"error,omitempty"`   // the last Turn on failure
	CanEnable bool      `json:"canEnable"`         // macOS / Windows: a button; Linux: Command
	Command   string    `json:"command,omitempty"` // Linux: what to run in a terminal
	User      string    `json:"user"`
	Host      string    `json:"host"`
	Addresses []Address `json:"addresses"`
}

// Here reports this computer's SSH state; the check is a connect to 127.0.0.1:22 (instant when closed).
func (m *Manager) Here() Here {
	h := Here{OS: runtime.GOOS, CanEnable: runtime.GOOS == "darwin" || runtime.GOOS == "windows", Addresses: addresses()}
	h.Listening = listening("127.0.0.1:22") || listening("[::1]:22")
	if runtime.GOOS == "linux" {
		h.Command = linuxSSHCommand(osRelease())
	}
	if u, err := user.Current(); err == nil {
		h.User = u.Username
		if i := strings.LastIndex(h.User, `\`); i >= 0 { // Windows: DOMAIN\name -> name
			h.User = h.User[i+1:]
		}
	}
	h.Host, _ = os.Hostname()
	m.mu.Lock()
	h.Enabling, h.Disabling = m.enabling && !m.enableOff, m.enabling && m.enableOff
	h.Error, h.Step = m.enableErr, m.enableStep
	m.mu.Unlock()
	return h
}

func listening(addr string) bool {
	c, err := net.DialTimeout("tcp", addr, 300*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// addresses: the IPv4 addresses another computer can use to reach this one, labelled by their network (addrLabel): the
// local network first, then Tailscale, then VPNs, then any interface not recognised (by its name). Loopback,
// link-local and the virtual networks of VMs and containers (only this computer reaches them) are left out.
func addresses() []Address {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	type ranked struct {
		Address
		rank int
	}
	var out []ranked
	for _, in := range ifs {
		if in.Flags&net.FlagUp == 0 || in.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := in.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || n.IP.IsLinkLocalUnicast() {
				continue
			}
			label, rank, show := addrLabel(runtime.GOOS, in.Name, in.Flags, n.IP)
			if show {
				out = append(out, ranked{Address{IP: n.IP.String(), Label: label}, rank})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b ranked) int { return a.rank - b.rank })
	list := make([]Address, len(out))
	for i, r := range out {
		list[i] = r.Address
	}
	return list
}

// The labels of addresses (Settings > Machines shows them next to user@address).
const (
	labelLocal     = "Local network"
	labelTailscale = "Tailscale"
	labelVPN       = "VPN"
)

// addrLabel names the network of one address from its interface: Tailscale by its range (100.64.0.0/10); the
// virtual networks of VMs and containers hidden (show = false); tunnels (point-to-point, wg / tun / tap, a Windows
// name with WireGuard or VPN) VPN; Wi-Fi and Ethernet the local network (macOS Thunderbolt Bridge, bridge0, too: a
// cable between two computers). Anything else keeps the interface's name, last, so nothing reachable is hidden by mistake.
func addrLabel(goos, name string, flags net.Flags, ip net.IP) (label string, rank int, show bool) {
	_, tailnet, _ := net.ParseCIDR("100.64.0.0/10")
	if tailnet.Contains(ip) {
		return labelTailscale, 1, true
	}
	n := strings.ToLower(name)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(n, w) {
				return true
			}
		}
		return false
	}
	prefix := func(ps ...string) bool {
		for _, p := range ps {
			if strings.HasPrefix(n, p) {
				return true
			}
		}
		return false
	}
	switch {
	case goos == "darwin" && n == "bridge0":
		return labelLocal, 0, true
	case prefix("bridge", "vmnet", "vnic", "docker", "br-", "veth", "virbr", "vboxnet", "lxc", "lxd", "podman", "cni", "flannel", "cali", "vethernet") ||
		has("virtualbox", "vmware", "hyper-v", "default switch", "(wsl"):
		return "", 0, false
	case flags&net.FlagPointToPoint != 0 || prefix("utun", "wg", "tun", "tap", "ppp", "ipsec") || has("wireguard", "vpn", "openvpn", "tailscale"):
		return labelVPN, 2, true
	case goos == "darwin" && prefix("en"),
		goos == "linux" && prefix("eth", "en", "wl"),
		goos == "windows" && prefix("wi-fi", "wifi", "ethernet", "wlan", "local area connection", "wireless"):
		return labelLocal, 0, true
	}
	return name, 3, true
}

// osRelease: the ID and ID_LIKE of /etc/os-release, lowercased ("ubuntu debian").
func osRelease() string {
	b, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return ""
	}
	var ids []string
	for _, l := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(l, "="); ok && (k == "ID" || k == "ID_LIKE") {
			ids = append(ids, strings.ToLower(strings.Trim(v, `"'`)))
		}
	}
	return strings.Join(ids, " ")
}

// linuxSSHCommand: installing and starting the SSH server needs root, which HobStack does not ask for on Linux: the
// user runs this in a terminal.
func linuxSSHCommand(ids string) string {
	has := func(s ...string) bool {
		for _, w := range strings.Fields(ids) {
			if slices.Contains(s, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("debian", "ubuntu"):
		return "sudo apt install -y openssh-server && sudo systemctl enable --now ssh"
	case has("fedora", "rhel", "centos"):
		return "sudo dnf install -y openssh-server && sudo systemctl enable --now sshd"
	case has("arch"):
		return "sudo pacman -S --needed openssh && sudo systemctl enable --now sshd"
	case has("opensuse", "suse"):
		return "sudo zypper install -y openssh && sudo systemctl enable --now sshd"
	}
	return "install openssh-server with your package manager, then: sudo systemctl enable --now sshd"
}

// ErrBusy: Turn on is already running.
var ErrBusy = errors.New("already turning SSH on")

// errStopped: the user pressed Stop waiting.
var errStopped = errors.New("stopped")

// EnableSSH turns on this computer's SSH server in the background (macOS: Remote Login through the system's admin
// prompt; Windows: OpenSSH Server installed and started through the UAC prompt). Each step is shown under "Turning SSH
// on" (Here.Step); OnChange tells the UI of every step and of the end. The result goes to hobstack.log.
func (m *Manager) EnableSSH() error { return m.switchSSH(true) }

// DisableSSH turns this computer's SSH server off the same way (macOS: Remote Login off; Windows: sshd stopped and
// disabled; OpenSSH Server stays installed, the firewall rule stays). Any SSH use of this computer stops, not only
// HobStack's.
func (m *Manager) DisableSSH() error { return m.switchSSH(false) }

func (m *Manager) switchSSH(on bool) error {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		return errors.New("on this system, run the command shown in a terminal")
	}
	verb := map[bool]string{true: "on", false: "off"}[on]
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute) // installing the capability takes minutes
	m.mu.Lock()
	if m.enabling {
		m.mu.Unlock()
		cancel()
		return ErrBusy
	}
	m.enabling, m.enableErr, m.enableStep, m.enableCancel, m.enableStop, m.enableOff = true, "", "", cancel, false, !on
	m.mu.Unlock()
	m.changed()
	go func() {
		defer cancel()
		err := switchSSH(ctx, on, m.setEnableStep)
		if err == nil {
			m.setEnableStep(map[bool]string{true: "Waiting for SSH to start", false: "Waiting for SSH to stop"}[on])
			if !waitListening(ctx, on, 20*time.Second) {
				err = errors.New(map[bool]string{true: "SSH did not start", false: "SSH is still on"}[on])
			}
		}
		m.mu.Lock()
		stopped := m.enableStop
		m.mu.Unlock()
		switch {
		case stopped:
			err = errStopped
		case err != nil && ctx.Err() == context.DeadlineExceeded:
			err = errors.New("no answer after 15 minutes")
		}
		if err != nil && !stopped && runtime.GOOS == "darwin" {
			// the command can be refused on newer macOS: the switch in System Settings always works
			exec.Command("open", "x-apple.systempreferences:com.apple.Sharing-Settings.extension").Run()
			err = errors.New(err.Error() + ". Turn " + verb + " Remote Login in System Settings → General → Sharing (opened for you)")
		}
		if err != nil {
			log.Printf("turn %s SSH: %v", verb, err)
		} else {
			log.Printf("turn %s SSH: done", verb)
		}
		m.mu.Lock()
		m.enabling, m.enableStep, m.enableCancel = false, "", nil
		m.enableErr = ""
		if err != nil {
			m.enableErr = enableMessage(err, runtime.GOOS, on)
		}
		m.mu.Unlock()
		m.changed()
	}()
	return nil
}

// StopEnableSSH stops waiting for Turn on / off (the Windows install may still finish on its own: the page shows SSH on then).
func (m *Manager) StopEnableSSH() {
	m.mu.Lock()
	cancel := m.enableCancel
	if m.enabling {
		m.enableStop = true
	}
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (m *Manager) setEnableStep(step string) {
	m.mu.Lock()
	same := m.enableStep == step || !m.enabling
	m.enableStep = step
	m.mu.Unlock()
	if !same {
		m.changed()
	}
}

// enableMessage: the line Settings shows for a failed Turn on / off.
func enableMessage(err error, goos string, on bool) string {
	switch {
	case errors.Is(err, errStopped) && goos == "windows":
		return "Stopped waiting. Windows may still finish in the background: if SSH turns " + map[bool]string{true: "on", false: "off"}[on] + ", this page shows it."
	case errors.Is(err, errStopped):
		return "Stopped waiting."
	}
	return "Could not turn SSH " + map[bool]string{true: "on", false: "off"}[on] + ": " + err.Error()
}

// waitListening: true once port 22 answers (want) or stops answering (!want), within d.
func waitListening(ctx context.Context, want bool, d time.Duration) bool {
	for end := time.Now().Add(d); time.Now().Before(end) && ctx.Err() == nil; time.Sleep(500 * time.Millisecond) {
		if listening("127.0.0.1:22") == want {
			return true
		}
	}
	return false
}

// macEnable: Remote Login is the launchd job com.openssh.sshd; enabling and loading it needs an admin.
const macEnable = `do shell script "/bin/launchctl enable system/com.openssh.sshd; /bin/launchctl bootstrap system /System/Library/LaunchDaemons/ssh.plist 2>/dev/null; exit 0" with administrator privileges with prompt "HobStack wants to turn on Remote Login (SSH), so your other computers can open this HobStack."`

// macDisable: Remote Login off: the job unloaded and disabled (it stays off after a restart).
const macDisable = `do shell script "/bin/launchctl bootout system/com.openssh.sshd 2>/dev/null; /bin/launchctl disable system/com.openssh.sshd; exit 0" with administrator privileges with prompt "HobStack wants to turn off Remote Login (SSH): other computers will no longer connect to this one."`

// windowsEnable runs elevated, in a hidden window: the OpenSSH Server capability, the service on automatic start, the
// firewall rule (the capability adds one; made here if it is missing). It writes its progress to $log, which HobStack
// reads while it waits: "step: <text>" before each step, then "done" or "error: <message>" (parseEnableLog). A log it
// cannot write (an admin account with another profile) only loses the progress.
const windowsEnable = `  Note 'step: Checking OpenSSH Server'
  $cap = Get-WindowsCapability -Online -Name 'OpenSSH.Server*' | Select-Object -First 1
  if (-not $cap) { throw 'this Windows does not offer OpenSSH Server (Settings > System > Optional features)' }
  if ($cap.State -ne 'Installed') {
    Note 'step: Installing OpenSSH Server through Windows Update (this can take several minutes)'
    $r = Add-WindowsCapability -Online -Name $cap.Name
    if ($r.RestartNeeded -and -not (Get-Service sshd -ErrorAction SilentlyContinue)) {
      throw 'Windows needs a restart to finish installing OpenSSH Server: restart, then press Turn on SSH again'
    }
  }
  Note 'step: Starting the SSH service'
  Set-Service -Name sshd -StartupType Automatic
  Start-Service sshd
  Note 'step: Adding the firewall rule'
  if (-not (Get-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -ErrorAction SilentlyContinue)) {
    New-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -DisplayName 'OpenSSH Server (sshd)' -Enabled True -Direction Inbound -Protocol TCP -Action Allow -LocalPort 22 | Out-Null
  }
`

// windowsDisable: sshd stopped and kept from starting again (OpenSSH Server and the firewall rule stay).
const windowsDisable = `  Note 'step: Stopping the SSH service'
  Stop-Service sshd
  Set-Service -Name sshd -StartupType Disabled
`

// windowsFrame wraps a body: $log, Note, errors as "error: <message>" and "done" at the end (parseEnableLog).
const windowsFrame = `$ErrorActionPreference = 'Stop'
function Note($s) { try { Add-Content -LiteralPath $log -Value $s -Encoding UTF8 -ErrorAction Stop } catch {} }
try {
%s  Note 'done'
} catch {
  Note ('error: ' + $_.Exception.Message)
  exit 1
}
`

// windowsScript: windowsEnable / windowsDisable in windowsFrame, with $log set to the progress file (a PowerShell
// single-quoted string).
func windowsScript(logPath string, on bool) string {
	body := windowsDisable
	if on {
		body = windowsEnable
	}
	return "$log = '" + strings.ReplaceAll(logPath, "'", "''") + "'\n" + strings.Replace(windowsFrame, "%s", body, 1)
}

// parseEnableLog reads windowsEnable's progress file: the last step, the error (if any) and whether it finished.
func parseEnableLog(s string) (step, errMsg string, done bool) {
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(strings.TrimPrefix(l, "\ufeff"))
		switch {
		case strings.HasPrefix(l, "step: "):
			step = strings.TrimPrefix(l, "step: ")
		case strings.HasPrefix(l, "error: "):
			errMsg = strings.TrimPrefix(l, "error: ")
		case l == "done":
			done = true
		}
	}
	return
}

// switchSSH runs the elevated command that turns SSH on or off, reporting its steps.
func switchSSH(ctx context.Context, on bool, step func(string)) error {
	if runtime.GOOS == "darwin" {
		step("Waiting for your administrator password")
		script := macDisable
		if on {
			script = macEnable
		}
		cmd := exec.CommandContext(ctx, "osascript", "-e", script)
		setProcessGroup(cmd)
		out, err := cmd.CombinedOutput()
		return cmdError(ctx, out, err)
	}
	logPath := filepath.Join(os.TempDir(), fmt.Sprintf("hobstack-ssh-%d.log", time.Now().UnixNano()))
	defer os.Remove(logPath)
	step("Waiting for you to allow the change (the Windows prompt)")
	// Start-Process -Verb RunAs shows the UAC prompt; -Wait so the result is known
	inner := strings.TrimPrefix(encodedPowerShell(windowsScript(logPath, on)), "powershell ")
	outer := "$p = Start-Process powershell -Verb RunAs -Wait -PassThru -WindowStyle Hidden -ArgumentList '" + inner + "'; exit $p.ExitCode"
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", outer)
	setProcessGroup(cmd)
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		return err
	}
	finished := make(chan error, 1)
	go func() { finished <- cmd.Wait() }()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-finished:
			b, _ := os.ReadFile(logPath)
			_, errMsg, done := parseEnableLog(string(b))
			switch {
			case errMsg != "":
				return errors.New(errMsg)
			case err == nil || done:
				return nil
			}
			return cmdError(ctx, []byte(out.String()), err)
		case <-tick.C:
			if b, err := os.ReadFile(logPath); err == nil {
				if s, _, _ := parseEnableLog(string(b)); s != "" {
					step(s)
				}
			}
		}
	}
}

// cmdError: nil, or the command's failure as one line ("cancelled" for a refused prompt).
func cmdError(ctx context.Context, out []byte, err error) error {
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	msg := lastLine(string(out))
	switch {
	case strings.Contains(msg, "-128") || strings.Contains(strings.ToLower(msg), "cancel"):
		return errors.New("cancelled")
	case msg == "":
		msg = err.Error()
	}
	return errors.New(msg)
}
