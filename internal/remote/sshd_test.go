package remote

import (
	"errors"
	"net"
	"strings"
	"testing"
)

func TestParseEnableLog(t *testing.T) {
	step, errMsg, done := parseEnableLog("")
	if step != "" || errMsg != "" || done {
		t.Fatalf("empty: %q %q %v", step, errMsg, done)
	}
	// Add-Content -Encoding UTF8 starts the file with a BOM on Windows PowerShell 5; lines end in CRLF
	log := "\ufeffstep: Checking OpenSSH Server\r\nstep: Installing OpenSSH Server through Windows Update\r\n"
	if step, _, done = parseEnableLog(log); step != "Installing OpenSSH Server through Windows Update" || done {
		t.Fatalf("running: %q %v", step, done)
	}
	if _, errMsg, _ = parseEnableLog(log + "error: Access is denied.\r\n"); errMsg != "Access is denied." {
		t.Fatalf("error: %q", errMsg)
	}
	if _, errMsg, done = parseEnableLog(log + "step: Adding the firewall rule\r\ndone\r\n"); !done || errMsg != "" {
		t.Fatalf("done: %q %v", errMsg, done)
	}
}

func TestWindowsScriptQuotesTheLogPath(t *testing.T) {
	s := windowsScript(`C:\Users\o'neil\AppData\Local\Temp\hobstack-ssh-1.log`, true)
	if !strings.HasPrefix(s, `$log = 'C:\Users\o''neil\AppData\Local\Temp\hobstack-ssh-1.log'`+"\n") {
		t.Fatalf("first line: %q", strings.SplitN(s, "\n", 2)[0])
	}
	for _, want := range []string{"try {\n  Note 'step: Checking", "Note 'done'", "Note ('error: '", "Add-WindowsCapability", "Start-Service sshd"} {
		if !strings.Contains(s, want) {
			t.Errorf("script lacks %q", want)
		}
	}
	off := windowsScript(`C:\t.log`, false)
	if !strings.Contains(off, "Stop-Service sshd") || !strings.Contains(off, "StartupType Disabled") || strings.Contains(off, "Add-WindowsCapability") || strings.Contains(off, "%s") {
		t.Errorf("off script: %s", off)
	}
}

func TestEnableMessage(t *testing.T) {
	if m := enableMessage(errStopped, "windows", true); !strings.Contains(m, "may still finish") {
		t.Errorf("windows stop: %q", m)
	}
	if m := enableMessage(errors.New("Access is denied."), "windows", true); m != "Could not turn SSH on: Access is denied." {
		t.Errorf("failure: %q", m)
	}
	if m := enableMessage(errors.New("x"), "darwin", false); m != "Could not turn SSH off: x" {
		t.Errorf("off failure: %q", m)
	}
}

func TestStopEnableSSHWhenIdle(t *testing.T) {
	m := New(t.TempDir())
	m.StopEnableSSH() // nothing running: no panic, nothing set
	if h := m.Here(); h.Enabling || h.Error != "" || h.Step != "" {
		t.Fatalf("idle: %+v", h)
	}
}

func TestAddrLabel(t *testing.T) {
	up := net.FlagUp | net.FlagBroadcast
	p2p := net.FlagUp | net.FlagPointToPoint
	cases := []struct {
		goos, name string
		flags      net.Flags
		ip         string
		label      string
		show       bool
	}{
		{"darwin", "en0", up, "192.168.1.243", "Local network", true},
		{"darwin", "utun7", p2p, "10.1.0.6", "VPN", true},               // WireGuard
		{"darwin", "bridge100", up, "192.168.64.1", "", false},          // VMs / containers
		{"darwin", "bridge0", up, "169.254.0.0", "Local network", true}, // Thunderbolt Bridge: a cable
		{"darwin", "utun3", p2p, "100.101.5.6", "Tailscale", true},
		{"darwin", "vmnet8", up, "172.16.1.1", "", false},
		{"linux", "wlp2s0", up, "192.168.0.10", "Local network", true},
		{"linux", "wg0", p2p, "10.8.0.2", "VPN", true},
		{"linux", "docker0", up, "172.17.0.1", "", false},
		{"linux", "br-1a2b", up, "172.18.0.1", "", false},
		{"windows", "Wi-Fi", up, "192.168.1.7", "Local network", true},
		{"windows", "Ethernet 2", up, "192.168.2.7", "Local network", true},
		{"windows", "vEthernet (WSL (Hyper-V firewall))", up, "172.20.0.1", "", false},
		{"windows", "VirtualBox Host-Only Network", up, "192.168.56.1", "", false},
		{"windows", "WireGuard Tunnel: home", up, "10.1.0.8", "VPN", true},
		{"windows", "home", up, "10.1.0.9", "home", true}, // not recognised: shown with its name
	}
	for _, c := range cases {
		label, _, show := addrLabel(c.goos, c.name, c.flags, net.ParseIP(c.ip))
		if label != c.label || show != c.show {
			t.Errorf("%s %s: %q %v, want %q %v", c.goos, c.name, label, show, c.label, c.show)
		}
	}
	// the order: local network, Tailscale, VPN, the rest
	_, local, _ := addrLabel("darwin", "en0", up, net.ParseIP("192.168.1.2"))
	_, ts, _ := addrLabel("darwin", "utun3", p2p, net.ParseIP("100.100.1.1"))
	_, vpn, _ := addrLabel("darwin", "utun7", p2p, net.ParseIP("10.1.0.6"))
	_, other, _ := addrLabel("windows", "home", up, net.ParseIP("10.1.0.9"))
	if !(local < ts && ts < vpn && vpn < other) {
		t.Errorf("ranks %d %d %d %d", local, ts, vpn, other)
	}
}
