package team

import (
	"errors"
	"sync"
	"testing"
	"time"

	"hobstack/internal/events"
	"hobstack/internal/mcp"
	"hobstack/internal/runner"
	"hobstack/internal/store"
)

// Everything the assistant reports about work it follows must reach it as a change of the project (events.Hub
// OnProjectChange): nothing looks at the projects on a schedule.
func TestNewsPublishesChange(t *testing.T) {
	onTask := func(t *testing.T, f *fixture) runner.Spec {
		f.task(t, "Search", f.rook, store.StatusQueued)
		mustReconcile(t, f)
		return f.fs.last(t, f.rook)
	}
	for _, c := range []struct {
		name string
		prep func(t *testing.T, f *fixture) runner.Spec
		act  func(t *testing.T, f *fixture, run runner.Spec) error
	}{
		{"an agent answered", func(t *testing.T, f *fixture) runner.Spec { return chatRun(t, f, f.lead, "hi") },
			func(t *testing.T, f *fixture, run runner.Spec) error {
				f.fs.finish(run.ID, runner.Outcome{Status: store.RunDone, Result: "hello"})
				return nil
			}},
		{"a report", onTask, func(t *testing.T, f *fixture, run runner.Spec) error {
			_, err := f.tm.ReportDone(f.caller(t, run), "", mcp.Report{Summary: "it works", Outcome: "works"})
			return err
		}},
		{"a run failed", onTask, func(t *testing.T, f *fixture, run runner.Spec) error {
			f.fs.finish(run.ID, runner.Outcome{Status: store.RunFailed, Error: "boom"})
			return nil
		}},
		{"a question", onTask, func(t *testing.T, f *fixture, run runner.Spec) error {
			_, err := f.tm.AskUser(f.caller(t, run), "Blue?", nil)
			return err
		}},
		{"a run cannot start", func(t *testing.T, f *fixture) runner.Spec { return runner.Spec{} }, func(t *testing.T, f *fixture, _ runner.Spec) error {
			f.fs.failErr = errors.New("no such folder")
			f.task(t, "Search", f.rook, store.StatusQueued)
			_ = f.tm.Reconcile(f.p.ID)
			p, _ := f.st.GetProject(f.p.ID)
			if p.PauseReason == "" {
				return errors.New("not paused")
			}
			return nil
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			hub := events.NewHub()
			f.tm = New(f.st, f.fs, hub, "http://127.0.0.1:7777")
			run := c.prep(t, f)
			time.Sleep(1300 * time.Millisecond) // the changes of the preparation are out
			var once sync.Once
			got := make(chan int64, 1)
			hub.OnProjectChange(func(id int64) { once.Do(func() { got <- id }) })
			if err := c.act(t, f, run); err != nil {
				t.Fatal(err)
			}
			select {
			case id := <-got:
				if id != f.p.ID {
					t.Fatalf("project %d", id)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("no change was published")
			}
		})
	}
}
