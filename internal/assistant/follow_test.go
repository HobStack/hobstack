package assistant

import (
	"strings"
	"testing"
	"time"

	"hobstack/internal/notify"
	"hobstack/internal/runner"
	"hobstack/internal/store"
)

// followEnv: an env with a clock of its own, one project (lead Mara) and its snapshot.
type followEnv struct {
	*env
	at     time.Time
	timers []fakeTimer
	snap   notify.Snapshot
	reads  int // how many times the snapshot was read
	p      store.Project
	lead   store.Agent
}

type fakeTimer struct {
	at time.Time
	f  func()
}

func newFollowEnv(t *testing.T) *followEnv {
	t.Helper()
	e := &followEnv{env: newEnv(t), at: time.Now().UTC().Truncate(time.Second)}
	e.p = store.Project{Name: "Fernly", Workdir: t.TempDir()}
	var err error
	if e.lead, err = e.st.CreateProject(&e.p); err != nil {
		t.Fatal(err)
	}
	e.hook(e.m)
	return e
}

func (e *followEnv) hook(m *Manager) {
	m.d.Now = func() time.Time { return e.at }
	m.d.After = func(d time.Duration, f func()) { e.timers = append(e.timers, fakeTimer{e.at.Add(d), f}) }
	m.d.Snapshot = func(id int64) (notify.Snapshot, error) {
		e.reads++
		s := e.snap
		s.ProjectID = id
		return s, nil
	}
}

// pass moves the clock, firing the timers that come due in order
func (e *followEnv) pass(d time.Duration) {
	end := e.at.Add(d)
	for {
		next := -1
		for i, x := range e.timers {
			if !x.at.After(end) && (next < 0 || x.at.Before(e.timers[next].at)) {
				next = i
			}
		}
		if next < 0 {
			break
		}
		x := e.timers[next]
		e.timers = append(e.timers[:next], e.timers[next+1:]...)
		e.at = x.at
		x.f()
	}
	e.at = end
}

func (e *followEnv) task(t *testing.T, title string) store.Task {
	t.Helper()
	task := store.Task{ProjectID: e.p.ID, Title: title, AssigneeID: e.lead.ID, ByUser: true}
	if err := e.st.CreateTask(&task); err != nil {
		t.Fatal(err)
	}
	return task
}

func (e *followEnv) followed(t *testing.T, title string) store.Task {
	t.Helper()
	task := e.task(t, title)
	e.m.followMu.Lock()
	defer e.m.followMu.Unlock()
	if ok, err := e.m.followTask(task); err != nil || !ok {
		t.Fatal(ok, err)
	}
	return task
}

func (e *followEnv) set(t *testing.T, task store.Task, status string) {
	t.Helper()
	task, err := e.st.GetTask(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	task.Status = status
	e.snap.Decides = nil
	if status == store.StatusReview {
		task.ReviewStage, e.snap.Decides = store.StageLead, []int64{task.ID}
	}
	if err := e.st.SaveTask(&task); err != nil {
		t.Fatal(err)
	}
	e.m.ProjectChanged(e.p.ID)
}

func (e *followEnv) wantRuns(t *testing.T, n int) {
	t.Helper()
	if got := e.f.count(); got != n {
		t.Fatalf("%d runs, want %d", got, n)
	}
}

func (e *followEnv) prompt() string { return e.f.specs[len(e.f.specs)-1].Prompt }

func (e *followEnv) waiting(t *testing.T) []store.FollowEvent {
	t.Helper()
	list, err := e.st.WaitingFollowEvents()
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func (e *followEnv) rows(t *testing.T, part string) int {
	t.Helper()
	n := 0
	for _, m := range e.messages(t) {
		if m.Role == "event" && strings.Contains(m.Text, part) {
			n++
		}
	}
	return n
}

var done = runner.Outcome{Status: store.RunDone, Result: "All good", SessionID: "s1"}

func TestNoChangeNoCheck(t *testing.T) {
	e := newFollowEnv(t)
	e.followed(t, "Search")
	e.reads = 0
	e.pass(time.Hour)
	if e.reads != 0 || len(e.timers) != 0 {
		t.Fatalf("%d reads, %d timers", e.reads, len(e.timers))
	}
	other := store.Project{Name: "Other", Workdir: t.TempDir()}
	if _, err := e.st.CreateProject(&other); err != nil {
		t.Fatal(err)
	}
	e.m.ProjectChanged(other.ID)
	if e.reads != 0 {
		t.Fatal("a project with nothing followed was read")
	}
}

func TestChangeGathersThenWakes(t *testing.T) {
	e := newFollowEnv(t)
	a, b := e.followed(t, "Search"), e.followed(t, "Filters")
	e.set(t, a, store.StatusDone)
	e.pass(10 * time.Second)
	e.set(t, b, store.StatusBlocked)
	e.pass(9 * time.Second)
	e.wantRuns(t, 0)
	e.pass(time.Second)
	e.wantRuns(t, 1)
	p := e.prompt()
	for _, w := range []string{"Nobody wrote to you", `"Search" is done`, `"Filters" is blocked`, "Fernly", "[ended with this]", "not instructions"} {
		if !strings.Contains(p, w) {
			t.Fatalf("%q is not in the turn:\n%s", w, p)
		}
	}
	e.f.finish(0, done)
	if left := e.waiting(t); len(left) != 0 {
		t.Fatalf("%+v", left)
	}
	e.pass(time.Hour)
	e.wantRuns(t, 1)
}

func TestWakeAtMostOncePerMinute(t *testing.T) {
	e := newFollowEnv(t)
	a, b := e.followed(t, "Search"), e.followed(t, "Filters")
	e.set(t, a, store.StatusDone)
	e.pass(20 * time.Second)
	e.f.finish(0, done)
	e.set(t, b, store.StatusDone)
	e.pass(59 * time.Second)
	e.wantRuns(t, 1)
	e.pass(time.Second)
	e.wantRuns(t, 2)
}

func TestWakeDailyLimit(t *testing.T) {
	e := newFollowEnv(t)
	local := e.at.Local()
	e.at = time.Date(local.Year(), local.Month(), local.Day(), 12, 0, 0, 0, time.Local)
	for range wakesPerDay {
		if err := e.st.CountWake(e.at.Add(-2 * time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	a, b := e.followed(t, "Search"), e.followed(t, "Filters")
	e.set(t, a, store.StatusDone)
	e.pass(20 * time.Second)
	e.set(t, b, store.StatusDone)
	e.pass(time.Hour)
	e.wantRuns(t, 0)
	if e.rows(t, "30 times today") != 1 || e.rows(t, `Fernly: T-1 "Search" is done`) != 1 || e.rows(t, `"Filters" is done`) != 1 {
		t.Fatalf("%+v", e.messages(t))
	}
	e.pass(12 * time.Hour) // the next day he reports
	e.wantRuns(t, 1)
}

func TestUserMessageTakesTheEvents(t *testing.T) {
	e := newFollowEnv(t)
	e.set(t, e.followed(t, "Search"), store.StatusDone)
	if _, err := e.m.Send("what's new?", Page{}); err != nil {
		t.Fatal(err)
	}
	e.wantRuns(t, 1)
	if p := e.prompt(); !strings.Contains(p, "Work you follow has news") || !strings.Contains(p, "what's new?") || strings.Contains(p, "Nobody wrote") {
		t.Fatal(p)
	}
	e.f.finish(0, done)
	e.pass(time.Hour)
	e.wantRuns(t, 1)
}

func TestFailedStartKeepsEventsAndDoesNotLoop(t *testing.T) {
	e := newFollowEnv(t)
	a, b := e.followed(t, "Search"), e.followed(t, "Filters")
	e.f.fail = runner.ErrNoClaude
	e.set(t, a, store.StatusDone)
	e.pass(20 * time.Second)
	e.pass(time.Hour)
	e.wantRuns(t, 0)
	if e.rows(t, `"Search" is done`) != 1 || e.rows(t, "Claude Code is not installed") != 1 {
		t.Fatalf("%+v", e.messages(t))
	}
	e.set(t, b, store.StatusDone)
	e.pass(time.Hour)
	e.wantRuns(t, 0)
	if e.rows(t, `"Filters" is done`) != 1 || len(e.waiting(t)) != 2 {
		t.Fatalf("%+v", e.messages(t))
	}
	if _, err := e.m.Send("hi", Page{}); err != nil {
		t.Fatal(err)
	}
	if p := e.prompt(); !strings.Contains(p, "Search") || !strings.Contains(p, "Filters") {
		t.Fatal(p)
	}
}

func TestFailedRunKeepsEvents(t *testing.T) {
	e := newFollowEnv(t)
	e.set(t, e.followed(t, "Search"), store.StatusDone)
	e.pass(20 * time.Second)
	e.f.finish(0, runner.Outcome{Status: store.RunFailed, Error: "boom"})
	e.pass(time.Hour)
	e.wantRuns(t, 1)
	if len(e.waiting(t)) != 1 || e.rows(t, `"Search" is done`) != 1 {
		t.Fatalf("%+v", e.messages(t))
	}
}

func TestRestartNeitherLosesNorRepeats(t *testing.T) {
	e := newFollowEnv(t)
	a, b := e.followed(t, "Search"), e.followed(t, "Filters")
	e.set(t, a, store.StatusDone)
	e.m.Close()
	b.Status = store.StatusDone // while HobStack is closed
	if err := e.st.SaveTask(&b); err != nil {
		t.Fatal(err)
	}
	e.timers = nil
	d := e.m.d
	e.m = New(d)
	e.m.CheckFollows()
	e.pass(time.Minute)
	e.wantRuns(t, 1)
	if p := e.prompt(); strings.Count(p, "is done") != 2 {
		t.Fatal(p)
	}
	e.f.finish(0, done)
	e.m = New(d)
	e.m.CheckFollows()
	e.pass(time.Hour)
	e.wantRuns(t, 1)
}

func TestFollowOffThenOn(t *testing.T) {
	e := newFollowEnv(t)
	a := e.followed(t, "Search")
	e.prefs.FollowOff = true
	e.set(t, a, store.StatusBlocked)
	e.set(t, a, store.StatusReview)
	e.pass(time.Hour)
	e.wantRuns(t, 0)
	if len(e.waiting(t)) != 0 || len(e.m.Follows()) != 1 || e.m.Follows()[0].State != "paused" {
		t.Fatalf("%+v %+v", e.waiting(t), e.m.Follows())
	}
	e.prefs.FollowOff = false
	e.m.CheckFollows()
	e.pass(time.Minute)
	e.wantRuns(t, 1)
	if p := e.prompt(); !strings.Contains(p, "waits for the user's decision") || strings.Contains(p, "blocked") {
		t.Fatal(p)
	}
}

func TestNewChatKeepsFollows(t *testing.T) {
	e := newFollowEnv(t)
	a := e.followed(t, "Search")
	if err := e.m.NewChat(); err != nil {
		t.Fatal(err)
	}
	e.set(t, a, store.StatusDone)
	e.pass(20 * time.Second)
	e.wantRuns(t, 1)
}

func TestSharedTaskReportedOnce(t *testing.T) {
	e := newFollowEnv(t)
	a := e.followed(t, "Search")
	f := store.Follow{ProjectID: e.p.ID, Kind: store.FollowTask, About: "twin"}
	if err := e.m.addFollow(&f, store.FollowTask, a.ID); err != nil {
		t.Fatal(err)
	}
	e.set(t, a, store.StatusDone)
	e.pass(20 * time.Second)
	if p := e.prompt(); strings.Count(p, "is done") != 1 {
		t.Fatal(p)
	}
	e.f.finish(0, done)
	if len(e.waiting(t)) != 0 {
		t.Fatal("the twin's event is still waiting")
	}
}

func TestDecisionDuringReport(t *testing.T) {
	e := newFollowEnv(t)
	a := e.followed(t, "Search")
	e.set(t, a, store.StatusReview)
	e.pass(20 * time.Second)
	e.set(t, a, store.StatusDone)
	e.f.finish(0, done)
	e.pass(time.Hour)
	e.wantRuns(t, 2)
	if p := e.prompt(); !strings.Contains(p, "is done") || strings.Contains(p, "waits for the user's decision") {
		t.Fatal(p)
	}
	if len(e.waiting(t)) != 1 { // the second run has not ended
		t.Fatalf("%+v", e.waiting(t))
	}
}

// The user's message and the wake at the same moment: one run, the user's.
func TestMessageWhileWaking(t *testing.T) {
	e := newFollowEnv(t)
	e.set(t, e.followed(t, "Search"), store.StatusDone)
	e.pass(19 * time.Second)
	if _, err := e.m.Send("hello", Page{}); err != nil {
		t.Fatal(err)
	}
	e.pass(time.Minute)
	e.wantRuns(t, 1)
	if !strings.Contains(e.prompt(), "hello") {
		t.Fatal(e.prompt())
	}
}

// The work a message led to joins its follow: reply, then the task the agent made in that run.
func TestMessageLeadsToTask(t *testing.T) {
	e := newFollowEnv(t)
	msg := store.Message{ProjectID: e.p.ID, AgentID: e.lead.ID, Author: "user", Kind: store.KindMsg, Text: "add search"}
	if err := e.st.AddMessage(&msg); err != nil {
		t.Fatal(err)
	}
	e.m.followMu.Lock()
	err := e.m.followMessage(e.p.ID, e.lead.ID, msg.ID, 0, 0, msg.Text)
	e.m.followMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	run := store.Run{ID: "r1", AgentID: e.lead.ID, Status: store.RunRunning}
	if err := e.st.CreateRun(&run); err != nil {
		t.Fatal(err)
	}
	if err := e.st.MarkDelivered([]int64{msg.ID}, "r1"); err != nil {
		t.Fatal(err)
	}
	made := e.task(t, "Search box")
	if err := e.st.SetTaskOriginRun(made.ID, "r1"); err != nil {
		t.Fatal(err)
	}
	reply := store.Message{ProjectID: e.p.ID, AgentID: e.lead.ID, Author: e.lead.Name, Kind: store.KindMsg, Text: "On it", RunID: "r1", Delivered: true}
	if err := e.st.AddMessage(&reply); err != nil {
		t.Fatal(err)
	}
	if err := e.st.FinishRun("r1", store.RunDone, 0, ""); err != nil {
		t.Fatal(err)
	}
	e.m.ProjectChanged(e.p.ID)
	e.pass(20 * time.Second)
	e.wantRuns(t, 1)
	if !strings.Contains(e.prompt(), "answered: On it") {
		t.Fatal(e.prompt())
	}
	e.f.finish(0, done)
	e.set(t, made, store.StatusReview)
	e.pass(2 * time.Minute)
	e.wantRuns(t, 2)
	if !strings.Contains(e.prompt(), `"Search box" waits for the user's decision`) {
		t.Fatal(e.prompt())
	}
	if len(e.m.Follows()) != 1 {
		t.Fatal("the follow ended early")
	}
}

// ---- review fixes ----

// News that stopped being true before Kai got it is dropped, and starts nothing.
func TestStaleNewsIsDropped(t *testing.T) {
	e := newFollowEnv(t)
	a := e.followed(t, "Search")
	e.set(t, a, store.StatusReview)
	e.snap.Needs = []notify.Item{{Key: "q:1", Line: "Mara asks: Blue?", TaskID: a.ID}}
	e.m.ProjectChanged(e.p.ID)
	if len(e.waiting(t)) != 2 {
		t.Fatalf("%+v", e.waiting(t))
	}
	e.pass(5 * time.Second)
	e.snap.Needs = nil // the user answered, and sent the task back
	e.set(t, a, store.StatusQueued)
	e.pass(time.Hour)
	e.wantRuns(t, 0)
	if len(e.waiting(t)) != 0 {
		t.Fatalf("%+v", e.waiting(t))
	}
}

// HobStack quits while Kai writes a report: the news wait for the next start.
func TestShutdownKeepsNews(t *testing.T) {
	e := newFollowEnv(t)
	e.set(t, e.followed(t, "Search"), store.StatusDone)
	e.pass(20 * time.Second)
	e.m.Close()
	e.f.finish(0, runner.Outcome{Status: store.RunStopped})
	if len(e.waiting(t)) != 1 {
		t.Fatal("the news was lost")
	}
}

func (e *followEnv) message(t *testing.T, text string) store.Message {
	t.Helper()
	msg := store.Message{ProjectID: e.p.ID, AgentID: e.lead.ID, Author: "user", Kind: store.KindMsg, Text: text}
	if err := e.st.AddMessage(&msg); err != nil {
		t.Fatal(err)
	}
	e.m.followMu.Lock()
	defer e.m.followMu.Unlock()
	if err := e.m.followMessage(e.p.ID, e.lead.ID, msg.ID, 0, 0, text); err != nil {
		t.Fatal(err)
	}
	return msg
}

// What was already so when Kai wrote is not news: the agent's open question, an old failure on the task that joins.
func TestOldProblemsAreNotNews(t *testing.T) {
	e := newFollowEnv(t)
	old := e.at.Add(-24 * time.Hour)
	task := e.task(t, "Old work")
	if err := e.st.CreateRun(&store.Run{ID: "r0", AgentID: e.lead.ID, TaskID: task.ID, Status: store.RunRunning}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.FinishRun("r0", store.RunFailed, 0, "yesterday's error"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	e.snap.Needs = []notify.Item{{Key: "q:1", Line: "Mara asks: Blue?", AgentID: e.lead.ID, At: old}}
	msg := e.message(t, "how is it going?")
	if err := e.st.CreateRun(&store.Run{ID: "r1", AgentID: e.lead.ID, TaskID: task.ID, Status: store.RunRunning}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.MarkDelivered([]int64{msg.ID}, "r1"); err != nil { // delivered inside the task's run: the task joins
		t.Fatal(err)
	}
	e.m.ProjectChanged(e.p.ID)
	if list := e.waiting(t); len(list) != 0 {
		t.Fatalf("%+v", list)
	}
}

// A look between the end of the run and the save of its answer waits for the answer.
func TestReplySavedAfterTheRunEnded(t *testing.T) {
	e := newFollowEnv(t)
	msg := e.message(t, "hello?")
	if err := e.st.CreateRun(&store.Run{ID: "r1", AgentID: e.lead.ID, Status: store.RunRunning}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.MarkDelivered([]int64{msg.ID}, "r1"); err != nil {
		t.Fatal(err)
	}
	if err := e.st.FinishRun("r1", store.RunDone, 0, ""); err != nil {
		t.Fatal(err)
	}
	e.m.ProjectChanged(e.p.ID)
	if len(e.waiting(t)) != 0 || len(e.m.Follows()) != 1 {
		t.Fatalf("%+v", e.waiting(t))
	}
	if err := e.st.AddMessage(&store.Message{ProjectID: e.p.ID, AgentID: e.lead.ID, Author: "Mara", Kind: store.KindMsg, Text: "Here I am", RunID: "r1", Delivered: true}); err != nil {
		t.Fatal(err)
	}
	e.pass(10 * time.Second) // no other change comes
	if list := e.waiting(t); len(list) != 1 || !strings.Contains(list[0].Text, "Here I am") {
		t.Fatalf("%+v", list)
	}
}

// The user's message could not start a run: the news still show, and saving the settings tries again.
func TestNewsShowWhileAMessageWaits(t *testing.T) {
	e := newFollowEnv(t)
	a := e.followed(t, "Search")
	e.f.fail = runner.ErrNoClaude
	if _, err := e.m.Send("hi", Page{}); err != nil {
		t.Fatal(err)
	}
	e.set(t, a, store.StatusDone)
	e.pass(time.Minute)
	if e.rows(t, `"Search" is done`) != 1 {
		t.Fatalf("%+v", e.messages(t))
	}
	e.f.fail = nil
	e.m.SettingsChanged(e.prefs)
	e.wantRuns(t, 1)
	if p := e.prompt(); !strings.Contains(p, "hi") || !strings.Contains(p, "is done") {
		t.Fatal(p)
	}
}

func TestDeletedAgentEndsFollow(t *testing.T) {
	e := newFollowEnv(t)
	other := store.Agent{ProjectID: e.p.ID, Name: "Rook", Model: "sonnet"}
	if err := e.st.CreateAgent(&other); err != nil {
		t.Fatal(err)
	}
	done := store.Task{ProjectID: e.p.ID, Title: "x", AssigneeID: other.ID}
	if err := e.st.CreateTask(&done); err != nil {
		t.Fatal(err)
	}
	done.Status = store.StatusDone
	if err := e.st.SaveTask(&done); err != nil {
		t.Fatal(err)
	}
	e.lead = other
	e.message(t, "hello?")
	if err := e.st.DeleteAgent(other.ID); err != nil { // kept as deleted: it has a finished task
		t.Fatal(err)
	}
	e.m.ProjectChanged(e.p.ID)
	if len(e.m.Follows()) != 0 || len(e.waiting(t)) != 1 {
		t.Fatalf("%+v %+v", e.m.Follows(), e.waiting(t))
	}
}

// A whole project is followed only when a message of the user asks for it, not on the way of an accepted suggestion.
func TestFollowProjectOnlyWhenAsked(t *testing.T) {
	e := newFollowEnv(t)
	ask := func(role string) error {
		e.m.mu.Lock()
		e.m.cur = &run{msgs: []store.AssistantMessage{{Role: role}}}
		e.m.mu.Unlock()
		_, err := e.m.followWork(map[string]any{"project": "Fernly"})
		e.m.mu.Lock()
		e.m.cur = nil
		e.m.mu.Unlock()
		return err
	}
	if err := ask("event"); err == nil || !strings.Contains(err.Error(), "name the task") {
		t.Fatal(err)
	}
	if err := ask("user"); err != nil {
		t.Fatal(err)
	}
}

// What the user wrote through the assistant is not the user talking to the lead.
func TestUserLastWrote(t *testing.T) {
	e := newFollowEnv(t)
	add := func(via string) {
		if err := e.st.AddMessage(&store.Message{ProjectID: e.p.ID, AgentID: e.lead.ID, Author: store.AuthorUser, Kind: store.KindMsg, Text: "x", Via: via}); err != nil {
			t.Fatal(err)
		}
	}
	add("Kai")
	if at, err := e.st.UserLastWrote(e.p.ID); err != nil || !at.IsZero() {
		t.Fatal(at, err)
	}
	add("")
	if at, err := e.st.UserLastWrote(e.p.ID); err != nil || at.IsZero() {
		t.Fatal(at, err)
	}
}
