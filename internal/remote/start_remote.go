package remote

import (
	"context"
	"errors"
	"fmt"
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

// windowsStart: the same on Windows. What sshd starts there ends with the connection and has no desktop (no icon next to
// the clock), so a task of the Task Scheduler starts it in the session of the signed-in user, and is deleted at once.
// No time limit on the task (the default ends the program after 3 days), normal priority. It answers on stdout, since
// PowerShell writes its stderr as XML.
const windowsStart = `$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
try {
  $dirs = @((Get-ItemProperty 'HKCU:\Software\HobStack' -ErrorAction SilentlyContinue).InstallDir, "$env:LOCALAPPDATA\Programs\HobStack")
  $exe = $dirs | Where-Object { $_ } | ForEach-Object { Join-Path $_ 'hobstack.exe' } | Where-Object { Test-Path $_ } | Select-Object -First 1
  if (-not $exe) { $exe = (Get-Command hobstack.exe -ErrorAction SilentlyContinue).Source }
  if (-not $exe) { throw 'HobStack was not found there (not installed for this user, not on PATH)' }
  $me = [Security.Principal.WindowsIdentity]::GetCurrent().Name
  $name = 'HobStack start ' + [guid]::NewGuid().ToString('N')
  $act = New-ScheduledTaskAction -Execute $exe -Argument 'start --no-open' -WorkingDirectory (Split-Path $exe)
  $who = New-ScheduledTaskPrincipal -UserId $me -LogonType Interactive -RunLevel Limited
  $set = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -Priority 5
  Register-ScheduledTask -TaskName $name -Action $act -Principal $who -Settings $set | Out-Null
  $up = $false
  try {
    Start-ScheduledTask -TaskName $name
    for ($i = 0; $i -lt 20 -and -not $up; $i++) {
      Start-Sleep -Milliseconds 500
      $up = [bool](Get-Process hobstack -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $exe })
    }
  } finally { Unregister-ScheduledTask -TaskName $name -Confirm:$false }
  if (-not $up) { throw 'HobStack did not start: sign in to Windows on that computer first' }
  Write-Output 'started'
} catch { Write-Output ('error: ' + $_.Exception.Message); exit 3 }
`

// StartThere starts the installed HobStack on the machine over ssh, with the user's own keys (HobStack's key opens only the
// tunnel); the tunnel's probe sees it within seconds.
func (m *Manager) StartThere(id string) error {
	mc, ok := m.machine(id)
	if !ok {
		return ErrNotFound
	}
	if m.ssh == "" {
		return ErrNoSSH
	}
	if p := remotePort(mc); p != DefaultRemotePort {
		return fmt.Errorf("Start opens HobStack on port %d there, but this machine is set to port %d; start that one on its computer", DefaultRemotePort, p)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	unix, err := m.isUnix(ctx, mc.Target, "")
	if err == nil {
		command, script := "sh -s", startScript
		if !unix {
			command, script = encodedPowerShell(windowsStart), ""
		}
		var out string
		out, err = m.pairSSH(ctx, mc.Target, "", command, script)
		if _, why, ok := strings.Cut(out, "error: "); ok {
			err = errors.New(lastLine(why))
		}
	}
	if errors.Is(err, errKeysRefused) {
		return errors.New("starting it from here needs your own SSH key on that computer (HobStack's key only opens the tunnel); start HobStack there by hand")
	}
	if err != nil {
		return err
	}
	m.Connect(id) // a machine that was off gets its tunnel too
	return nil
}

// isUnix: which shell is there: `uname -s` answers on macOS / Linux / BSD; cmd and PowerShell fail on it, and with Git's
// tools on PATH it answers MINGW / MSYS / CYGWIN. The error is ssh's own (no route, not signed in).
func (m *Manager) isUnix(ctx context.Context, target, password string) (bool, error) {
	out, err := m.pairSSH(ctx, target, password, "uname -s", "")
	if errors.Is(err, errRemoteCommand) {
		return false, nil
	}
	out = strings.ToUpper(strings.TrimSpace(out))
	windows := out == "" || strings.HasPrefix(out, "MINGW") || strings.HasPrefix(out, "MSYS") || strings.HasPrefix(out, "CYGWIN")
	return err == nil && !windows, err
}
