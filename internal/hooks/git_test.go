package hooks

import (
	"context"
	"strings"
	"testing"
	"time"

	"hobstack/internal/store"
)

func (e *env) gitEvent(event, branch string) GitEvent {
	f := e.project.Folders[0]
	return GitEvent{ProjectID: e.project.ID, Event: event, Folder: f.Path, FolderID: f.ID, Branch: branch, Remote: "origin", From: "a1", To: "b2", Commits: 2}
}

func (e *env) waitFinished(t *testing.T) int64 {
	t.Helper()
	select {
	case id := <-e.m.finished:
		return id
	case <-time.After(wait):
		t.Fatal("no run finished")
	}
	return 0
}

func envOf(p *fakeProc, key string) string {
	for _, kv := range p.env {
		if strings.HasPrefix(kv, key+"=") {
			return strings.TrimPrefix(kv, key+"=")
		}
	}
	return "<unset>"
}

func TestGitRunsNoTask(t *testing.T) {
	e := setup(t)
	h := e.rule(t, store.Hook{Name: "Notify", Event: store.HookGitAfterPush, Branch: "main", Text: "echo $HOBSTACK_GIT_BRANCH"})
	e.m.Git(e.gitEvent(store.HookGitAfterPush, "main"))
	p := e.next(t)
	if p.dir != e.project.Folders[0].Path || envOf(p, "HOBSTACK_GIT_BRANCH") != "main" || envOf(p, "HOBSTACK_GIT_TO") != "b2" ||
		envOf(p, "HOBSTACK_GIT_COMMITS") != "2" || envOf(p, "HOBSTACK_EVENT") != store.HookGitAfterPush || envOf(p, "HOBSTACK_TASK") != "<unset>" {
		t.Fatalf("dir %q env %v", p.dir, p.env)
	}
	p.out.Write([]byte("main\n"))
	p.done <- 0
	e.waitFinished(t)
	runs, _ := e.st.ListHookRunsByHook(h.ID, 5)
	if len(runs) != 1 || runs[0].TaskID != 0 || runs[0].Status != store.HookStatusDone || runs[0].Output != "main\n" ||
		runs[0].Branch != "main" || runs[0].Folder != e.project.Folders[0].Path {
		t.Fatalf("runs %+v", runs)
	}
}

func TestGitNewVersionTagEnv(t *testing.T) {
	e := setup(t)
	e.rule(t, store.Hook{Name: "Release", Event: store.HookGitNewVersion, Branch: "v*", Text: "make release"})
	e.m.Git(e.gitEvent(store.HookGitNewVersion, "v1.2.0"))
	p := e.next(t)
	if envOf(p, "HOBSTACK_GIT_TAG") != "v1.2.0" {
		t.Fatalf("env %v", p.env)
	}
	p.done <- 0
	e.waitFinished(t)
}

func TestGitBranchFilter(t *testing.T) {
	e := setup(t)
	e.rule(t, store.Hook{Name: "R", Event: store.HookGitAfterPush, Branch: "release/*", Text: "x"})
	e.m.Git(e.gitEvent(store.HookGitAfterPush, "main"))
	e.noStart(t)
}

func TestGitFolderFilter(t *testing.T) {
	e := setup(t)
	other := e.project.Folders[1].ID
	e.rule(t, store.Hook{Name: "R", Event: store.HookGitAfterCommit, FolderID: &other, Text: "x"})
	e.m.Git(e.gitEvent(store.HookGitAfterCommit, "main"))
	e.noStart(t)
}

func TestGitInstructionToRoot(t *testing.T) {
	e := setup(t)
	e.rule(t, store.Hook{Name: "N", Event: store.HookGitRemoteCommits, Action: store.HookActionInstruction, Text: "pull and check"})
	e.m.Git(e.gitEvent(store.HookGitRemoteCommits, "main"))
	select {
	case n := <-e.n.roots:
		if n.taskID != e.project.ID || n.text != `Project hook "N": pull and check` {
			t.Fatalf("note %+v", n)
		}
	case <-time.After(wait):
		t.Fatal("no root note")
	}
}

func TestGitInstructionOnTask(t *testing.T) {
	e := setup(t)
	tk := e.task(t, e.lead.ID)
	e.rule(t, store.Hook{Name: "N", Event: store.HookGitAfterCommit, Action: store.HookActionInstruction, Text: "update the changelog"})
	ev := e.gitEvent(store.HookGitAfterCommit, "main")
	ev.TaskID = tk.ID
	e.m.Git(ev)
	select {
	case n := <-e.n.notes:
		if n.taskID != tk.ID || !strings.Contains(n.text, "update the changelog") {
			t.Fatalf("note %+v", n)
		}
	case <-time.After(wait):
		t.Fatal("no task note")
	}
}

func TestGitOnTaskEnvAndHistory(t *testing.T) {
	e := setup(t)
	tk := e.task(t, e.lead.ID)
	e.rule(t, store.Hook{Name: "C", Event: store.HookGitAfterCommit, Text: "x"})
	ev := e.gitEvent(store.HookGitAfterCommit, "main")
	ev.TaskID = tk.ID
	e.m.Git(ev)
	p := e.next(t)
	if envOf(p, "HOBSTACK_TASK") != tk.Ref() {
		t.Fatalf("env %v", p.env)
	}
	p.done <- 0
	e.waitFinished(t)
	if runs, _ := e.st.ListHookRuns(tk.ID); len(runs) != 1 {
		t.Fatalf("task runs %+v", runs)
	}
}

func TestGitBlocking(t *testing.T) {
	e := setup(t)
	e.rule(t, store.Hook{Name: "Lint", Event: store.HookGitBeforePush, Text: "true"})
	e.rule(t, store.Hook{Name: "Tests", Event: store.HookGitBeforePush, Text: "echo no; exit 1"})
	e.rule(t, store.Hook{Name: "Note", Event: store.HookGitBeforePush, Action: store.HookActionInstruction, Text: "skipped"})
	type res struct{ by, out string }
	done := make(chan res, 1)
	go func() {
		by, out := e.m.GitBlocking(context.Background(), e.gitEvent(store.HookGitBeforePush, "main"))
		done <- res{by, out}
	}()
	p1 := e.next(t)
	p1.done <- 0
	p2 := e.next(t)
	p2.out.Write([]byte("no\n"))
	p2.done <- 1
	select {
	case r := <-done:
		if r.by != "Tests" || !strings.Contains(r.out, "no") {
			t.Fatalf("got %+v", r)
		}
	case <-time.After(wait):
		t.Fatal("GitBlocking did not return")
	}
	e.noStart(t) // the instruction is not run
}

func TestGitBlockingPasses(t *testing.T) {
	e := setup(t)
	e.rule(t, store.Hook{Name: "Lint", Event: store.HookGitBeforePush, Text: "true"})
	done := make(chan string, 1)
	go func() {
		by, _ := e.m.GitBlocking(context.Background(), e.gitEvent(store.HookGitBeforePush, "main"))
		done <- by
	}()
	e.next(t).done <- 0
	if by := <-done; by != "" {
		t.Fatalf("blocked by %q", by)
	}
}

func TestGitBlockingCancel(t *testing.T) {
	e := setup(t)
	e.rule(t, store.Hook{Name: "Slow", Event: store.HookGitBeforePush, Text: "sleep 5"})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan string, 1)
	go func() {
		by, _ := e.m.GitBlocking(ctx, e.gitEvent(store.HookGitBeforePush, "main"))
		done <- by
	}()
	e.next(t)
	cancel()
	select {
	case by := <-done:
		if by != "(stopped)" {
			t.Fatalf("blocked by %q", by)
		}
	case <-time.After(time.Second):
		t.Fatal("cancel did not stop the hook")
	}
}

func TestGitAfterRunning(t *testing.T) {
	e := setup(t)
	e.rule(t, store.Hook{Name: "A", Event: store.HookGitAfterCommit, Text: "sleep 1"})
	dir := e.project.Folders[0].Path
	if e.m.GitAfterRunning(dir) {
		t.Fatal("running before start")
	}
	e.m.Git(e.gitEvent(store.HookGitAfterCommit, "main"))
	p := e.next(t)
	deadline := time.Now().Add(wait)
	for !e.m.GitAfterRunning(dir) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !e.m.GitAfterRunning(dir) {
		t.Fatal("not running")
	}
	p.done <- 0
	e.waitFinished(t)
	if e.m.GitAfterRunning(dir) {
		t.Fatal("still running after the end")
	}
}
