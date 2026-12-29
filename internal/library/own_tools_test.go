package library

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"hobstack/internal/store"
)

func toolDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestToolTest(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "secret")
	t.Setenv("GITEA_TOKEN", "secret")
	run := "echo hi $1\n"
	ok := toolDir(t, map[string]string{"run.sh": run, "test.sh": `[ -z "$CLAUDE_CODE_OAUTH_TOKEN$GITEA_TOKEN" ] && touch made && [ "$(sh run.sh you)" = "hi you" ]`})
	if err := TestTool(ok); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ok, "made")); err == nil {
		t.Fatal("the test wrote in the tool's own folder")
	}
	var ue UserError
	if err := TestTool(toolDir(t, map[string]string{"run.sh": run})); !errors.As(err, &ue) || !strings.Contains(err.Error(), "needs test.sh") {
		t.Fatalf("no test: %v", err)
	}
	if err := TestTool(toolDir(t, map[string]string{"test.sh": "echo it broke; exit 3"})); !errors.As(err, &ue) || !strings.Contains(err.Error(), "it broke") {
		t.Fatalf("failing: %v", err)
	}
	was := toolTestTime
	toolTestTime = 300 * time.Millisecond
	defer func() { toolTestTime = was }()
	if err := TestTool(toolDir(t, map[string]string{"test.sh": "echo start; sleep 20"})); !errors.As(err, &ue) || !strings.Contains(err.Error(), "did not end") {
		t.Fatalf("endless: %v", err)
	}
}

func TestRisksOnlyWhatIsNew(t *testing.T) {
	rules := []store.CommandRule{{Prefix: "git push", Mode: store.CmdAsk}, {Prefix: "rm -rf", Mode: store.CmdAsk}, {Prefix: "sudo", Mode: store.CmdBlock}, {Prefix: "git status", Mode: store.CmdAllow}}
	for text, want := range map[string]string{
		"git status\necho done\n":                   "",
		"# git push is not done here\ncurl_ok=1\n":  "",
		"git -C x push origin main\n":               `"git push"`,
		`subprocess.run(["rm", "-rf", path])`:       `"rm -rf"`,
		"FOO=1 sudo systemctl restart x\n":          `"sudo", which your command rules block`,
		"curl https://api.example.com/v1\n":         "It connects to api.example.com",
		"echo x | nc 10.0.0.1 80\n":                 "It uses the network",
		"curl \\\n  http://127.0.0.1:8080/health\n": "It uses the network",
		"open('http://localhost:80')\n":             "",
		"\x00\x01binary":                            "is not text",
	} {
		got, err := Risks("", toolDir(t, map[string]string{"run": text}), rules)
		if err != nil {
			t.Fatal(err)
		}
		if s := strings.Join(got, "; "); (want == "") != (s == "") || !strings.Contains(s, want) {
			t.Errorf("%q: got %q, want %q", text, s, want)
		}
	}
	old := toolDir(t, map[string]string{"run": "git push\ncurl https://a.example\n"})
	same := toolDir(t, map[string]string{"run": "echo better\ngit push\ncurl https://a.example/other\n"})
	if got, _ := Risks(old, same, rules); len(got) != 0 {
		t.Errorf("nothing new: %v", got)
	}
	more := toolDir(t, map[string]string{"run": "git push\ncurl https://b.example\n"})
	if got, _ := Risks(old, more, rules); len(got) != 1 || !strings.Contains(got[0], "b.example") {
		t.Errorf("a new host: %v", got)
	}
}

func TestToolUpdateAndBack(t *testing.T) {
	st, lib, _ := newEnv(t)
	p, pinned := project(t, st), project(t, st)
	it := store.LibraryItem{Kind: store.KindTool, Name: "hi", Description: "old", Status: store.ItemProposed, Entry: "run.sh", SourceProjectID: p.ID}
	if err := st.AddLibraryItem(&it); err != nil {
		t.Fatal(err)
	}
	src := toolDir(t, map[string]string{"run.sh": "echo 1", "test.sh": "exit 0"})
	if _, _, _, err := lib.CopyProposal(it.ID, src, []string{"run.sh", "test.sh"}); err != nil {
		t.Fatal(err)
	}
	v1, err := lib.Publish(it.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	st.Install(p.ID, it.ID, v1.ID)
	update := func(text string, base int64) (store.LibraryVersion, error) {
		os.WriteFile(filepath.Join(src, "run.sh"), []byte(text), 0o755)
		dir, _, _, err := lib.CopyStaged(store.KindTool, src, []string{"run.sh", "test.sh"})
		if err != nil {
			t.Fatal(err)
		}
		return lib.PublishToolUpdate(store.ToolUpdate{ItemID: it.ID, Base: base, Description: "new", Needs: []string{"network"}, Dir: dir})
	}
	v2, err := update("echo 2", v1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := update("echo 3", v1.ID); !errors.Is(err, ErrMoved) {
		t.Fatalf("made from an old version: %v", err)
	}
	in := func(pid int64) int64 {
		list, _ := st.EffectiveInstalls(pid)
		for _, x := range list {
			if x.ItemID == it.ID {
				return x.VersionID
			}
		}
		return 0
	}
	if got, _ := st.GetLibraryItem(it.ID); in(p.ID) != v2.ID || got.Description != "new" || len(got.Needs) != 1 {
		t.Fatalf("install %d, item %+v", in(p.ID), got)
	}
	st.Install(pinned.ID, it.ID, v1.ID) // stays on the version it was put on
	back, err := lib.GoBack(it.ID, v1.ID)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(back.Dir, "run.sh"))
	if string(data) != "echo 1" || back.ID == v1.ID || in(p.ID) != back.ID || in(pinned.ID) != v1.ID || !strings.Contains(back.Note, v1.Version) {
		t.Fatalf("back: %q %+v", data, back)
	}
	if _, err := lib.GoBack(it.ID, back.ID); !errors.Is(err, ErrStatus) {
		t.Fatalf("the one in use: %v", err)
	}
}
