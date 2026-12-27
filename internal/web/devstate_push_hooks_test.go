package web

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"hobstack/internal/hooks"
	"hobstack/internal/store"
)

type pushResult struct {
	OK        bool   `json:"ok"`
	BlockedBy string `json:"blockedBy"`
	Output    string `json:"output"`
}

// pushSetup: a project on a clone with one new commit to push, and a real hooks manager.
func pushSetup(t *testing.T) (*env, store.Project, string, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell commands")
	}
	e := setup(t)
	work, origin := clonedRepo(t)
	os.WriteFile(filepath.Join(work, "n.txt"), []byte("n\n"), 0o644)
	gitIn(t, work, "add", "-A")
	gitIn(t, work, "commit", "-q", "-m", "n")
	p := e.createProject(t, work)
	mgr := hooks.New(e.st, e.tm.HookNotifier(), func(int64, string, any) {}, hooks.DefaultExec())
	t.Cleanup(mgr.KillAll)
	e.srv.SetHooks(mgr)
	e.tm.SetHooks(mgr)
	return e, p, work, origin
}

func (e *env) hookRule(t *testing.T, p store.Project, h store.Hook) store.Hook {
	t.Helper()
	h.ProjectID, h.Enabled, h.Action = p.ID, true, store.HookActionCommand
	if err := e.st.CreateHook(&h); err != nil {
		t.Fatal(err)
	}
	return h
}

func (e *env) push(t *testing.T, p store.Project) pushResult {
	t.Helper()
	code, raw := e.do(t, "POST", gitPath(p, "push"), nil)
	var r pushResult
	json.Unmarshal(raw, &r)
	if code != http.StatusOK {
		t.Fatalf("push: %d %s", code, raw)
	}
	return r
}

func TestPushBlockedByHook(t *testing.T) {
	e, p, work, origin := pushSetup(t)
	e.hookRule(t, p, store.Hook{Name: "Tests", Event: store.HookGitBeforePush, Branch: "main", Text: "echo red; exit 1"})
	before := gitIn(t, origin, "rev-parse", "main")
	r := e.push(t, p)
	if r.OK || r.BlockedBy != "Tests" || !strings.Contains(r.Output, "red") {
		t.Fatalf("got %+v", r)
	}
	if after := gitIn(t, origin, "rev-parse", "main"); after != before {
		t.Fatal("the remote moved")
	}
	_ = work
}

func TestPushOtherBranchRuleDoesNotBlock(t *testing.T) {
	e, p, _, _ := pushSetup(t)
	e.hookRule(t, p, store.Hook{Name: "Release", Event: store.HookGitBeforePush, Branch: "release/*", Text: "exit 1"})
	if r := e.push(t, p); !r.OK {
		t.Fatalf("got %+v", r)
	}
}

func TestPushRunsAfterHook(t *testing.T) {
	e, p, work, _ := pushSetup(t)
	h := e.hookRule(t, p, store.Hook{Name: "Notify", Event: store.HookGitAfterPush, Text: "echo $HOBSTACK_GIT_TO"})
	if r := e.push(t, p); !r.OK {
		t.Fatalf("push %+v", r)
	}
	head := gitIn(t, work, "rev-parse", "HEAD")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		runs, _ := e.st.ListHookRunsByHook(h.ID, 5)
		if len(runs) == 1 && runs[0].Status == store.HookStatusDone {
			if strings.TrimSpace(runs[0].Output) != head || runs[0].TaskID != 0 || runs[0].Branch != "main" {
				t.Fatalf("run %+v", runs[0])
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("no After push run")
}

func TestPushStop(t *testing.T) {
	e, p, _, _ := pushSetup(t)
	e.hookRule(t, p, store.Hook{Name: "Slow", Event: store.HookGitBeforePush, Text: "sleep 5"})
	done := make(chan pushResult, 1)
	go func() { done <- e.push(t, p) }()
	stopPath := gitPath(p, "push") + "/stop"
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if code, _ := e.do(t, "POST", stopPath, nil); code == http.StatusOK {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case r := <-done:
		if r.OK || r.BlockedBy != "(stopped)" {
			t.Fatalf("got %+v", r)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("stop did not end the push")
	}
	if code, _ := e.do(t, "POST", stopPath, nil); code != http.StatusNotFound {
		t.Fatalf("stop with nothing in flight: %d", code)
	}
}
