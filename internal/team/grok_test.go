package team

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"hobstack/internal/mcp"
	"hobstack/internal/models"
	"hobstack/internal/runner"
	"hobstack/internal/store"
)

// An agent on Grok gets the same run as one on Claude, on the other engine, and does not continue the Claude session.
func TestGrokAgentRun(t *testing.T) {
	f := setup(t)
	f.task(t, "A", f.rook, store.StatusQueued)
	f.tm.Reconcile(f.p.ID)
	first := f.fs.last(t, f.rook)
	if first.Engine != "" {
		t.Fatalf("engine = %q", first.Engine)
	}
	f.fs.finish(first.ID, runner.Outcome{Status: "stopped", SessionID: "s-claude"})
	rook, err := f.st.GetAgent(f.rook.ID)
	if err != nil {
		t.Fatal(err)
	}
	rook.Model = "grok/grok-4.7"
	if err := f.st.UpdateAgent(rook); err != nil {
		t.Fatal(err)
	}
	f.tm.Reconcile(f.p.ID)
	next := f.fs.last(t, f.rook)
	if next.ID == first.ID || next.Engine != runner.EngineGrok || next.Model != "grok-4.7" || next.Resume != "" {
		t.Fatalf("engine %q, model %q, resume %q", next.Engine, next.Model, next.Resume)
	}
	if len(next.Allow) == 0 || len(next.Deny) == 0 || next.MCPServers["team"] == nil {
		t.Fatalf("spec = %+v", next)
	}
}

// Grok missing (or any start error) fails that agent's run; the project goes on.
func TestGrokCannotStart(t *testing.T) {
	f := setup(t)
	rook := f.rook
	rook.Model = "grok/grok-4.7"
	if err := f.st.UpdateAgent(rook); err != nil {
		t.Fatal(err)
	}
	f.fs.failErr = errors.New("Grok is not installed")
	f.task(t, "A", f.rook, store.StatusQueued)
	f.tm.Reconcile(f.p.ID)
	deadline := time.Now().Add(5 * time.Second)
	for {
		task, err := f.st.GetTaskByNumber(f.p.ID, 1)
		if err != nil {
			t.Fatal(err)
		}
		if task.Status != store.StatusInProgress && task.Status != store.StatusQueued {
			if !strings.Contains(task.Result, "not installed") {
				t.Fatalf("result = %q", task.Result)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the task stays %s", task.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if p, err := f.st.GetProject(f.p.ID); err != nil || p.Paused {
		t.Fatalf("paused = %v, %v", p.Paused, err)
	}
}

// Grok reports no context: what an earlier Claude session left on the agent goes, and no handover starts.
func TestGrokHasNoContext(t *testing.T) {
	f := setup(t)
	if err := f.st.SetAgentContext(f.rook.ID, 300000, 1000000); err != nil {
		t.Fatal(err)
	}
	if err := f.st.SetHandoverDue(f.rook.ID, true); err != nil {
		t.Fatal(err)
	}
	rook := f.rook
	rook.Model = "grok/grok-4.7"
	if err := f.st.UpdateAgent(rook); err != nil {
		t.Fatal(err)
	}
	f.task(t, "A", f.rook, store.StatusQueued)
	f.tm.Reconcile(f.p.ID)
	run := f.fs.last(t, f.rook)
	f.fs.finish(run.ID, runner.Outcome{Engine: runner.EngineGrok, Status: "done", SessionID: "g", ContextWindow: 256000})
	a, err := f.st.GetAgent(f.rook.ID)
	if err != nil || a.ContextTokens != 0 || a.ContextWindow != 0 || a.HandoverDue {
		t.Fatalf("agent = %+v, %v", a, err)
	}
}

// Without Claude, a lead that asks for a Claude model gets Grok's default.
func TestAddedAgentFollowsTheChoice(t *testing.T) {
	models.SetProviders(models.EngineGrok)
	defer models.SetProviders(models.EngineClaude)
	s, _, err := newAgentSpec(mcp.AddAgentInput{Name: "Ana", Role: "Dev", Instructions: "x", Model: "opus", Reason: "r"}, store.Agent{})
	if err != nil || s.Model != models.DefaultOf(models.EngineGrok) {
		t.Fatalf("%q, %v", s.Model, err)
	}
}

// The project's Grok account reaches the run, and another account starts another session.
func TestGrokAccountOfTheProject(t *testing.T) {
	f := setup(t)
	f.st.Root = t.TempDir()
	rook := f.rook
	rook.Model = "grok/grok-4.7"
	if err := f.st.UpdateAgent(rook); err != nil {
		t.Fatal(err)
	}
	f.task(t, "A", f.rook, store.StatusQueued)
	f.tm.Reconcile(f.p.ID)
	first := f.fs.last(t, f.rook)
	if len(first.Env) != 0 {
		t.Fatalf("Default: env = %v", first.Env)
	}
	f.fs.finish(first.ID, runner.Outcome{Engine: runner.EngineGrok, Status: "done", SessionID: "g"})
	acc, err := f.st.AddToolAccount("grok", "Work")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.SetProjectToolAccounts(f.p.ID, store.ToolAccounts{"grok": acc.ID}); err != nil {
		t.Fatal(err)
	}
	f.task(t, "B", f.rook, store.StatusQueued)
	f.tm.Reconcile(f.p.ID)
	run := f.fs.last(t, f.rook)
	if !slices.Equal(run.Env, acc.Env()) || run.Resume != "" {
		t.Fatalf("env = %v, resume %q", run.Env, run.Resume)
	}
}

// Codex reports its context, so an agent on it keeps the numbers (and the handover threshold).
func TestCodexKeepsTheContext(t *testing.T) {
	f := setup(t)
	rook := f.rook
	rook.Model = "codex/gpt-6-luna"
	if err := f.st.UpdateAgent(rook); err != nil {
		t.Fatal(err)
	}
	f.task(t, "A", f.rook, store.StatusQueued)
	f.tm.Reconcile(f.p.ID)
	run := f.fs.last(t, f.rook)
	if run.Engine != runner.EngineCodex || run.Model != "gpt-6-luna" {
		t.Fatalf("spec = %+v", run)
	}
	f.fs.finish(run.ID, runner.Outcome{Engine: runner.EngineCodex, Status: "done", SessionID: "c", ContextTokens: 13000, ContextWindow: 258400})
	if a, err := f.st.GetAgent(f.rook.ID); err != nil || a.ContextTokens != 13000 || a.ContextWindow != 258400 {
		t.Fatalf("agent = %+v, %v", a, err)
	}
}
