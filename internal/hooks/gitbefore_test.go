package hooks

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hobstack/internal/gitcmd"
	"hobstack/internal/store"
)

// gitRepo makes a repo on branch feature-x with one commit and an origin (a bare repo), and returns it.
func gitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	bare, repo := filepath.Join(root, "remote.git"), filepath.Join(root, "repo")
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run(root, "init", "-q", "--bare", bare)
	os.MkdirAll(repo, 0o755)
	run(repo, "init", "-q", "-b", "feature-x")
	run(repo, "commit", "-q", "--allow-empty", "-m", "one")
	run(repo, "remote", "add", "origin", bare)
	return repo
}

func TestClaudeHooksGitBefore(t *testing.T) {
	dir := t.TempDir()
	fid := int64(3)
	rules := []store.Hook{
		{ID: 1, Event: store.HookGitBeforePush, Branch: "main", FolderID: &fid, Action: store.HookActionCommand, Text: "make test", Enabled: true},
		{ID: 2, Event: store.HookGitAfterPush, Action: store.HookActionCommand, Text: "x", Enabled: true},
		{ID: 3, Event: store.HookGitBeforeCommit, FolderID: new(int64), Action: store.HookActionCommand, Text: "y", Enabled: true}, // folder 0: gone
	}
	cmds, err := ClaudeHooks(dir, "/bin/hobstack", rules, map[int64]string{3: "/r/api"})
	if err != nil {
		t.Fatal(err)
	}
	if len(cmds) != 1 || cmds[0].Event != store.HookPreToolUse || cmds[0].Matcher != "Bash" || cmds[0].Timeout != 1800 {
		t.Fatalf("cmds = %+v", cmds)
	}
	var rd ruleData
	raw, _ := os.ReadFile(filepath.Join(dir, "1.json"))
	json.Unmarshal(raw, &rd)
	if rd.Event != store.HookGitBeforePush || rd.Branch != "main" || rd.Folder != "/r/api" {
		t.Fatalf("rule file = %+v", rd)
	}
}

func TestGitMatches(t *testing.T) {
	info := func(dir string) (gitcmd.BranchInfo, error) {
		return gitcmd.BranchInfo{Current: "feature-x", Upstream: "origin/feature-x", Local: []string{"feature-x"}}, nil
	}
	push := ruleData{Event: store.HookGitBeforePush, Branch: "main"}
	if got := gitMatches(push, "git push origin HEAD:main", "/r", info); len(got) != 1 || got[0].Branch != "main" || got[0].Remote != "origin" || got[0].Folder != "/r" {
		t.Fatalf("HEAD:main = %+v", got)
	}
	if got := gitMatches(push, "git push", "/r", info); len(got) != 0 {
		t.Fatalf("plain push on feature-x = %+v", got)
	}
	commit := ruleData{Event: store.HookGitBeforeCommit}
	if got := gitMatches(commit, "npm test && git commit -m x", "/r", info); len(got) != 1 || got[0].Branch != "feature-x" {
		t.Fatalf("commit = %+v", got)
	}
	if got := gitMatches(commit, "git push", "/r", info); len(got) != 0 {
		t.Fatalf("commit rule on a push = %+v", got)
	}
	inA := ruleData{Event: store.HookGitBeforeCommit, Folder: "/r/a"}
	if got := gitMatches(inA, "git commit -m x", "/r/b", info); len(got) != 0 {
		t.Fatalf("other folder = %+v", got)
	}
	if got := gitMatches(inA, "cd a && git commit -m x", "/r", info); len(got) != 1 {
		t.Fatalf("cd into the folder = %+v", got)
	}
}

func gitInput(cmd, cwd string) string {
	b, _ := json.Marshal(map[string]any{"tool_name": "Bash", "tool_input": map[string]string{"command": cmd}, "cwd": cwd})
	return string(b)
}

func TestWrapperGitBeforeBlocks(t *testing.T) {
	needUnixShell(t)
	repo := gitRepo(t)
	file := ruleFile(t, store.Hook{Event: store.HookGitBeforePush, Action: store.HookActionCommand,
		Text: `echo "tests failed on $HOBSTACK_GIT_BRANCH" >&2; exit 3`})
	code, _, errOut := runWrapper(t, file, gitInput("git push", repo))
	if code != 2 || !strings.Contains(errOut, "tests failed on feature-x") {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
}

func TestWrapperGitBeforeIgnoresOther(t *testing.T) {
	needUnixShell(t)
	repo := gitRepo(t)
	marker := filepath.Join(t.TempDir(), "ran")
	file := ruleFile(t, store.Hook{Event: store.HookGitBeforePush, Action: store.HookActionCommand, Text: "touch " + marker})
	if code, out, _ := runWrapper(t, file, gitInput("ls -la", repo)); code != 0 || out != "" {
		t.Fatalf("code %d out %q", code, out)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the command ran for ls")
	}
	if code, _, _ := runWrapper(t, file, gitInput("git push", repo)); code != 0 {
		t.Fatalf("passing command: code %d", code)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("the command did not run for git push")
	}
}

func TestWrapperGitBeforeTimeout(t *testing.T) {
	needUnixShell(t)
	repo := gitRepo(t)
	old := gitBeforeLimit
	gitBeforeLimit = 200 * time.Millisecond
	defer func() { gitBeforeLimit = old }()
	file := ruleFile(t, store.Hook{Name: "Slow", Event: store.HookGitBeforeCommit, Action: store.HookActionCommand, Text: "sleep 5"})
	start := time.Now()
	code, _, errOut := runWrapper(t, file, gitInput("git commit -m x", repo))
	if code != 2 || !strings.Contains(errOut, "Hook Slow took too long") || time.Since(start) > 3*time.Second {
		t.Fatalf("code %d stderr %q after %v", code, errOut, time.Since(start))
	}
}

func TestWrapperGitBeforeInstruction(t *testing.T) {
	repo := gitRepo(t)
	file := ruleFile(t, store.Hook{Event: store.HookGitBeforePush, Action: store.HookActionInstruction, Text: "run the tests first"})
	_, out, _ := runWrapper(t, file, gitInput("git push", repo))
	if !strings.Contains(out, "run the tests first") || !strings.Contains(out, `"hookEventName":"PreToolUse"`) {
		t.Fatalf("out %q", out)
	}
	if _, out, _ := runWrapper(t, file, gitInput("git status", repo)); out != "" {
		t.Fatalf("non-matching out %q", out)
	}
}

// the limit holds for the whole call: two destinations of one push share it
func TestWrapperGitBeforeOneDeadline(t *testing.T) {
	needUnixShell(t)
	repo := gitRepo(t)
	old := gitBeforeLimit
	gitBeforeLimit = 600 * time.Millisecond
	defer func() { gitBeforeLimit = old }()
	file := ruleFile(t, store.Hook{Name: "Slow", Event: store.HookGitBeforePush, Action: store.HookActionCommand, Text: "sleep 0.4"})
	code, _, errOut := runWrapper(t, file, gitInput("git push origin a b", repo))
	if code != 2 || !strings.Contains(errOut, "took too long") {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
}
