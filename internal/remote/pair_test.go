package remote

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

// fakePair: ssh signing in with a password through SSH_ASKPASS, on a Unix machine whose home is REMOTE_FAKE_HOME.
func fakePair(args []string) {
	if os.Getenv("SSH_ASKPASS_REQUIRE") != "force" {
		fmt.Fprintln(os.Stderr, "no askpass")
		os.Exit(255)
	}
	ask := exec.Command(os.Getenv("SSH_ASKPASS"), "user@box's password: ")
	ask.Env = append(os.Environ(), "REMOTE_FAKE_SSH=") // the askpass run, not another fake ssh
	out, err := ask.Output()
	if err != nil || strings.TrimSpace(string(out)) != os.Getenv("REMOTE_FAKE_PASSWORD") {
		fmt.Fprintln(os.Stderr, "user@box: Permission denied (password,keyboard-interactive).")
		os.Exit(255)
	}
	switch args[len(args)-1] {
	case "uname -s":
		fmt.Println("Darwin")
	case "sh -s":
		sh := exec.Command("sh", "-s")
		sh.Env = append(os.Environ(), "HOME="+os.Getenv("REMOTE_FAKE_HOME"))
		sh.Stdin, sh.Stdout, sh.Stderr = os.Stdin, os.Stdout, os.Stderr
		if sh.Run() != nil {
			os.Exit(3)
		}
	default:
		os.Exit(127)
	}
	os.Exit(0)
}

func TestAuthorizedLine(t *testing.T) {
	pub := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample hobstack@laptop"
	want := `restrict,port-forwarding,permitopen="127.0.0.1:7777",command="exit 1" ` + pub
	if got := authorizedLine(pub, 7777); got != want {
		t.Fatalf("line = %s", got)
	}
	if keyBody(pub) != "AAAAC3NzaC1lZDI1NTE5AAAAIExample" || keyBody("x") != "" {
		t.Fatal("keyBody")
	}
}

// the sh install: adds the line once, keeps the other keys, replaces an older line of the same key
func TestUnixInstallScript(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".ssh"), 0o700)
	f := filepath.Join(home, ".ssh", "authorized_keys")
	os.WriteFile(f, []byte("ssh-rsa OTHER me@x\nrestrict ssh-ed25519 BODY old\n"), 0o644)
	line := authorizedLine("ssh-ed25519 BODY hobstack@a", 7777)
	run := func() string {
		cmd := exec.Command("sh", "-s")
		cmd.Env = append(os.Environ(), "HOME="+home)
		cmd.Stdin = strings.NewReader(unixInstall(line, "BODY"))
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v %s", err, out)
		}
		return string(out)
	}
	if !strings.Contains(run(), "installed") {
		t.Fatal("no installed")
	}
	run()
	b, _ := os.ReadFile(f)
	if string(b) != "ssh-rsa OTHER me@x\n"+line+"\n" {
		t.Fatalf("authorized_keys:\n%s", b)
	}
	if st, _ := os.Stat(f); st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode())
	}
}

func TestEncodedPowerShell(t *testing.T) {
	cmd := encodedPowerShell("Write-Output 'ă'")
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(cmd, "powershell -NoProfile -NonInteractive -EncodedCommand "))
	if err != nil || len(raw)%2 != 0 {
		t.Fatal(err)
	}
	u := make([]uint16, len(raw)/2)
	for i := range u {
		u[i] = uint16(raw[2*i]) | uint16(raw[2*i+1])<<8
	}
	if string(utf16.Decode(u)) != "Write-Output 'ă'" {
		t.Fatal("round trip")
	}
	if !strings.Contains(windowsInstall("a 'b'", "B"), "$line = 'a ''b'''") {
		t.Fatal("quote")
	}
}

func TestPairInstallsTheKey(t *testing.T) {
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh") // the pretend computer is a Mac
	}
	m := fakeManager(t, "pair")
	home := t.TempDir()
	t.Setenv("REMOTE_FAKE_HOME", home)
	t.Setenv("REMOTE_FAKE_PASSWORD", "s3cret pass")
	off := false
	st, err := m.Add(Input{Name: "Box", Target: "user@box", Auto: &off})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Pair(st.ID, "wrong"); err != ErrPassword {
		t.Fatalf("wrong password: %v", err)
	}
	if err := m.Pair(st.ID, "s3cret pass"); err != nil {
		t.Fatal(err)
	}
	m.Disconnect(st.ID)
	pub, _ := os.ReadFile(m.keyPath() + ".pub")
	b, _ := os.ReadFile(filepath.Join(home, ".ssh", "authorized_keys"))
	if !strings.Contains(string(b), `permitopen="127.0.0.1:7777",command="exit 1" `+strings.TrimSpace(string(pub))) {
		t.Fatalf("authorized_keys: %s", b)
	}
	got, _ := m.Get(st.ID)
	if !got.Paired || got.RePair {
		t.Fatalf("status %+v", got)
	}
	mc, _ := m.machine(st.ID)
	if a := m.keyArgs(mc); len(a) != 2 || a[1] != m.keyPath() {
		t.Fatalf("key args %v", a)
	}
	// a second HobStack on the same computer: the key is not offered for its port until it is set up for it, and then the
	// first one still works
	two, err := m.Add(Input{Name: "Box debug", Target: "user@box", RemotePort: 7779, Auto: &off})
	if err != nil {
		t.Fatal(err)
	}
	if mc, _ := m.machine(two.ID); m.keyArgs(mc) != nil {
		t.Fatal("the key is offered for a port it cannot open")
	}
	if err := m.Pair(two.ID, "s3cret pass"); err != nil {
		t.Fatal(err)
	}
	m.Disconnect(two.ID)
	b, _ = os.ReadFile(filepath.Join(home, ".ssh", "authorized_keys"))
	if !strings.Contains(string(b), `permitopen="127.0.0.1:7779",permitopen="127.0.0.1:7777",`) || strings.Count(string(b), "ssh-ed25519") != 1 {
		t.Fatalf("authorized_keys: %s", b)
	}
	// another port later: the key cannot reach it
	if _, err := m.Update(st.ID, Input{Name: "Box", Target: "user@box", RemotePort: 7778}); err != nil {
		t.Fatal(err)
	}
	if got, _ := m.Get(st.ID); !got.RePair {
		t.Fatal("rePair not set")
	}
}

func TestLinuxSSHCommand(t *testing.T) {
	if !strings.Contains(linuxSSHCommand("ubuntu debian"), "apt install") || !strings.Contains(linuxSSHCommand("fedora"), "dnf") {
		t.Fatal("linux command")
	}
	if !strings.Contains(linuxSSHCommand(""), "package manager") {
		t.Fatal("fallback")
	}
}
