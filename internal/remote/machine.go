// Package remote opens other machines' HobStack through an SSH tunnel (`ssh -L`), using the system ssh client.
// The remote HobStack stays on its own 127.0.0.1; whoever can SSH into the machine can already reach it,
// so SSH is the only security boundary. Spec: docs/superpowers/specs/2026-12-21-hobstack-remote-access-design.md
package remote

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
	"unicode/utf8"

	"hobstack/internal/appprefs"
)

const (
	DefaultRemotePort = 7777
	FirstLocalPort    = 7801 // the local ports of the tunnels start here
	MaxMachines       = 20
)

// States of a machine's tunnel.
const (
	StateOff        = "off"        // not connected (never, or disconnected by the user)
	StateConnecting = "connecting" // ssh started, waiting for the remote HobStack to answer
	StateConnected  = "connected"  // the remote HobStack answers through the tunnel
	StateNoApp      = "noapp"      // the tunnel is up but nothing answers there: HobStack is not running
	StateFailed     = "failed"     // ssh exited or the port is not a HobStack; a reconnect is scheduled
)

// InputError: a validation problem; the message reaches the UI as is.
type InputError string

func (e InputError) Error() string { return string(e) }

// Input: what the user fills in for a machine.
type Input struct {
	Name       string `json:"name"`
	Target     string `json:"target"`
	RemotePort int    `json:"remotePort"`
	Auto       *bool  `json:"auto"`
}

// Clean trims the fields and returns every problem in one error.
func (in *Input) Clean() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Target = strings.TrimSpace(in.Target)
	var bad []string
	if n := utf8.RuneCountInString(in.Name); n == 0 || n > 40 {
		bad = append(bad, "Name: 1-40 characters")
	}
	switch {
	case in.Target == "" || len(in.Target) > 200:
		bad = append(bad, "SSH target: 1-200 characters")
	case strings.HasPrefix(in.Target, "-"):
		// it is an argument of ssh: "-oProxyCommand=..." would run a command
		bad = append(bad, "SSH target: cannot start with \"-\"")
	case strings.ContainsAny(in.Target, " \t\r\n\"'`$;|&<>\\"):
		bad = append(bad, "SSH target: user@host or a Host from ~/.ssh/config, without spaces or quotes")
	}
	if in.RemotePort < 0 || in.RemotePort > 65535 {
		bad = append(bad, "Remote port: 1-65535")
	}
	if len(bad) > 0 {
		return InputError(strings.Join(bad, "; "))
	}
	return nil
}

func newID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func remotePort(m appprefs.Machine) int {
	if m.RemotePort == 0 {
		return DefaultRemotePort
	}
	return m.RemotePort
}

// sshArgs: the arguments of the tunnel. BatchMode: HobStack cannot answer a password, so that fails with ssh's own
// message. accept-new: a host seen for the first time is remembered in known_hosts (no terminal step); a host whose
// key changed is still refused. ExitOnForwardFailure: a busy local port ends ssh at once.
func sshArgs(target string, local, remote int) []string {
	return []string{
		"-N", "-T",
		"-o", "BatchMode=yes",
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
		"-o", "ConnectTimeout=10",
		"-L", fmt.Sprintf("127.0.0.1:%d:127.0.0.1:%d", local, remote),
		"--", target,
	}
}

const maxBackoff = 10 * time.Minute

// backoff: the wait before the n-th reconnect (n from 1): 2 s doubling, at most 10 min (a computer that is off
// for days; Wake does not wait).
func backoff(n int) time.Duration {
	d := 2 * time.Second
	for i := 1; i < n && d < maxBackoff; i++ {
		d *= 2
	}
	return min(d, maxBackoff)
}

// pickPort: the first port from FirstLocalPort that is not taken by another machine and is free now.
func pickPort(taken map[int]bool, free func(int) bool) (int, error) {
	for p := FirstLocalPort; p < FirstLocalPort+1000; p++ {
		if !taken[p] && free(p) {
			return p, nil
		}
	}
	return 0, errors.New("no free local port for the tunnel")
}

// portFree: nothing listens on 127.0.0.1:p.
func portFree(p int) bool {
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
	if err != nil {
		return false
	}
	l.Close()
	return true
}

// sshHint: a hint added to ssh's last error line for the failures the user fixes in a terminal.
func sshHint(line, target string) string {
	l := strings.ToLower(line)
	switch {
	case strings.Contains(l, "host key verification failed"):
		return fmt.Sprintf("its host key changed since the last connection; if that is expected, remove the old one with `ssh-keygen -R <host>` (the host of %s)", target)
	case strings.Contains(l, "permission denied"):
		return "use Set up access to install HobStack's key with your password once"
	case strings.Contains(l, "address already in use") || strings.Contains(l, "cannot listen to port"):
		return "the local port is taken by another program"
	}
	return ""
}

// lastLine: the last non-empty line of ssh's stderr (its error).
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			return l
		}
	}
	return ""
}
