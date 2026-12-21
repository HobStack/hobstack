package remote

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// startScript starts HobStack on a Unix remote (best effort): the macOS app when it is installed,
// otherwise the first hobstack binary found, in the background, without opening a window or a browser.
// The login profile is read first, since a non-interactive ssh session has a short PATH.
const startScript = `[ -f "$HOME/.profile" ] && . "$HOME/.profile" >/dev/null 2>&1
if [ "$(uname)" = Darwin ]; then
  for app in /Applications/HobStack.app "$HOME/Applications/HobStack.app"; do
    if [ -d "$app" ]; then open -g -a "$app" --args --no-open && echo started && exit 0; fi
  done
fi
for p in "$(command -v hobstack 2>/dev/null)" "$HOME/.local/bin/hobstack" /usr/local/bin/hobstack; do
  if [ -n "$p" ] && [ -x "$p" ]; then
    nohup "$p" --no-open >/dev/null 2>&1 </dev/null &
    echo started
    exit 0
  fi
done
echo "HobStack was not found there (not on PATH, not in ~/.local/bin)" >&2
exit 3
`

// StartThere starts HobStack on the machine over ssh; the tunnel's probe sees it within seconds.
func (m *Manager) StartThere(id string) error {
	mc, ok := m.machine(id)
	if !ok {
		return ErrNotFound
	}
	if m.ssh == "" {
		return ErrNoSSH
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, m.ssh, "-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "--", mc.Target, "sh -s")
	setProcessGroup(cmd)
	cmd.Stdin = strings.NewReader(startScript)
	errs := &tail{}
	cmd.Stderr = errs
	if err := cmd.Run(); err != nil {
		msg := lastLine(errs.String())
		if msg == "" {
			msg = err.Error()
		}
		if h := sshHint(msg, mc.Target); h != "" {
			msg += " (" + h + ")"
		}
		return errors.New(msg)
	}
	m.Connect(id) // a machine that was off gets its tunnel too
	return nil
}
