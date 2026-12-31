package team

import (
	"testing"

	"hobstack/internal/runner"
	"hobstack/internal/store"
)

// claude reports the cost of the whole conversation at the end of each run: the project's total counts each part once
func TestRunCostIsWhatItAdded(t *testing.T) {
	f := setup(t)
	for i, c := range []struct{ total, want float64 }{{2, 2}, {2.5, 0.5}, {3.25, 0.75}} {
		f.tm.UserMessage(f.lead.ID, "go on", nil)
		mustReconcile(t, f)
		run := f.fs.last(t, f.lead)
		f.fs.finish(run.ID, runner.Outcome{Status: store.RunDone, Result: "ok", SessionID: "s", CostUSD: c.total})
		if r, err := f.st.GetRun(run.ID); err != nil || r.CostUSD != c.want {
			t.Errorf("run %d: %v %v, want %v", i+1, r.CostUSD, err, c.want)
		}
	}
	if cost, _, err := f.st.ProjectUsage(f.p.ID); err != nil || cost != 3.25 {
		t.Errorf("total %v %v", cost, err)
	}
}
