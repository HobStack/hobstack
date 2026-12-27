package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"hobstack/internal/devstate"
	"hobstack/internal/gitcmd"
	"hobstack/internal/store"
)

// gitBeforeLimit: the wrapper stops a git Before command after this long and blocks the git command
// (claude itself would let it through after its own timeout, gitBeforeTimeout). A var for the tests.
var gitBeforeLimit = (gitBeforeTimeout - 20) * time.Second

// gitTarget is one commit or push a git Before rule applies to.
type gitTarget struct {
	Folder string // the checkout the git command runs in
	Branch string // commit: the current branch; push: the destination branch
	Remote string // push only
}

// gitMatches returns the commits / pushes of a Bash command that the rule applies to (its event, folder and
// branch). info reads a folder's branches; a folder it cannot read (not a repo) gives nothing.
func gitMatches(rule ruleData, command, cwd string, info func(dir string) (gitcmd.BranchInfo, error)) []gitTarget {
	want := "commit"
	if rule.Event == store.HookGitBeforePush {
		want = "push"
	}
	var out []gitTarget
	for _, inv := range gitcmd.Parse(command, cwd) {
		if inv.Sub != want || !inFolder(rule.Folder, inv.Dir) {
			continue
		}
		bi, err := info(inv.Dir)
		if err != nil {
			continue
		}
		if want == "commit" {
			if bi.Detached && rule.Branch != "" {
				continue
			}
			if gitcmd.MatchBranch(rule.Branch, bi.Current) {
				out = append(out, gitTarget{Folder: inv.Dir, Branch: bi.Current})
			}
			continue
		}
		for _, d := range gitcmd.PushDests(inv.Args, bi) {
			if gitcmd.MatchBranch(rule.Branch, d.Branch) {
				out = append(out, gitTarget{Folder: inv.Dir, Branch: d.Branch, Remote: d.Remote})
			}
		}
	}
	return out
}

// inFolder: dir is the rule's folder or inside it ("" = any folder).
func inFolder(folder, dir string) bool {
	if folder == "" {
		return true
	}
	rel, err := filepath.Rel(filepath.Clean(folder), filepath.Clean(dir))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// branchInfo reads a checkout's branches with git.
func branchInfo(dir string) (gitcmd.BranchInfo, error) {
	ctx := context.Background()
	if _, err := devstate.Git(ctx, dir, 10*time.Second, "rev-parse", "--git-dir"); err != nil {
		return gitcmd.BranchInfo{}, err
	}
	var bi gitcmd.BranchInfo
	cur, _ := devstate.Git(ctx, dir, 10*time.Second, "symbolic-ref", "--short", "-q", "HEAD")
	bi.Current = strings.TrimSpace(cur)
	bi.Detached = bi.Current == ""
	if !bi.Detached {
		up, err := devstate.Git(ctx, dir, 10*time.Second, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
		if err == nil {
			bi.Upstream = strings.TrimSpace(up)
		}
	}
	local, _ := devstate.Git(ctx, dir, 10*time.Second, "for-each-ref", "--format=%(refname:short)", "refs/heads")
	for _, l := range strings.Split(local, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			bi.Local = append(bi.Local, l)
		}
	}
	return bi, nil
}

// runGitBefore handles a git Before rule in `hobstack hook-run`: only a Bash command that commits / pushes
// where the rule applies runs it. A failing command (any non-zero exit, or a timeout) blocks the tool (exit 2).
func runGitBefore(rule ruleData, stdin io.Reader, stdout, stderr io.Writer, env []string) int {
	input, _ := io.ReadAll(stdin)
	var in struct {
		ToolInput struct {
			Command string `json:"command"`
		} `json:"tool_input"`
		Cwd string `json:"cwd"`
	}
	if json.Unmarshal(input, &in) != nil || in.ToolInput.Command == "" {
		return 0
	}
	targets := gitMatches(rule, in.ToolInput.Command, in.Cwd, branchInfo)
	if len(targets) == 0 {
		return 0
	}
	if rule.Action == store.HookActionInstruction {
		b, _ := json.Marshal(map[string]any{"hookSpecificOutput": map[string]string{
			"hookEventName": store.HookPreToolUse, "additionalContext": rule.Text}})
		stdout.Write(b)
		return 0
	}
	rep := newReporter(env)
	// one deadline for the whole call: claude's own timeout (1800 s) would let the git command through
	deadline := time.Now().Add(gitBeforeLimit)
	for _, tg := range targets {
		left := time.Until(deadline)
		if left <= 0 {
			fmt.Fprintf(stderr, "Hook %s took too long (over %s), so the git command was stopped.\n", rule.Name, gitBeforeLimit.Round(time.Second))
			return 2
		}
		vars := append(append([]string(nil), env...),
			"HOBSTACK_GIT_FOLDER="+tg.Folder, "HOBSTACK_GIT_BRANCH="+tg.Branch, "HOBSTACK_GIT_REMOTE="+tg.Remote,
			"HOBSTACK_GIT_FROM=", "HOBSTACK_GIT_TO=", "HOBSTACK_GIT_COMMITS=", "HOBSTACK_EVENT="+rule.Event)
		key := rep.start(rule, "Bash")
		tail := &tailBuffer{max: reportTail}
		started := time.Now()
		code := runLimited(rule, tg.Folder, input, stdout, io.MultiWriter(stderr, tail), vars, left)
		rep.end(key, code, time.Since(started), tail.String())
		if code != 0 {
			return 2 // claude blocks the git command and shows stderr to the agent
		}
	}
	return 0
}

// runLimited runs the rule's command in dir (its own process group, so a timeout kills all of it, with a guard
// that kills it if the wrapper dies) and returns its exit code; past limit it is killed and the code is 2.
func runLimited(rule ruleData, dir string, input []byte, stdout, stderr io.Writer, env []string, limit time.Duration) int {
	cmd := shellCommand(rule.Text)
	cmd.Dir, cmd.Env, cmd.Stdin = dir, env, bytes.NewReader(input)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, stderr
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(stderr, "hobstack hook-run: %v\n", err)
		return 1
	}
	if g := startGuard(cmd); g != nil {
		defer g.Close()
	}
	var timedOut atomic.Bool
	timer := time.AfterFunc(limit, func() {
		timedOut.Store(true)
		killTree(cmd)
	})
	err := cmd.Wait()
	timer.Stop()
	stdout.Write(filterOutput(out.Bytes()))
	if timedOut.Load() {
		fmt.Fprintf(stderr, "Hook %s took too long (over %s), so the git command was stopped.\n", rule.Name, gitBeforeLimit.Round(time.Second))
		return 2
	}
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exitErr):
		if code := exitErr.ExitCode(); code >= 0 {
			return code
		}
		return 1
	}
	fmt.Fprintf(stderr, "hobstack hook-run: %v\n", err)
	return 1
}
