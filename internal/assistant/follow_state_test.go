package assistant

import (
	"strings"
	"testing"
	"time"

	"hobstack/internal/store"
)

var look0 = time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)

func task(id int64, status string, change func(*taskFact)) taskFact {
	t := taskFact{ID: id, Ref: "T-" + string(rune('0'+id)), Title: "Search", Status: status, Top: true, AgentID: 1}
	if change != nil {
		change(&t)
	}
	return t
}

func sub(t *taskFact)     { t.Top = false }
func decides(t *taskFact) { t.UserDecides = true; t.Outcome = "The box works" }

// What counts as news between two looks at one follow, and when the follow ends.
func TestCompare(t *testing.T) {
	asked := msgFact{ID: 5, AgentID: 1, Agent: "Mara"}
	taken := msgFact{ID: 5, AgentID: 1, Agent: "Mara", Run: "r1"}
	answered := msgFact{ID: 5, Agent: "Mara", Run: "r1", Ended: true, Status: store.RunDone, Reply: "On it: T-1"}
	msgs := func(m ...msgFact) []msgFact { return m }
	tasks := func(x ...taskFact) []taskFact { return x }
	q := func(key string, task, agent int64) needFact {
		return needFact{Key: key, Line: "Mara asks: blue?", TaskID: task, AgentID: agent}
	}
	for _, c := range []struct {
		name   string
		kind   string
		before facts
		now    facts
		want   []string // a part of each piece of news, in order
		ended  bool
	}{
		{"nothing changed", store.FollowTask, facts{Tasks: tasks(task(1, store.StatusReview, decides))}, facts{Tasks: tasks(task(1, store.StatusReview, decides))}, nil, false},
		{"progress", store.FollowTask, facts{Tasks: tasks(task(1, store.StatusQueued, nil))}, facts{Tasks: tasks(task(1, store.StatusInProgress, nil))}, nil, false},
		{"a sub-task finished", store.FollowTask,
			facts{Tasks: tasks(task(1, store.StatusInProgress, nil), task(2, store.StatusInProgress, sub))},
			facts{Tasks: tasks(task(1, store.StatusInProgress, nil), task(2, store.StatusDone, sub))}, nil, false},
		{"another agent reviews", store.FollowTask, facts{Tasks: tasks(task(1, store.StatusInProgress, nil))}, facts{Tasks: tasks(task(1, store.StatusReview, nil))}, nil, false},
		{"done", store.FollowTask, facts{Tasks: tasks(task(1, store.StatusInProgress, nil))},
			facts{Tasks: tasks(task(1, store.StatusDone, func(x *taskFact) { x.Outcome = "The box works" }))}, []string{`T-1 "Search" is done. Outcome: The box works`}, true},
		{"waits for the user", store.FollowTask, facts{Tasks: tasks(task(1, store.StatusInProgress, nil))}, facts{Tasks: tasks(task(1, store.StatusReview, decides))},
			[]string{`T-1 "Search" waits for the user's decision. Outcome: The box works`}, false},
		{"a sub-task waits for the user", store.FollowTask, facts{Tasks: tasks(task(1, store.StatusInProgress, nil), task(2, store.StatusInProgress, sub))},
			facts{Tasks: tasks(task(1, store.StatusInProgress, nil), task(2, store.StatusReview, func(x *taskFact) { sub(x); decides(x) }))}, []string{"T-2"}, false},
		{"blocked", store.FollowTask, facts{Tasks: tasks(task(1, store.StatusInProgress, nil))}, facts{Tasks: tasks(task(1, store.StatusBlocked, nil))}, []string{"is blocked"}, false},
		{"a sub-task is blocked", store.FollowTask, facts{Tasks: tasks(task(1, store.StatusInProgress, nil), task(2, store.StatusInProgress, sub))},
			facts{Tasks: tasks(task(1, store.StatusInProgress, nil), task(2, store.StatusBlocked, sub))}, []string{"T-2 \"Search\" is blocked"}, false},
		{"the agent asks before any task", store.FollowMessage, facts{Messages: msgs(taken)}, facts{Messages: msgs(taken), Needs: []needFact{q("q:9", 0, 1)}}, []string{"Mara asks"}, false},
		{"deleted", store.FollowTask, facts{Tasks: tasks(task(1, store.StatusInProgress, nil))}, facts{Tasks: tasks(task(1, store.StatusArchived, nil))}, []string{"was deleted"}, true},
		{"many steps, one state", store.FollowTask, facts{Tasks: tasks(task(1, store.StatusBlocked, nil))}, facts{Tasks: tasks(task(1, store.StatusDone, nil))}, []string{"is done"}, true},

		{"a question on a sub-task", store.FollowTask, facts{Tasks: tasks(task(1, store.StatusInProgress, nil), task(2, store.StatusInProgress, sub))},
			facts{Tasks: tasks(task(1, store.StatusInProgress, nil), task(2, store.StatusInProgress, sub)), Needs: []needFact{q("q:9", 2, 1)}}, []string{"Mara asks: blue?"}, false},
		{"its agent asks in chat", store.FollowTask, facts{Tasks: tasks(task(1, store.StatusInProgress, nil))},
			facts{Tasks: tasks(task(1, store.StatusInProgress, nil)), Needs: []needFact{q("q:9", 0, 1)}}, []string{"Mara asks"}, false},
		{"an unrelated task asks", store.FollowTask, facts{Tasks: tasks(task(1, store.StatusInProgress, nil))},
			facts{Tasks: tasks(task(1, store.StatusInProgress, nil)), Needs: []needFact{q("q:9", 8, 1), q("q:10", 0, 4)}}, nil, false},
		{"a run failed", store.FollowTask, facts{Tasks: tasks(task(1, store.StatusInProgress, nil))},
			facts{Tasks: tasks(task(1, store.StatusReview, func(x *taskFact) { x.FailedRun, x.FailedError = "r7", "out of memory" }))}, []string{"A run on T-1 \"Search\" failed: out of memory"}, false},

		{"HobStack paused the team", store.FollowTask, facts{Tasks: tasks(task(1, store.StatusInProgress, nil))},
			facts{Tasks: tasks(task(1, store.StatusQueued, nil)), Paused: true, PauseReason: "Cannot start Mara"}, []string{"The team of Fernly was stopped by HobStack: Cannot start Mara"}, false},
		{"the user stopped the team", store.FollowTask, facts{Tasks: tasks(task(1, store.StatusInProgress, nil))},
			facts{Tasks: tasks(task(1, store.StatusQueued, nil)), Paused: true}, nil, false},

		{"the agent reads the message", store.FollowMessage, facts{Messages: msgs(asked)}, facts{Messages: msgs(taken), AgentBusy: true}, nil, false},
		{"it answered, no work", store.FollowMessage, facts{Messages: msgs(taken)}, facts{Messages: msgs(answered)}, []string{"Mara answered: On it: T-1"}, true},
		{"it answered and made work", store.FollowMessage, facts{Messages: msgs(taken)}, facts{Messages: msgs(answered), Tasks: tasks(task(1, store.StatusQueued, nil))}, []string{"Mara answered"}, false},
		{"it answered and still works", store.FollowMessage, facts{Messages: msgs(taken)}, facts{Messages: msgs(answered), AgentBusy: true}, []string{"Mara answered"}, false},
		{"it answered, the team is stopped", store.FollowMessage, facts{Messages: msgs(taken)}, facts{Messages: msgs(answered), AgentBusy: true, Paused: true}, []string{"Mara answered"}, true},
		{"it answered with a question", store.FollowMessage, facts{Messages: msgs(taken)},
			facts{Messages: msgs(func() msgFact { m := answered; m.Asked = true; return m }())}, []string{"Mara answered"}, false},
		{"its work ended", store.FollowMessage, facts{Messages: msgs(answered), Tasks: tasks(task(1, store.StatusInProgress, nil))},
			facts{Messages: msgs(answered), Tasks: tasks(task(1, store.StatusDone, nil))}, []string{"is done"}, true},
		{"its run was cut", store.FollowMessage, facts{Messages: msgs(taken)},
			facts{Messages: msgs(msgFact{ID: 5, Agent: "Mara", Run: "r1", Ended: true, Status: store.RunInterrupted})}, []string{"Mara's run was interrupted before it answered"}, true},
		{"it wrote nothing", store.FollowMessage, facts{Messages: msgs(taken)},
			facts{Messages: msgs(msgFact{ID: 5, Agent: "Mara", Run: "r1", Ended: true, Status: store.RunDone})}, []string{"Mara read the message and wrote no answer"}, true},
		{"the agent was deleted", store.FollowMessage, facts{Messages: msgs(asked)}, facts{Messages: msgs(msgFact{ID: 5, Agent: "Mara", Gone: true})},
			[]string{"Mara was deleted before answering"}, true},

		{"a project's item", store.FollowProject, facts{}, facts{Needs: []needFact{q("q:9", 8, 4)}}, []string{"Mara asks"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.before.Project, c.now.Project = "Fernly", "Fernly"
			prev := baseline(c.kind, c.before, look0)
			got := compare(c.kind, prev, c.now, look0.Add(time.Minute))
			var texts []string
			for _, n := range got.news {
				texts = append(texts, n.Text)
			}
			if len(texts) != len(c.want) {
				t.Fatalf("news %q, want %q", texts, c.want)
			}
			for i, w := range c.want {
				if !strings.Contains(texts[i], w) {
					t.Fatalf("news %q, want %q", texts[i], w)
				}
			}
			if got.ended != c.ended {
				t.Fatalf("ended = %v", got.ended)
			}
			if again := compare(c.kind, got.seen, c.now, look0.Add(2*time.Minute)); len(again.news) != 0 {
				t.Fatalf("told twice: %+v", again.news)
			}
		})
	}
}

// A task that joined after the last look is news when it is already finished.
func TestCompareJoinedTask(t *testing.T) {
	prev := baseline(store.FollowTask, facts{Tasks: []taskFact{task(1, store.StatusInProgress, nil)}}, look0)
	got := compare(store.FollowTask, prev, facts{Tasks: []taskFact{task(1, store.StatusInProgress, nil), task(2, store.StatusDone, nil)}}, look0)
	if len(got.news) != 1 || !strings.Contains(got.news[0].Text, "T-2") || got.ended {
		t.Fatalf("%+v", got)
	}
}

// A followed project is quiet for a minute after work: one piece of news; a short pause between two agents is none.
func TestCompareProjectStops(t *testing.T) {
	at := func(sec int) time.Time { return look0.Add(time.Duration(sec) * time.Second) }
	seen := baseline(store.FollowProject, facts{Project: "Fernly", Busy: true, TaskWork: true, Done: 2}, look0)
	step := func(sec int, f facts) lookResult {
		f.Project = "Fernly"
		r := compare(store.FollowProject, seen, f, at(sec))
		seen = r.seen
		return r
	}
	if r := step(10, facts{Done: 3}); len(r.news) != 0 || r.again != quiet {
		t.Fatalf("%+v", r)
	}
	step(30, facts{Busy: true, TaskWork: true, Done: 3})
	if r := step(40, facts{Done: 5}); len(r.news) != 0 || r.again != quiet {
		t.Fatalf("%+v", r)
	}
	if r := step(70, facts{Done: 5}); len(r.news) != 0 || r.again != 30*time.Second {
		t.Fatalf("%+v", r)
	}
	if r := step(100, facts{Done: 5}); len(r.news) != 1 || r.news[0].Text != "The team of Fernly stopped working: 3 tasks done since the last time." || r.ended || r.again != 0 {
		t.Fatalf("%+v", r)
	}
	if r := step(300, facts{Done: 5}); len(r.news) != 0 || r.again != 0 {
		t.Fatalf("%+v", r)
	}
	// the user's own Stop team is not news
	step(310, facts{Busy: true, TaskWork: true, Done: 5})
	step(320, facts{Done: 5, Paused: true})
	if r := step(400, facts{Done: 5, Paused: true}); len(r.news) != 0 {
		t.Fatalf("%+v", r)
	}
}

// The user works with the project's lead themselves: the lead tells them, so the follow says nothing until the next stop.
func TestCompareProjectUserTalksToLead(t *testing.T) {
	at := func(sec int) time.Time { return look0.Add(time.Duration(sec) * time.Second) }
	start := facts{Project: "Fernly", Since: look0, Busy: true, TaskWork: true}
	seen := baseline(store.FollowProject, start, look0)
	step := func(sec int, f facts) int {
		f.Project, f.Since = "Fernly", look0
		r := compare(store.FollowProject, seen, f, at(sec))
		seen = r.seen
		return len(r.news)
	}
	need := []needFact{{Key: "q:1", Line: "Mara asks: Blue?", AgentID: 1, At: at(6)}}
	if n := step(7, facts{Busy: true, TaskWork: true, Wrote: at(5), Needs: need}); n != 0 {
		t.Fatalf("a question of the lead's own chat: %d news", n)
	}
	step(10, facts{Done: 1, Wrote: at(5)})
	if n := step(80, facts{Done: 1, Wrote: at(5)}); n != 0 {
		t.Fatalf("stopped: %d news", n)
	}
	// work the user did not write about (a recurring task) is told again
	step(100, facts{Busy: true, TaskWork: true, Done: 1, Wrote: at(5)})
	step(110, facts{Done: 2, Wrote: at(5)})
	if n := step(180, facts{Done: 2, Wrote: at(5)}); n != 1 {
		t.Fatalf("other work: %d news", n)
	}
}
