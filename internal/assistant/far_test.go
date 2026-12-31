package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"hobstack/internal/appprefs"
	"hobstack/internal/remote"
	"hobstack/internal/store"
)

// fakeMachines: one other computer, whose HobStack is another env in the same test.
type fakeMachines struct {
	there *followEnv
	mu    sync.Mutex
	state string
	old   bool // its HobStack is from before /api/agents/{id}/work
	gone  bool
	open  int // streams open now
	posts int
	tell  func(projectID int64)
}

func (f *fakeMachines) List() []remote.Status {
	st, err := f.Get("win1")
	if err != nil {
		return nil
	}
	return []remote.Status{st}
}

func (f *fakeMachines) Get(id string) (remote.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id != "win1" || f.gone {
		return remote.Status{}, remote.ErrNotFound
	}
	return remote.Status{ID: "win1", Name: "Desktop", State: f.state}, nil
}

func (f *fakeMachines) Proxy(_ context.Context, id, method, path string, body []byte) (int, []byte, error) {
	if st, err := f.Get(id); err != nil || st.State != remote.StateConnected {
		return 0, nil, errors.New("Desktop is not connected")
	}
	e := f.there
	work := fmt.Sprintf("/api/agents/%d/work?messages=", e.lead.ID)
	switch {
	case method == "GET" && path == "/api/projects":
		return 200, fmt.Appendf(nil, `[{"id":%d,"name":"Fernly","paused":false,"team":[{"id":%d,"name":%q,"isRoot":true},{"id":99,"name":"Rook","isRoot":false}]}]`,
			e.p.ID, e.lead.ID, e.lead.Name), nil
	case method == "GET" && strings.HasPrefix(path, work):
		if f.old {
			return 404, []byte(`404 page not found`), nil
		}
		var ids []int64
		_ = json.Unmarshal([]byte("["+strings.ReplaceAll(strings.TrimPrefix(path, work), "%2C", ",")+"]"), &ids)
		out, err := e.m.MessageWork(e.lead.ID, ids)
		if err != nil {
			return 500, []byte(`{"error":"x"}`), nil
		}
		data, _ := json.Marshal(out)
		return 200, data, nil
	case method == "POST" && path == fmt.Sprintf("/api/agents/%d/messages", e.lead.ID):
		var in struct{ Text string }
		_ = json.Unmarshal(body, &in)
		msg := store.Message{ProjectID: e.p.ID, AgentID: e.lead.ID, Author: "user", Kind: store.KindMsg, Text: in.Text}
		if err := e.st.AddMessage(&msg); err != nil {
			return 500, nil, err
		}
		f.posts++
		return 201, fmt.Appendf(nil, `{"id":%d}`, msg.ID), nil
	}
	return 404, []byte(`{"error":"no such route"}`), nil
}

func (f *fakeMachines) Listen(ctx context.Context, _ string, opened func(), onProject func(int64)) error {
	f.mu.Lock()
	f.open++
	f.tell = onProject
	f.mu.Unlock()
	opened()
	<-ctx.Done()
	f.mu.Lock()
	f.open--
	f.mu.Unlock()
	return ctx.Err()
}

func (f *fakeMachines) streams() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.open
}

func soon(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("never: " + what)
}

// newFarEnv: here (its own project has the same ids as the one there, so nothing may mix them up) and the computer there
func newFarEnv(t *testing.T) (here *followEnv, far *fakeMachines) {
	here = newFollowEnv(t)
	far = &fakeMachines{there: newFollowEnv(t), state: remote.StateConnected}
	var clock sync.Mutex // the looks run on their own goroutines
	at := here.at
	here.m.d.Now = func() time.Time { clock.Lock(); defer clock.Unlock(); return at }
	here.m.d.After = func(time.Duration, func()) {}
	here.m.d.Machines = far
	here.prefs.Mode = appprefs.AssistantMixed
	t.Cleanup(here.m.Close)
	return here, far
}

func (e *followEnv) sendFar(t *testing.T) string {
	t.Helper()
	out, err := e.m.Change("", "message_agent", map[string]any{"machine": "desktop", "project": "fernly", "text": "Test the branch on Windows", "user_asked": true})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// answer: the lead there reads the message in a run, makes a task and answers
func (f *fakeMachines) answer(t *testing.T) store.Task {
	t.Helper()
	e := f.there
	if err := e.st.CreateRun(&store.Run{ID: "r1", AgentID: e.lead.ID, Status: store.RunRunning}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.MarkDelivered([]int64{1}, "r1"); err != nil {
		t.Fatal(err)
	}
	made := e.task(t, "Windows test")
	if err := e.st.SetTaskOriginRun(made.ID, "r1"); err != nil {
		t.Fatal(err)
	}
	if err := e.st.AddMessage(&store.Message{ProjectID: e.p.ID, AgentID: e.lead.ID, Author: e.lead.Name, Kind: store.KindMsg, Text: "On it", RunID: "r1", Delivered: true}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.FinishRun("r1", store.RunDone, 0, ""); err != nil {
		t.Fatal(err)
	}
	return made
}

func texts(list []store.FollowEvent) string {
	var out []string
	for _, e := range list {
		out = append(out, e.Text)
	}
	return strings.Join(out, "\n")
}

func TestFarMessageAndItsWork(t *testing.T) {
	e, far := newFarEnv(t)
	if out := e.sendFar(t); !strings.Contains(out, "Done #") || far.posts != 1 {
		t.Fatal(out, far.posts)
	}
	soon(t, "the stream opens", func() bool { return far.streams() == 1 })
	v := e.m.Follows()
	if len(v) != 1 || v[0].MachineID != "win1" || v[0].Machine != "Desktop" || v[0].Project != "Fernly" || v[0].State != "waiting for an answer" {
		t.Fatalf("%+v", v)
	}
	made := far.answer(t)
	far.tell(far.there.p.ID)
	soon(t, "its answer is news", func() bool { return strings.Contains(texts(e.waiting(t)), "answered: On it") })
	soon(t, "the task shows", func() bool {
		v := e.m.Follows()
		return len(v) == 1 && v[0].TaskID == made.ID && v[0].State == "queued"
	})
	news := e.m.newsText(e.waiting(t))
	if !strings.Contains(news, "project Fernly (Desktop)") || !strings.Contains(news, fmt.Sprintf("#/m/win1/p/%d/tasks/%d", far.there.p.ID, made.ID)) {
		t.Fatal(news)
	}

	made.Status, made.Outcome = store.StatusDone, "All green on Windows"
	if err := far.there.st.SaveTask(&made); err != nil {
		t.Fatal(err)
	}
	far.tell(far.there.p.ID)
	soon(t, "the end is news", func() bool { return strings.Contains(texts(e.waiting(t)), "is done. Outcome: All green on Windows") })
	soon(t, "nothing followed there: the stream closes", func() bool { return far.streams() == 0 && len(e.m.Follows()) == 0 })
	if items, _ := far.there.st.OpenFollows(0); len(items) != 0 {
		t.Fatal("asking how the work stands saved something there")
	}
}

// The other computer is away while the work ends: nothing is lost, the next connection tells it.
func TestFarAwayThenBack(t *testing.T) {
	e, far := newFarEnv(t)
	e.sendFar(t)
	soon(t, "the stream opens", func() bool { return far.streams() == 1 })
	far.mu.Lock()
	far.state = remote.StateFailed
	far.mu.Unlock()
	e.m.MachinesChanged()
	soon(t, "the stream closes", func() bool { return far.streams() == 0 })
	if v := e.m.Follows(); v[0].State != "not connected" {
		t.Fatalf("%+v", v)
	}
	far.answer(t)
	far.mu.Lock()
	far.state = remote.StateConnected
	far.mu.Unlock()
	e.m.MachinesChanged()
	soon(t, "the answer arrives", func() bool { return strings.Contains(texts(e.waiting(t)), "On it") })
}

func TestFarRefusals(t *testing.T) {
	e, far := newFarEnv(t)
	for want, args := range map[string]map[string]any{
		"no machine named": {"machine": "Laptop", "project": "Fernly", "text": "x"},
		"no project":       {"machine": "Desktop", "project": "Other", "text": "x"},
		"say which root":   {"machine": "Desktop", "project": "Fernly", "agent": "Rook", "text": "x"}, // not a root lead
	} {
		if _, err := e.m.Change("", "message_agent", args); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
	far.old = true
	if out := e.sendFar(t); !strings.Contains(out, "NOT hear back") || far.posts != 1 || len(e.m.Follows()) != 0 {
		t.Fatal(out)
	}
	far.state = remote.StateOff
	if _, err := e.m.Change("", "message_agent", map[string]any{"machine": "Desktop", "project": "Fernly", "text": "x"}); err == nil || !strings.Contains(err.Error(), "not connected") {
		t.Fatal(err)
	}
	if _, err := e.m.farGet("Desktop", "/api/projects"); err == nil {
		t.Fatal("read from a machine that is away")
	}
	far.state = remote.StateConnected
	if _, err := e.m.farGet("Desktop", "/api/projects/1/raw/1/.env"); err == nil {
		t.Fatal("file contents are readable on the other machine")
	}
}

// A change in this computer's project with the same id says nothing about the other's, and a removed machine ends its follows.
func TestFarIsNotLocal(t *testing.T) {
	e, far := newFarEnv(t)
	e.sendFar(t)
	soon(t, "the stream opens", func() bool { return far.streams() == 1 })
	if e.m.lookAt(e.p.ID) {
		t.Fatal("the far follow was looked at as a local one")
	}
	if id := e.m.aloneOn([]int64{1}, []op{{Kind: opMessage, ProjectID: e.p.ID, AgentID: e.lead.ID}}); id != 0 {
		t.Fatal("a woken run may write to the local lead because of the far one")
	}
	if id := e.m.aloneOn([]int64{1}, []op{{Kind: opFar, Machine: "win1", ProjectID: e.p.ID, AgentID: e.lead.ID}}); id != 1 {
		t.Fatal("a woken run may go on with the far lead")
	}
	if err := e.st.DeleteProject(e.p.ID); err != nil {
		t.Fatal(err)
	}
	if len(e.m.Follows()) != 1 {
		t.Fatal("deleting the local project ended the far follow")
	}
	far.mu.Lock()
	far.gone = true
	far.mu.Unlock()
	e.m.MachinesChanged()
	if len(e.m.Follows()) != 0 {
		t.Fatal("the machine is gone, its follow stays")
	}
}
