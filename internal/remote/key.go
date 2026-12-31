package remote

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"hobstack/internal/appprefs"
)

// HobStack's own SSH key: made once in <data>/ssh/, installed on a machine with the user's password (used once, never
// saved), and restricted there to the tunnel: the authorized_keys line allows only a forward to that machine's HobStack
// port and forces "exit 1" for any command, shell or subsystem (verified with OpenSSH 9: a command, sftp and a forward to
// another port are refused). "exit 1" is valid in sh, cmd and PowerShell, the shells sshd may use.

// ErrPassword: the machine refused the password (or does not take passwords over SSH).
var ErrPassword = errors.New("the password was not accepted (or that account does not allow passwords over SSH)")

func (m *Manager) keyPath() string { return filepath.Join(m.root, "ssh", "id_ed25519") }

// keyArgs: HobStack's own key, only for a port it was installed for on that computer. sshd takes the first key it knows, and
// this one opens nothing else: offered for another port, it would shut out the user's own keys, which reach every port.
func (m *Manager) keyArgs(mc appprefs.Machine) []string {
	if _, err := os.Stat(m.keyPath()); err != nil || !slices.Contains(m.pairedPorts(mc.Target, ""), remotePort(mc)) {
		return nil
	}
	return []string{"-i", m.keyPath()}
}

// pairedPorts: the ports HobStack's key was installed for on the computer (it may have several HobStacks, each with its row).
// but: a row left out, by its id.
func (m *Manager) pairedPorts(target, but string) []int {
	var out []int
	for _, mc := range appprefs.Load(m.root).Machines {
		if !mc.Paired || mc.Target != target || mc.ID == but {
			continue
		}
		p := mc.PairedPort
		if p == 0 {
			p = remotePort(mc)
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// ensureKey makes the key on first use, with ssh-keygen next to ssh, and returns the public key line.
func (m *Manager) ensureKey() (string, error) {
	pub := m.keyPath() + ".pub"
	if b, err := os.ReadFile(pub); err == nil {
		return strings.TrimSpace(string(b)), nil
	}
	if err := os.MkdirAll(filepath.Dir(m.keyPath()), 0o700); err != nil {
		return "", err
	}
	host, _ := os.Hostname()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, m.keygen(), "-q", "-t", "ed25519", "-N", "", "-C", "hobstack@"+safeComment(host), "-f", m.keyPath())
	setProcessGroup(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("could not make an SSH key: %s", strings.TrimSpace(string(out)+" "+err.Error()))
	}
	b, err := os.ReadFile(pub)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

// keygen: ssh-keygen from the same folder as ssh (OpenSSH ships both), else from PATH.
func (m *Manager) keygen() string {
	name := "ssh-keygen"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if m.ssh != "" {
		if p := filepath.Join(filepath.Dir(m.ssh), name); fileExists(p) {
			return p
		}
	}
	if p, err := exec.LookPath("ssh-keygen"); err == nil {
		return p
	}
	return name
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// safeComment keeps a hostname usable inside the key's comment.
func safeComment(s string) string {
	s = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '.' {
			return r
		}
		return -1
	}, s)
	if s == "" {
		return "computer"
	}
	return s
}

// authorizedLine: the line that goes into the machine's authorized_keys: the key may only open the tunnel to the ports.
func authorizedLine(pub string, ports ...int) string {
	open := ""
	for _, p := range ports {
		open += fmt.Sprintf(`permitopen="127.0.0.1:%d",`, p)
	}
	return `restrict,port-forwarding,` + open + `command="exit 1" ` + pub
}

// keyBody: the base64 part of a public key line, which identifies it in authorized_keys.
func keyBody(pub string) string {
	f := strings.Fields(pub)
	if len(f) < 2 {
		return ""
	}
	return f[1]
}

// unixInstall: a POSIX sh script that puts the line in ~/.ssh/authorized_keys (an older line of the same key replaced).
func unixInstall(line, body string) string {
	return `umask 077
mkdir -p "$HOME/.ssh" && touch "$HOME/.ssh/authorized_keys" || exit 3
f="$HOME/.ssh/authorized_keys"
grep -vF '` + body + `' "$f" > "$f.hobstack" ; printf '%s\n' '` + line + `' >> "$f.hobstack" && mv "$f.hobstack" "$f" || exit 3
chmod 700 "$HOME/.ssh"; chmod 600 "$f"
echo installed
`
}

// windowsInstall: the same in PowerShell. Accounts in the Administrators group are read by Windows' sshd from
// %ProgramData%\ssh\administrators_authorized_keys, which must be owned by Administrators / SYSTEM only.
func windowsInstall(line, body string) string {
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	return `$ErrorActionPreference = 'Stop'
$line = ` + q(line) + `
$body = ` + q(body) + `
$id = [Security.Principal.WindowsIdentity]::GetCurrent()
$admin = (New-Object Security.Principal.WindowsPrincipal $id).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if ($admin) { $f = Join-Path $env:ProgramData 'ssh\administrators_authorized_keys' }
else { $d = Join-Path $env:USERPROFILE '.ssh'; New-Item -ItemType Directory -Force -Path $d | Out-Null; $f = Join-Path $d 'authorized_keys' }
$keep = @()
if (Test-Path $f) { $keep = @(Get-Content -Path $f | Where-Object { $_ -notlike "*$body*" }) }
Set-Content -Path $f -Value ($keep + $line) -Encoding ascii
if ($admin) { icacls $f /inheritance:r /grant '*S-1-5-32-544:F' /grant '*S-1-5-18:F' | Out-Null }
Write-Output installed
`
}

// encodedPowerShell: a script as powershell -EncodedCommand (UTF-16LE base64), so no shell quoting is involved.
func encodedPowerShell(script string) string {
	u := utf16.Encode([]rune(script))
	b := make([]byte, len(u)*2)
	for i, c := range u {
		b[2*i], b[2*i+1] = byte(c), byte(c>>8)
	}
	return "powershell -NoProfile -NonInteractive -EncodedCommand " + base64.StdEncoding.EncodeToString(b)
}

// Pair installs HobStack's key on the machine, restricted to the tunnel, and reconnects it. With a password, ssh
// signs in with it (through `hobstack` as SSH_ASKPASS: the password stays in memory and in that child's environment);
// without one, with the user's own keys. A host seen for the first time is accepted (accept-new) and remembered.
func (m *Manager) Pair(id, password string) error {
	mc, ok := m.machine(id)
	if !ok {
		return ErrNotFound
	}
	if m.ssh == "" {
		return ErrNoSSH
	}
	pub, err := m.ensureKey()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	unix, err := m.isUnix(ctx, mc.Target, password)
	if err != nil {
		return err // not signed in (wrong password, no route, ...): the same would happen below
	}
	// one line per key there: it keeps the ports of the computer's other rows
	ports := []int{remotePort(mc)}
	for _, p := range m.pairedPorts(mc.Target, mc.ID) {
		if p != ports[0] {
			ports = append(ports, p)
		}
	}
	line := authorizedLine(pub, ports...)
	var out string
	if unix {
		out, err = m.pairSSH(ctx, mc.Target, password, "sh -s", unixInstall(line, keyBody(pub)))
	} else {
		out, err = m.pairSSH(ctx, mc.Target, password, encodedPowerShell(windowsInstall(line, keyBody(pub))), "")
	}
	if err != nil {
		return err
	}
	if !strings.Contains(out, "installed") {
		return errors.New("the key was not installed there: " + lastLine(out))
	}
	err = appprefs.Update(m.root, func(p *appprefs.Prefs) {
		for i := range p.Machines {
			if p.Machines[i].ID == id {
				p.Machines[i].Paired, p.Machines[i].PairedPort = true, remotePort(mc)
			}
		}
	})
	if err != nil {
		return err
	}
	m.Disconnect(id)
	m.Connect(id)
	m.changed()
	return nil
}

// pairSSH runs one command on the machine for Pair and returns its output.
func (m *Manager) pairSSH(ctx context.Context, target, password, command, stdin string) (string, error) {
	args := []string{"-T", "-o", "StrictHostKeyChecking=accept-new", "-o", "ConnectTimeout=10"}
	if password != "" {
		args = append(args, "-o", "BatchMode=no", "-o", "PubkeyAuthentication=no",
			"-o", "PreferredAuthentications=keyboard-interactive,password", "-o", "NumberOfPasswordPrompts=1")
	} else {
		args = append(args, "-o", "BatchMode=yes")
	}
	cmd := exec.CommandContext(ctx, m.ssh, append(args, "--", target, command)...)
	detachTerminal(cmd)
	if password != "" {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		// SSH_ASKPASS_REQUIRE=force: OpenSSH 8.4+; DISPLAY for older ones, which ask only without a terminal
		cmd.Env = append(os.Environ(), "SSH_ASKPASS="+exe, "SSH_ASKPASS_REQUIRE=force", askPassEnv+"=1", askPassSecret+"="+password)
		if os.Getenv("DISPLAY") == "" {
			cmd.Env = append(cmd.Env, "DISPLAY=hobstack:0")
		}
	}
	cmd.Stdin = strings.NewReader(stdin)
	var stdout strings.Builder
	errs := &tail{}
	cmd.Stdout, cmd.Stderr = &stdout, errs
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", fmt.Errorf("%s did not answer in time: %w", target, context.DeadlineExceeded)
	}
	if err != nil {
		msg := lastLine(errs.String())
		if strings.Contains(strings.ToLower(msg), "permission denied") {
			if password == "" {
				return "", errKeysRefused
			}
			return "", ErrPassword
		}
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() != 255 {
			// ssh signed in and the command failed there (255 = ssh's own failure)
			return stdout.String(), fmt.Errorf("%w: %s", errRemoteCommand, firstNonEmpty(msg, stdout.String(), err.Error()))
		}
		if msg == "" {
			msg = err.Error()
		}
		if h := sshHint(msg, target); h != "" && !strings.Contains(msg, "Permission") {
			msg += " (" + h + ")"
		}
		return "", errors.New(msg)
	}
	return stdout.String(), nil
}

var (
	errRemoteCommand = errors.New("the command failed on that computer")
	errKeysRefused   = errors.New("sign-in with your SSH keys was refused: type the password of your account on that computer")
)

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if l := lastLine(v); l != "" {
			return l
		}
	}
	return ""
}

// The askpass side: ssh runs this same binary with the prompt as its argument; main calls AskPass first thing when
// askPassEnv is set, and it prints the password. Nothing else of HobStack starts in that process.
const (
	askPassEnv    = "HOBSTACK_ASKPASS"
	askPassSecret = "HOBSTACK_ASKPASS_SECRET"
)

// IsAskPass: this process was started by ssh to read the password.
func IsAskPass() bool { return os.Getenv(askPassEnv) == "1" }

// AskPass prints the password for ssh. A host key question gets "no": Pair accepts only new hosts (accept-new),
// never a changed key.
func AskPass() {
	prompt := strings.ToLower(strings.Join(os.Args[1:], " "))
	if strings.Contains(prompt, "yes/no") || strings.Contains(prompt, "fingerprint") {
		fmt.Println("no")
		return
	}
	fmt.Println(os.Getenv(askPassSecret))
}
