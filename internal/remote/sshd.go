package remote

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"os/user"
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
	h.Enabling, h.Error = m.enabling, m.enableErr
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

// addresses: this computer's IPv4 addresses on interfaces that are up (no loopback, no link-local), the local network
// first, then Tailscale (100.64.0.0/10), then the rest.
func addresses() []Address {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	_, tailnet, _ := net.ParseCIDR("100.64.0.0/10")
	var out []Address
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
			label := in.Name
			switch {
			case tailnet.Contains(n.IP):
				label = "Tailscale"
			case n.IP.IsPrivate():
				label = "Local network"
			}
			out = append(out, Address{IP: n.IP.String(), Label: label})
		}
	}
	rank := func(a Address) int {
		return map[string]int{"Local network": 0, "Tailscale": 1}[a.Label] + boolInt(a.Label != "Local network" && a.Label != "Tailscale")*2
	}
	slices.SortStableFunc(out, func(a, b Address) int { return rank(a) - rank(b) })
	return out
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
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

// EnableSSH turns on this computer's SSH server in the background (macOS: Remote Login through the system's admin
// prompt; Windows: OpenSSH Server installed and started through the UAC prompt). OnChange tells the UI at the end.
func (m *Manager) EnableSSH() error {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		return errors.New("on this system, run the command shown in a terminal")
	}
	m.mu.Lock()
	if m.enabling {
		m.mu.Unlock()
		return ErrBusy
	}
	m.enabling, m.enableErr = true, ""
	m.mu.Unlock()
	m.changed()
	go func() {
		err := enableSSH()
		if err == nil && !waitListening(20*time.Second) {
			err = errors.New("SSH did not start")
		}
		if err != nil && runtime.GOOS == "darwin" {
			// the command can be refused on newer macOS: the switch in System Settings always works
			exec.Command("open", "x-apple.systempreferences:com.apple.Sharing-Settings.extension").Run()
			err = errors.New(err.Error() + ". Turn on Remote Login in System Settings → General → Sharing (opened for you)")
		}
		m.mu.Lock()
		m.enabling = false
		if err != nil {
			m.enableErr = err.Error()
		}
		m.mu.Unlock()
		m.changed()
	}()
	return nil
}

func waitListening(d time.Duration) bool {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(500 * time.Millisecond) {
		if listening("127.0.0.1:22") {
			return true
		}
	}
	return false
}

// macEnable: Remote Login is the launchd job com.openssh.sshd; enabling and loading it needs an admin.
const macEnable = `do shell script "/bin/launchctl enable system/com.openssh.sshd; /bin/launchctl bootstrap system /System/Library/LaunchDaemons/ssh.plist 2>/dev/null; exit 0" with administrator privileges with prompt "HobStack wants to turn on Remote Login (SSH), so your other computers can open this HobStack."`

// windowsEnable runs elevated: the OpenSSH Server capability, the service on automatic start, the firewall rule
// (the capability adds one; made here if it is missing).
const windowsEnable = `$ErrorActionPreference = 'Stop'
$cap = Get-WindowsCapability -Online -Name 'OpenSSH.Server*' | Select-Object -First 1
if ($cap.State -ne 'Installed') { Add-WindowsCapability -Online -Name $cap.Name | Out-Null }
Set-Service -Name sshd -StartupType Automatic
Start-Service sshd
if (-not (Get-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -ErrorAction SilentlyContinue)) {
  New-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -DisplayName 'OpenSSH Server (sshd)' -Enabled True -Direction Inbound -Protocol TCP -Action Allow -LocalPort 22 | Out-Null
}
`

func enableSSH() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute) // installing the capability takes minutes
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.CommandContext(ctx, "osascript", "-e", macEnable)
	} else {
		// Start-Process -Verb RunAs shows the UAC prompt; -Wait so the result is known
		inner := strings.TrimPrefix(encodedPowerShell(windowsEnable), "powershell ")
		outer := "$p = Start-Process powershell -Verb RunAs -Wait -PassThru -WindowStyle Hidden -ArgumentList '" + inner + "'; exit $p.ExitCode"
		cmd = exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", outer)
	}
	setProcessGroup(cmd)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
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
