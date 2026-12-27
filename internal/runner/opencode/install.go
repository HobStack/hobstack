package opencode

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Official install (https://opencode.ai/docs/):
//   Unix:    curl -fsSL https://opencode.ai/v2/install | bash   → ~/.opencode/bin/opencode
//   Windows: PowerShell downloads the same official package and writes ~/.opencode/bin/opencode.exe
//            (the bash script needs Git Bash; Windows package managers are not supported).

const unixInstall = "curl -fsSL https://opencode.ai/v2/install | bash"

// WindowsInstallScript downloads the official Windows CLI into %USERPROFILE%\.opencode\bin.
// Kept as a named script so tests can check the destination and the download URLs.
const WindowsInstallScript = `$ErrorActionPreference = 'Stop'
$homeDir = $env:USERPROFILE
if (-not $homeDir) { $homeDir = $HOME }
$dest = Join-Path $homeDir '.opencode\bin'
New-Item -ItemType Directory -Force -Path $dest | Out-Null
$arch = 'x64'
if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64' -or $env:PROCESSOR_IDENTIFIER -like 'ARM*') { $arch = 'arm64' }
$target = "windows-$arch"
if ($arch -eq 'x64') {
  $avx2 = $false
  try {
    $avx2 = [bool](Add-Type -MemberDefinition '[DllImport("kernel32.dll")] public static extern bool IsProcessorFeaturePresent(int ProcessorFeature);' -Name Kernel32 -Namespace Win32 -PassThru)::IsProcessorFeaturePresent(40)
  } catch { $avx2 = $false }
  if (-not $avx2) { $target = "$target-baseline" }
}
Write-Host "Fetching latest OpenCode version..."
$meta = Invoke-RestMethod -Uri 'https://opencode.ai/update/api/latest/cli/npm'
$ver = [string]$meta.version
if (-not $ver) { throw 'Failed to fetch OpenCode version information' }
$pkg = "@opencode/cli-$target"
$file = "cli-$target-$ver.tgz"
$url = "https://registry.npmjs.org/$pkg/-/$file"
$tmp = Join-Path $env:TEMP ("opencode_install_" + [guid]::NewGuid().ToString())
New-Item -ItemType Directory -Force -Path $tmp | Out-Null
try {
  Write-Host "Downloading $url"
  $tgz = Join-Path $tmp $file
  Invoke-WebRequest -Uri $url -OutFile $tgz -UseBasicParsing
  tar -xzf $tgz -C $tmp
  $bin = Join-Path $tmp 'package\bin\opencode.exe'
  if (-not (Test-Path $bin)) { throw "opencode.exe missing from $pkg" }
  Copy-Item -Force $bin (Join-Path $dest 'opencode.exe')
  Write-Host "Installed OpenCode $ver to $(Join-Path $dest 'opencode.exe')"
} finally {
  Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
`

// InstallCommand returns the installer's command for the current system.
func InstallCommand() []string {
	if runtime.GOOS == "windows" {
		return []string{"powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", WindowsInstallScript}
	}
	return []string{"bash", "-c", unixInstall}
}

// InstallHint is the short command shown in the UI (the Windows PowerShell script is long).
func InstallHint() string {
	if runtime.GOOS == "windows" {
		return `powershell: download the official OpenCode CLI to %USERPROFILE%\.opencode\bin`
	}
	return unixInstall
}

// MaxLog: how many lines of the installer's output we keep.
const MaxLog = 300

// Installer runs the official installer only once at a time and keeps the output for the UI.
type Installer struct {
	mu      sync.Mutex
	running bool
	log     []string
	err     string
	done    bool
	cmd     func(ctx context.Context) *exec.Cmd // the tests give another command
}

func NewInstaller() *Installer {
	return &Installer{cmd: func(ctx context.Context) *exec.Cmd {
		c := InstallCommand()
		return exec.CommandContext(ctx, c[0], c[1:]...)
	}}
}

// SetCommand replaces the installer command (tests).
func (in *Installer) SetCommand(cmd func(ctx context.Context) *exec.Cmd) {
	in.cmd = cmd
}

// InstallState is what the UI sees.
type InstallState struct {
	Running bool     `json:"running"`
	Done    bool     `json:"done"`
	Error   string   `json:"error,omitempty"`
	Log     []string `json:"log"`
}

func (in *Installer) State() InstallState {
	in.mu.Lock()
	defer in.mu.Unlock()
	return InstallState{Running: in.running, Done: in.done, Error: in.err, Log: append([]string{}, in.log...)}
}

// ErrRunning: the installer is already running.
var ErrRunning = errors.New("the installer is already running")

// Start starts the installer in the background; onDone is called at the end (also on error).
func (in *Installer) Start(ctx context.Context, onDone func(error)) error {
	in.mu.Lock()
	if in.running {
		in.mu.Unlock()
		return ErrRunning
	}
	in.running, in.done, in.err, in.log = true, false, "", nil
	in.mu.Unlock()
	go func() {
		err := in.run(ctx)
		in.mu.Lock()
		in.running, in.done = false, true
		if err != nil {
			in.err = err.Error()
		}
		in.mu.Unlock()
		if onDone != nil {
			onDone(err)
		}
	}()
	return nil
}

func (in *Installer) add(line string) {
	line = strings.TrimRight(line, "\r")
	in.mu.Lock()
	in.log = append(in.log, line)
	if len(in.log) > MaxLog {
		in.log = in.log[len(in.log)-MaxLog:]
	}
	in.mu.Unlock()
}

func (in *Installer) run(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	cmd := in.cmd(ctx)
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		pw.Close()
		return fmt.Errorf("cannot start the installer: %w", err)
	}
	read := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			in.add(stripANSI(sc.Text()))
		}
		io.Copy(io.Discard, pr)
		close(read)
	}()
	err := cmd.Wait()
	pw.Close()
	<-read
	if err != nil {
		return fmt.Errorf("the installer failed: %w", err)
	}
	return nil
}

func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < '@' || s[j] > '~') {
				j++
			}
			i = j
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
