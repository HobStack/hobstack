package web

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"hobstack/internal/appprefs"
	"hobstack/internal/assistant"
	"hobstack/internal/mcp"
	"hobstack/internal/runner"
	"hobstack/internal/store"
)

// kaiStarter keeps the runs of the assistant, so a test can end them.
type kaiStarter struct {
	mu    sync.Mutex
	specs []runner.Spec
	done  []func(runner.Outcome)
}

func (f *kaiStarter) Start(s runner.Spec, d func(runner.Outcome)) (*runner.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.specs, f.done = append(f.specs, s), append(f.done, d)
	return nil, nil
}
func (f *kaiStarter) Stop(string) error { return nil }

type kaiEnv struct {
	*env
	am      *assistant.Manager
	st      *kaiStarter
	mode    string
	off     bool
	at      time.Time
	timers  []func()
	reports []string
	p       store.Project
	lead    store.Agent
}

// followEnv: the server's own routes and snapshot, a clock that stands still until wake()
func followEnv(t *testing.T, mode string) *kaiEnv {
	t.Helper()
	e := &kaiEnv{env: setup(t), st: &kaiStarter{}, mode: mode, at: time.Now()}
	e.srv.SetApp("", t.TempDir(), t.TempDir(), "", func() {})
	e.am = assistant.New(assistant.Deps{
		Starter: e.st, DB: e.env.st, BaseURL: "http://127.0.0.1:1", Dir: filepath.Join(t.TempDir(), "assistant"),
		Prefs:    func() appprefs.Assistant { return appprefs.Assistant{Mode: e.mode, FollowOff: e.off} },
		APIDo:    e.srv.InternalDo,
		Snapshot: e.srv.ProjectSnapshot,
		Report:   func(title, body string) { e.reports = append(e.reports, title+"|"+body) },
		Now:      func() time.Time { return e.at },
		After:    func(_ time.Duration, f func()) { e.timers = append(e.timers, f) },
		Publish:  func(ev assistant.Event) { e.srv.hub.PublishApp("assistant", ev) },
	})
	e.srv.SetAssistant(e.am)
	e.p = e.pausedProject(t)
	agents, _ := e.env.st.ListAgents(e.p.ID)
	e.lead = agents[0]
	return e
}

func (e *kaiEnv) follows(t *testing.T) []assistant.FollowView { t.Helper(); return e.am.Follows() }

func (e *kaiEnv) news(t *testing.T) []store.FollowEvent {
	t.Helper()
	e.am.ProjectChanged(e.p.ID)
	list, err := e.env.st.WaitingFollowEvents()
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// wake lets the news gather and returns the run HobStack started by itself
func (e *kaiEnv) wake(t *testing.T) string {
	t.Helper()
	before := len(e.st.specs)
	e.am.ProjectChanged(e.p.ID)
	e.at = e.at.Add(2 * time.Minute)
	timers := e.timers
	e.timers = nil
	for _, f := range timers {
		f()
	}
	if len(e.st.specs) != before+1 || !strings.Contains(e.st.specs[before].Prompt, "Nobody wrote to you") {
		t.Fatalf("no woken run (%d runs)", len(e.st.specs))
	}
	return e.st.specs[before].ID
}

func (e *kaiEnv) call(t *testing.T, run, tool string, args map[string]any) (string, error) {
	t.Helper()
	b := e.am.Wrap(e.srv.team).(interface {
		AssistantTool(mcp.Caller, string, map[string]any) (string, error)
	})
	return b.AssistantTool(mcp.Caller{AssistantRunID: run}, tool, args)
}

func (e *kaiEnv) must(t *testing.T, run, tool string, args map[string]any, want string) {
	t.Helper()
	args["project"] = e.p.Name
	out, err := e.call(t, run, tool, args)
	if err != nil || !strings.Contains(out, want) {
		t.Fatalf("%s: %q %v, want %q", tool, out, err, want)
	}
}

// userRun starts a run the user asked for
func (e *kaiEnv) userRun(t *testing.T) string {
	t.Helper()
	if _, err := e.am.Send("do it", assistant.Page{}); err != nil {
		t.Fatal(err)
	}
	return e.st.specs[len(e.st.specs)-1].ID
}

func (e *kaiEnv) end(status string) {
	i := len(e.st.specs) - 1
	e.st.done[i](runner.Outcome{RunID: e.st.specs[i].ID, Status: status, Result: "The search works.", SessionID: "s"})
}

func TestMessageIsFollowed(t *testing.T) {
	e := followEnv(t, "direct")
	run := e.userRun(t)
	e.must(t, run, "message_agent", map[string]any{"text": "quiet one", "follow": false}, "Done")
	if len(e.follows(t)) != 0 {
		t.Fatal("follow: false was followed")
	}
	e.must(t, run, "message_agent", map[string]any{"text": "add search"}, "The project's team is stopped")
	// it is told which one it is, so it never says "if the team is stopped"
	if err := e.env.st.SetPaused(e.p.ID, false); err != nil {
		t.Fatal(err)
	}
	e.must(t, run, "message_agent", map[string]any{"text": "and filters"}, "The project's team is running")
	if err := e.env.st.SetPaused(e.p.ID, true); err != nil {
		t.Fatal(err)
	}
	if f := e.follows(t); len(f) != 1 || f[0].Kind != "message" || f[0].AgentID != e.lead.ID || f[0].State != "waiting for an answer" {
		t.Fatalf("%+v", f)
	}
	e.am.StopFollowing(e.follows(t)[0].ID)

	e.mode = "ask"
	out, err := e.call(t, run, "message_agent", map[string]any{"project": e.p.Name, "text": "add search"})
	if err != nil {
		t.Fatal(err)
	}
	if len(e.follows(t)) != 0 {
		t.Fatal("followed before Apply")
	}
	if code, _, raw := e.batch(t, batchID(t, out), "apply"); code != 200 {
		t.Fatal(raw)
	}
	if len(e.follows(t)) != 1 {
		t.Fatal("not followed after Apply")
	}
}

func TestCreateTaskFollow(t *testing.T) {
	e := followEnv(t, "direct")
	run := e.userRun(t)
	e.must(t, run, "create_task", map[string]any{"title": "Quiet", "assignee": "Lead"}, "Done")
	if len(e.follows(t)) != 0 {
		t.Fatal("followed without follow")
	}
	e.must(t, run, "create_task", map[string]any{"title": "Search", "assignee": "Lead", "follow": true}, "Done")
	if f := e.follows(t); len(f) != 1 || f[0].TaskID == 0 || !strings.Contains(f[0].Title, "Search") || f[0].State != "waiting for Start team" {
		t.Fatalf("%+v", f)
	}
}

func TestFollowTools(t *testing.T) {
	e := followEnv(t, "ask")
	task := e.reviewTask(t, e.p, e.lead, "Search")
	run := e.userRun(t)
	e.must(t, run, "follow_work", map[string]any{"task": task.Ref()}, "You follow "+task.Ref())
	e.must(t, run, "follow_work", map[string]any{"task": task.Ref()}, "already")
	e.must(t, run, "follow_work", map[string]any{}, "whole project")
	e.must(t, run, "follow_work", map[string]any{}, "already")
	f := e.follows(t)
	if len(f) != 2 || f[1].State != "in review" {
		t.Fatalf("%+v", f)
	}
	if n := e.news(t); len(n) != 0 {
		t.Fatalf("what already was so is news: %+v", n)
	}
	e.must(t, run, "get_overview", map[string]any{}, `"follows"`)
	if _, err := e.call(t, run, "stop_following", map[string]any{"follow": float64(f[0].ID)}); err != nil {
		t.Fatal(err)
	}
	if len(e.follows(t)) != 1 {
		t.Fatal("still followed")
	}
	if _, err := e.call(t, run, "stop_following", map[string]any{"follow": float64(999)}); err == nil {
		t.Fatal("an unknown follow was stopped")
	}
}

func TestStartTeamAsks(t *testing.T) {
	e := followEnv(t, "direct")
	run := e.userRun(t)
	e.must(t, run, "start_team", map[string]any{}, "Proposed")
	e.must(t, run, "start_team", map[string]any{"user_asked": true}, "Done")
	e.do(t, "POST", "/api/projects/"+itoa(e.p.ID)+"/stop", map[string]any{})

	task := e.reviewTask(t, e.p, e.lead, "Search")
	e.must(t, run, "follow_work", map[string]any{"task": task.Ref()}, "You follow")
	e.do(t, "POST", "/api/tasks/"+itoa(task.ID)+"/decide", map[string]any{"action": "accept"})
	e.end("done")
	e.must(t, e.wake(t), "start_team", map[string]any{"user_asked": true}, "Proposed")
}

func TestWokenRunLimits(t *testing.T) {
	e := followEnv(t, "direct")
	e.st.specs = nil
	run := e.userRun(t)
	task := e.reviewTask(t, e.p, e.lead, "Search")
	other := e.reviewTask(t, e.p, e.lead, "Unrelated")
	e.must(t, run, "follow_work", map[string]any{"task": task.Ref()}, "You follow")
	e.do(t, "POST", "/api/tasks/"+itoa(task.ID)+"/decide", map[string]any{"action": "send_back", "feedback": "more"})
	e.news(t)
	got, _ := e.env.st.GetTask(task.ID)
	got.Status, got.ReviewStage = store.StatusReview, store.StageLead
	if err := e.env.st.SaveTask(&got); err != nil {
		t.Fatal(err)
	}
	e.end("done")
	run = e.wake(t)

	for _, tool := range []string{"open_page", "draft_bug_report"} {
		if _, err := e.call(t, run, tool, map[string]any{"route": "#/library", "title": "x", "body": "y"}); err == nil || !strings.Contains(err.Error(), "nobody") {
			t.Fatalf("%s: %v", tool, err)
		}
	}
	e.must(t, run, "decide_task", map[string]any{"task": other.Ref(), "decision": "accept"}, "Proposed")
	e.must(t, run, "update_project", map[string]any{"goal": "new goal"}, "Proposed")
	e.must(t, run, "create_task", map[string]any{"title": "More"}, "Proposed")
	e.must(t, run, "delete_task", map[string]any{"task": task.Ref()}, "Proposed")
	e.must(t, run, "comment_task", map[string]any{"task": task.Ref(), "text": "one"}, "Done")
	e.must(t, run, "message_agent", map[string]any{"text": "two"}, "Done")
	e.must(t, run, "comment_task", map[string]any{"task": task.Ref(), "text": "three"}, "Done")
	e.must(t, run, "comment_task", map[string]any{"task": task.Ref(), "text": "four"}, "Done")
	e.must(t, run, "decide_task", map[string]any{"task": task.Ref(), "decision": "accept"}, "Done")
	out, err := e.call(t, run, "comment_task", map[string]any{"project": e.p.Name, "task": task.Ref(), "text": "six"})
	if err != nil || !strings.Contains(out, "Proposed") || !strings.Contains(out, "5 things") {
		t.Fatalf("%q %v", out, err)
	}
	if code, _, raw := e.batch(t, batchID(t, out), "apply"); code != 200 { // the user's word: he may go on
		t.Fatal(raw)
	}
	e.must(t, run, "comment_task", map[string]any{"task": task.Ref(), "text": "seven"}, "Done")
}

func TestOwnActionDoesNotWake(t *testing.T) {
	e := followEnv(t, "direct")
	run := e.userRun(t)
	task := e.reviewTask(t, e.p, e.lead, "Search")
	e.must(t, run, "follow_work", map[string]any{"task": task.Ref()}, "You follow")
	e.must(t, run, "decide_task", map[string]any{"task": task.Ref(), "decision": "accept"}, "Done")
	if n := e.news(t); len(n) != 0 {
		t.Fatalf("his own decision is news: %+v", n)
	}
	if len(e.follows(t)) != 0 {
		t.Fatal("the follow of a done task is open")
	}
}

// deliver: a run of the lead takes the waiting messages and answers
func (e *kaiEnv) deliver(t *testing.T, runID, reply string) {
	t.Helper()
	msgs, err := e.env.st.ListMessages(e.lead.ID)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, m := range msgs {
		if !m.Delivered {
			ids = append(ids, m.ID)
		}
	}
	if err := e.env.st.CreateRun(&store.Run{ID: runID, AgentID: e.lead.ID, Status: store.RunRunning}); err != nil {
		t.Fatal(err)
	}
	if err := e.env.st.MarkDelivered(ids, runID); err != nil {
		t.Fatal(err)
	}
	if err := e.env.st.AddMessage(&store.Message{ProjectID: e.p.ID, AgentID: e.lead.ID, Author: e.lead.Name, Kind: store.KindMsg, Text: reply, RunID: runID, Delivered: true}); err != nil {
		t.Fatal(err)
	}
	if err := e.env.st.FinishRun(runID, store.RunDone, 0, ""); err != nil {
		t.Fatal(err)
	}
}

func TestReplyReopensFollow(t *testing.T) {
	e := followEnv(t, "direct")
	run := e.userRun(t)
	e.must(t, run, "message_agent", map[string]any{"text": "how is search?"}, "Done")
	e.end("done")
	id := e.follows(t)[0].ID
	e.deliver(t, "r1", "Which one?")
	run = e.wake(t)
	if !strings.Contains(e.st.specs[len(e.st.specs)-1].Prompt, "answered: Which one?") || len(e.follows(t)) != 0 {
		t.Fatalf("%+v", e.follows(t))
	}
	e.must(t, run, "message_agent", map[string]any{"text": "the products one"}, "Done")
	if f := e.follows(t); len(f) != 1 || f[0].ID != id {
		t.Fatalf("%+v", f)
	}
	e.end("done")
	if len(e.reports) != 1 || !strings.Contains(e.reports[0], e.p.Name) || !strings.Contains(e.reports[0], "The search works.") {
		t.Fatalf("%q", e.reports)
	}
	e.deliver(t, "r2", "It works")
	e.wake(t)
	if !strings.Contains(e.st.specs[len(e.st.specs)-1].Prompt, "already did 1 of the 5") {
		t.Fatal(e.st.specs[len(e.st.specs)-1].Prompt)
	}
}

func TestFollowsAPI(t *testing.T) {
	e := followEnv(t, "ask")
	task := e.reviewTask(t, e.p, e.lead, "Search")
	e.must(t, e.userRun(t), "follow_work", map[string]any{"task": task.Ref()}, "You follow")
	list := func() []assistant.FollowView {
		code, raw := e.do(t, "GET", "/api/assistant", nil)
		var v struct {
			Follows []assistant.FollowView `json:"follows"`
		}
		if err := json.Unmarshal(raw, &v); err != nil || code != 200 || v.Follows == nil {
			t.Fatalf("%d %s", code, raw)
		}
		return v.Follows
	}
	f := list()
	if len(f) != 1 || f[0].TaskID != task.ID || f[0].ProjectID != e.p.ID {
		t.Fatalf("%+v", f)
	}
	for _, want := range []int{204, 404} { // the second time it is no longer followed
		if code, raw := e.do(t, "DELETE", "/api/assistant/follows/"+itoa(f[0].ID), nil); code != want {
			t.Fatalf("%d %s", code, raw)
		}
	}
	if len(list()) != 0 {
		t.Fatal("still listed")
	}
	if code, raw := e.do(t, "PUT", "/api/assistant/settings", map[string]any{"followOff": true}); code != 200 || !strings.Contains(string(raw), `"followOff":true`) {
		t.Fatalf("%d %s", code, raw)
	}
	if code, raw := e.do(t, "PUT", "/api/assistant/settings", map[string]any{"mode": "ask"}); code != 200 || !strings.Contains(string(raw), `"followOff":true`) {
		t.Fatalf("lost: %d %s", code, raw)
	}
}

func TestKaiReportNotification(t *testing.T) {
	e := setup(t)
	e.srv.SetApp("", t.TempDir(), t.TempDir(), "", func() {})
	var sent []string
	report := func() int {
		sent = nil
		e.srv.KaiReport("Kai · Fernly", "Search is done", func(title, body string) { sent = append(sent, title+"|"+body) })
		return len(sent)
	}
	if report() != 1 || sent[0] != "Kai · Fernly|Search is done" {
		t.Fatalf("%q", sent)
	}
	look := func(kai, focused bool) {
		if code, raw := e.do(t, "POST", "/api/app/viewing", map[string]any{"client": "a", "project": 0, "kai": kai, "focused": focused}); code != 204 {
			t.Fatalf("%d %s", code, raw)
		}
	}
	look(true, true)
	if report() != 0 {
		t.Fatal("notified while the user looks at Kai")
	}
	look(true, false)
	if report() != 1 {
		t.Fatal("not notified without focus")
	}
	look(false, true)
	if report() != 1 {
		t.Fatal("not notified on another page")
	}
	code, raw := e.do(t, "PUT", "/api/app/notify", map[string]any{"kai": false})
	if code != 200 || !strings.Contains(string(raw), `"notifyKai":false`) || !strings.Contains(string(raw), `"notifyDone":true`) {
		t.Fatalf("%d %s", code, raw)
	}
	if report() != 0 {
		t.Fatal("notified with the switch off")
	}
}

// The snapshot says whose item it is and which tasks wait for the user.
func TestNotifySnapshotFollowFields(t *testing.T) {
	e := followEnv(t, "ask")
	task := e.reviewTask(t, e.p, e.lead, "Search")
	if err := e.env.st.AddQuestion(&store.Question{ProjectID: e.p.ID, AgentID: e.lead.ID, Text: "Blue?"}); err != nil {
		t.Fatal(err)
	}
	s, err := e.srv.ProjectSnapshot(e.p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Decides) != 1 || s.Decides[0] != task.ID || len(s.Needs) != 1 || s.Needs[0].AgentID != e.lead.ID {
		t.Fatalf("%+v", s)
	}
}

// A woken run can't widen what it may do by itself: no new follows, and a chat it opens counts with the follow it came from.
func TestWokenRunCannotWidenItsMandate(t *testing.T) {
	e := followEnv(t, "direct")
	e.must(t, e.userRun(t), "follow_work", map[string]any{}, "whole project")
	project := e.follows(t)[0].ID
	e.end("done")
	if err := e.env.st.AddQuestion(&store.Question{ProjectID: e.p.ID, AgentID: e.lead.ID, Text: "Blue?"}); err != nil {
		t.Fatal(err)
	}
	run := e.wake(t)
	for tool, args := range map[string]map[string]any{"follow_work": {"project": e.p.Name}, "stop_following": {"follow": float64(project)}} {
		if _, err := e.call(t, run, tool, args); err == nil || !strings.Contains(err.Error(), "nobody") {
			t.Fatalf("%s: %v", tool, err)
		}
	}
	for range 2 {
		e.must(t, run, "message_agent", map[string]any{"text": "go on"}, "Done")
	}
	for _, f := range e.follows(t) {
		got, _ := e.env.st.GetFollow(f.ID)
		if got.Exchanges != 2 {
			t.Fatalf("%s follow: %d exchanges", got.Kind, got.Exchanges)
		}
	}
}

// With Follow work off he must not promise to come back.
func TestFollowOffIsSaid(t *testing.T) {
	e := followEnv(t, "direct")
	run := e.userRun(t)
	e.off = true
	e.must(t, run, "message_agent", map[string]any{"text": "hi"}, "Following work is off")
	e.must(t, run, "create_task", map[string]any{"title": "a", "assignee": "Lead", "follow": true}, "Following work is off")
}
