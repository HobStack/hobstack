package remote

import (
	"errors"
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
