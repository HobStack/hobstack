//go:build !windows

package team

import (
	"os"
	"strings"
	"testing"
	"time"

	"hobstack/internal/longrun"
	"hobstack/internal/mcp"
	"hobstack/internal/runner"
	"hobstack/internal/store"
)

// The test binary is also the process that stays with a long command (hobstack cmd-run).
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "cmd-run" {
		os.Exit(longrun.Run(os.Args[2], os.Stdout))
	}
	os.Exit(m.Run())
}

func longSetup(t *testing.T) (*fixture, store.Task, mcp.Caller, runner.Spec) {
	t.Helper()
	f := setup(t)
	f.tm.SetFilesRoot(t.TempDir())
	f.tm.SetHookExe(os.Args[0])
	task := f.task(t, "Build the image", f.rook, store.StatusQueued)
	mustReconcile(t, f)
	run := f.fs.last(t, f.rook)
	t.Cleanup(func() { // nothing may run on after the test, nor write in a closed database
		list, _ := f.st.RunningLongCommands(0)
		for _, c := range list {
			longrun.Stop(f.tm.longDir(c))
		}
		waitFor(t, "the commands end", func() bool { l, _ := f.st.RunningLongCommands(0); return len(l) == 0 })
		f.tm.work.Lock()
		f.tm.work.Unlock()
	})
	return f, task, f.caller(t, run), run
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 400; i++ {
		if ok() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("never: " + what)
}

func (f *fixture) status(id int64) string {
	task, _ := f.st.GetTask(id)
	return task.Status
}

func TestLongCommandHoldsTheTaskAndWakesTheAgent(t *testing.T) {
	f, task, c, run := longSetup(t)
	gate := t.TempDir() + "/go"
	text, err := f.tm.RunLongCommand(c, "echo step one; while [ ! -f "+gate+" ]; do sleep 0.05; done; exit 4", "docker build", "check the image")
	if err == nil {
		t.Fatal("a loop on the command line was accepted")
	}
	script := t.TempDir() + "/build.sh"
	os.WriteFile(script, []byte("echo step one\nwhile [ ! -f "+gate+" ]; do sleep 0.05; done\necho broke\nexit 4\n"), 0o700)
	text, err = f.tm.RunLongCommand(c, "sh "+script, "docker build", "check the image and tell the lead")
	if err != nil || !strings.Contains(text, "without report_done") {
		t.Fatalf("%q %v", text, err)
	}
	if _, err := f.tm.RunLongCommand(c, "make", "again", "x"); err == nil {
		t.Fatal("two commands on one task")
	}
	if _, err := f.tm.ReportDone(c, "", mcp.Report{Summary: "done", Outcome: "done"}); err == nil || !strings.Contains(err.Error(), "still runs") {
		t.Fatalf("reported while it runs: %v", err)
	}
	f.fs.finish(run.ID, runner.Outcome{Status: "done", SessionID: "s", Result: "building"})
	if s := f.status(task.ID); s != store.StatusInProgress {
		t.Fatal(s)
	}
	got, _ := f.st.GetTask(task.ID)
	agents, tasks, open, _ := f.tm.stuckInputs(f.p.ID)
	if kind, _, stuck := f.tm.stuckKind(got, agents, tasks, open, false); stuck {
		t.Fatalf("stuck: %s", kind)
	}
	if ids, _ := f.st.RequeueInProgress(f.p.ID); len(ids) != 0 {
		t.Fatal("requeued on Stop team")
	}
	if l, err := f.tm.TaskStatus(got, nil); err != nil || !strings.HasPrefix(l.Text, "Waiting: docker build · ") {
		t.Fatalf("%v %+v", err, l)
	}

	os.WriteFile(gate, nil, 0o600)
	waitFor(t, "back in the queue", func() bool { return f.status(task.ID) != store.StatusInProgress || f.fs.count() > 1 })
	mustReconcile(t, f)
	next := f.fs.last(t, f.rook)
	if next.ID == run.ID {
		t.Fatal("the agent was not woken")
	}
	for _, want := range []string{`"docker build"`, "exit code 4", "check the image and tell the lead", "broke"} {
		if !strings.Contains(next.Prompt, want) {
			t.Errorf("the turn has no %q:\n%s", want, next.Prompt)
		}
	}
}

// It ends while the run that asked for it still works: the task goes back to the queue, not to review.
func TestLongCommandEndsBeforeTheRun(t *testing.T) {
	f, task, c, run := longSetup(t)
	if _, err := f.tm.RunLongCommand(c, "echo quick", "quick", "report"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "ended", func() bool { l, _ := f.st.RunningLongCommands(0); return len(l) == 0 })
	f.tm.work.Lock() // its note is written under the same lock
	f.tm.work.Unlock()
	if s := f.status(task.ID); s != store.StatusInProgress {
		t.Fatalf("moved under a working agent: %s", s)
	}
	f.fs.finish(run.ID, runner.Outcome{Status: "done", SessionID: "s", Result: "waiting"})
	if s := f.status(task.ID); s == store.StatusReview {
		t.Fatal("went to review")
	}
	mustReconcile(t, f)
	if next := f.fs.last(t, f.rook); next.ID == run.ID || !strings.Contains(next.Prompt, "ended well") {
		t.Fatal("not woken with the result")
	}
}

func TestStopTaskStopsItsLongCommand(t *testing.T) {
	f, task, c, run := longSetup(t)
	if _, err := f.tm.RunLongCommand(c, "sleep 60", "import", "report"); err != nil {
		t.Fatal(err)
	}
	lc, _ := f.st.TaskLongCommand(task.ID)
	f.fs.finish(run.ID, runner.Outcome{Status: "done", SessionID: "s"})
	if err := f.tm.StopTask(task.ID); err != nil {
		t.Fatal(err)
	}
	got, _ := f.st.GetTask(task.ID)
	if got.Status != store.StatusQueued || !got.Stopped {
		t.Fatalf("%s stopped=%v", got.Status, got.Stopped)
	}
	waitFor(t, "the process is gone", func() bool { return !longrun.Running(f.tm.longDir(*lc)) })
	mustReconcile(t, f)
	if f.fs.last(t, f.rook).ID != run.ID {
		t.Fatal("a stopped task was started again")
	}
}

func TestDeletedTaskStopsItsLongCommand(t *testing.T) {
	f, task, c, _ := longSetup(t)
	if _, err := f.tm.RunLongCommand(c, "sleep 60", "import", "report"); err != nil {
		t.Fatal(err)
	}
	lc, _ := f.st.TaskLongCommand(task.ID)
	if _, err := f.tm.ArchiveTask(task.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the process is gone", func() bool { return !longrun.Running(f.tm.longDir(*lc)) })
}

// HobStack is closed while the command runs and opened again: the new one hears the end.
func TestLongCommandAfterARestart(t *testing.T) {
	f, task, _, run := longSetup(t)
	f.fs.finish(run.ID, runner.Outcome{Status: "stopped"})
	task, _ = f.st.GetTask(task.ID)
	task.Status = store.StatusInProgress
	f.st.SaveTask(&task)
	lc := store.LongCommand{ProjectID: f.p.ID, TaskID: task.ID, AgentID: f.rook.ID, Command: "x", Label: "import", Plan: "look", Workdir: t.TempDir()}
	if err := f.st.AddLongCommand(&lc); err != nil {
		t.Fatal(err)
	}
	if err := longrun.Start(os.Args[0], f.tm.longDir(lc), longrun.Command{Command: "sleep 0.5; echo imported", Workdir: t.TempDir(), Env: os.Environ()}); err != nil {
		t.Fatal(err)
	}
	if err := f.tm.Recover(); err != nil {
		t.Fatal(err)
	}
	if s := f.status(task.ID); s != store.StatusInProgress {
		t.Fatalf("requeued at startup: %s", s)
	}
	waitFor(t, "the end is heard", func() bool { return f.hasMessage(f.rook.ID, "imported") })
}

func TestLongCommandRefused(t *testing.T) {
	f, _, c, _ := longSetup(t)
	f.st.SetCommandRules(f.p.ID, []store.CommandRule{{Prefix: "docker push", Mode: store.CmdAsk}})
	if _, err := f.tm.RunLongCommand(c, "make && docker push app", "push", "x"); err == nil {
		t.Fatal("got past an Ask rule")
	}
	if _, err := f.tm.RunLongCommand(f.workerCaller(f.rook, 0), "make", "x", "x"); err == nil {
		t.Fatal("in chat")
	}
	h := store.Hook{ProjectID: f.p.ID, Name: "guard", Event: store.HookPreToolUse, Matcher: "Bash", Action: store.HookActionCommand, Text: "exit 2", Enabled: true}
	if err := f.st.CreateHook(&h); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tm.RunLongCommand(c, "make", "x", "x"); err == nil || !strings.Contains(err.Error(), "guard") {
		t.Fatalf("got past a hook that looks at tool calls: %v", err)
	}
}

func TestLongCommandAsksAfterHours(t *testing.T) {
	was := longAskAfter
	longAskAfter = 50 * time.Millisecond
	defer func() { longAskAfter = was }()
	f, task, c, _ := longSetup(t)
	if _, err := f.tm.RunLongCommand(c, "sleep 60", "import", "x"); err != nil {
		t.Fatal(err)
	}
	ask := func() string { lc, _ := f.st.TaskLongCommand(task.ID); return lc.Ask }
	waitFor(t, "asked", func() bool { return ask() == store.LongAsked })
	if err := f.tm.LeaveLong(task.ID); err != nil || ask() != store.LongLeave {
		t.Fatalf("%v %s", err, ask())
	}
}
