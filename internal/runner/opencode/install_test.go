package opencode

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestInstallCommand(t *testing.T) {
	c := InstallCommand()
	joined := strings.Join(c, " ")
	if runtime.GOOS == "windows" {
		if c[0] != "powershell" {
			t.Fatalf("Windows installer starts with %q", c[0])
		}
		if !strings.Contains(joined, ".opencode") || !strings.Contains(joined, "opencode.ai/update/api/latest/cli/npm") {
			t.Fatalf("Windows command: %s", joined)
		}
		if !strings.Contains(WindowsInstallScript, `Join-Path $dest 'opencode.exe'`) {
			t.Fatal("Windows script must write opencode.exe into ~/.opencode/bin")
		}
		return
	}
	if c[0] != "bash" || !strings.Contains(joined, "https://opencode.ai/v2/install") {
		t.Fatalf("Unix command: %v", c)
	}
	if !strings.Contains(InstallHint(), "https://opencode.ai/v2/install") {
		t.Fatalf("Unix hint: %s", InstallHint())
	}
}

func TestWindowsInstallScriptTargetsOfficialBin(t *testing.T) {
	for _, want := range []string{
		`.opencode\bin`,
		"https://opencode.ai/update/api/latest/cli/npm",
		"https://registry.npmjs.org/",
		"windows-",
		"opencode.exe",
		"baseline",
	} {
		if !strings.Contains(WindowsInstallScript, want) {
			t.Errorf("Windows script missing %q", want)
		}
	}
}

func TestStripANSI(t *testing.T) {
	if got := stripANSI("\x1b[32m✔\x1b[0m OpenCode installed"); got != "✔ OpenCode installed" {
		t.Fatalf("%q", got)
	}
}

func TestInstallerKeepsOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	in := NewInstaller()
	in.cmd = func(ctx context.Context) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", "echo downloading; echo '\x1b[32mdone\x1b[0m' >&2; exit 0")
	}
	done := make(chan error, 1)
	if err := in.Start(context.Background(), func(err error) { done <- err }); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("installer did not finish")
	}
	st := in.State()
	if st.Running || !st.Done || st.Error != "" || strings.Join(st.Log, "|") != "downloading|done" {
		t.Fatalf("state: %+v", st)
	}

	in.cmd = func(ctx context.Context) *exec.Cmd { return exec.CommandContext(ctx, "sh", "-c", "echo nope; exit 3") }
	in.Start(context.Background(), func(err error) { done <- err })
	if err := <-done; err == nil || !strings.Contains(in.State().Error, "failed") {
		t.Fatalf("failing installer: %v %+v", err, in.State())
	}
}

func TestInstallerAlreadyRunning(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	in := NewInstaller()
	in.cmd = func(ctx context.Context) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", "sleep 2")
	}
	if err := in.Start(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if err := in.Start(context.Background(), nil); err != ErrRunning {
		t.Fatalf("second start: %v", err)
	}
}
