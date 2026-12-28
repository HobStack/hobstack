package assistant

// far.go: the assistant gives work to a root lead on another computer (Settings → Machines) and hears back. The message goes
// through the machine's tunnel to the other HobStack's own API; that HobStack answers how the work stands (MessageWork, the
// same facts as for a project here), and the news are found here (follow_state.go). No check on a schedule: the other
// HobStack's app stream says when something changed there, and is open only while something is followed on it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"hobstack/internal/remote"
	"hobstack/internal/store"
)

const (
	opFar       = "far_message"    // POST /api/agents/{id}/messages on another machine
	farRetry    = 5 * time.Second  // a dropped stream is opened again after this long, while the machine is connected
	farAgain    = 30 * time.Second // a look that failed on a connected machine
	farOverview = 4 * time.Second  // get_overview does not wait longer for the other machines
)

// Machines: the other computers' HobStack (remote.Manager).
type Machines interface {
	List() []remote.Status
	Get(id string) (remote.Status, error)
	Proxy(ctx context.Context, id, method, path string, body []byte) (int, []byte, error)
	Listen(ctx context.Context, id string, opened func(), onProject func(projectID int64)) error
}

// far: the streams open now
type far struct {
	mu      sync.Mutex
	streams map[string]context.CancelFunc // machine id -> its listener
	look    sync.Mutex                    // one look at a time, so an older answer never lands after a newer one
}

// farInfo: Follow.Remote, what the pages and the news need without asking the other machine
type farInfo struct {
	Machine string `json:"machine"`
	Project string `json:"project"`
	Agent   string `json:"agent"`
	State   string `json:"state"`
	TaskID  int64  `json:"taskId,omitempty"`
	Paused  bool   `json:"paused,omitempty"`
}

func farOf(f store.Follow) (out farInfo) {
	_ = json.Unmarshal([]byte(f.Remote), &out)
	return out
}

// farRoute: a page of the other machine, opened here
func farRoute(machineID string, projectID, taskID int64) string {
	r := fmt.Sprintf("#/m/%s/p/%d", machineID, projectID)
	if taskID != 0 {
		r += fmt.Sprintf("/tasks/%d", taskID)
	}
	return r
}

// ---- finding the lead ----

type farProject struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Paused bool   `json:"paused"`
	Team   []struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		IsRoot bool   `json:"isRoot"`
	} `json:"team"`
}

func (p farProject) leads() (ids []int64, names []string) {
	for _, a := range p.Team {
		if a.IsRoot {
			ids, names = append(ids, a.ID), append(names, a.Name)
		}
	}
	return ids, names
}

// farDo: one request to the machine's HobStack; an error status is an error with its message
func (m *Manager) farDo(ctx context.Context, machineID, method, path string, body any) ([]byte, int, error) {
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	status, out, err := m.d.Machines.Proxy(ctx, machineID, method, path, data)
	if err != nil {
		return nil, 0, err
	}
	if status >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(out, &e) != nil || e.Error == "" {
			e.Error = fmt.Sprintf("it answered %d", status)
		}
		return nil, status, errors.New(e.Error)
	}
	return out, status, nil
}

func (m *Manager) farProjects(ctx context.Context, machineID string) ([]farProject, error) {
	raw, _, err := m.farDo(ctx, machineID, "GET", "/api/projects", nil)
	if err != nil {
		return nil, err
	}
	var out []farProject
	return out, json.Unmarshal(raw, &out)
}

// findMachine: by name (case-insensitive) or id; it must be connected
func (m *Manager) findMachine(arg string) (remote.Status, error) {
	if m.d.Machines == nil {
		return remote.Status{}, errors.New("other machines are not available")
	}
	var names []string
	for _, st := range m.d.Machines.List() {
		names = append(names, st.Name)
		if st.ID != arg && !strings.EqualFold(st.Name, arg) {
			continue
		}
		if st.State != remote.StateConnected {
			return st, fmt.Errorf("%s is not connected (%s)%s; the user connects it in #/settings/machines", st.Name, st.State, colon(st.Error))
		}
		return st, nil
	}
	if len(names) == 0 {
		return remote.Status{}, errors.New("no other machine is set up; the user adds one in #/settings/machines")
	}
	return remote.Status{}, fmt.Errorf("no machine named %q; machines: %s", arg, strings.Join(names, ", "))
}

func colon(s string) string {
	if s == "" {
		return ""
	}
	return ": " + s
}

// planFar: message_agent with a machine
func (m *Manager) planFar(args map[string]any) (planned, error) {
	text, err := textArg(args, "text", maxMessage)
	if err != nil {
		return planned{}, err
	}
	st, err := m.findMachine(argString(args, "machine"))
	if err != nil {
		return planned{}, err
	}
	projects, err := m.farProjects(context.Background(), st.ID)
	if err != nil {
		return planned{}, err
	}
	want := argString(args, "project")
	if want == "" {
		want = fmt.Sprint(int64(toFloat(args["project"])))
	}
	i := slices.IndexFunc(projects, func(p farProject) bool { return strings.EqualFold(p.Name, want) || fmt.Sprint(p.ID) == want })
	if i < 0 {
		var names []string
		for _, p := range projects {
			names = append(names, p.Name)
		}
		return planned{}, fmt.Errorf("no project %q on %s; projects there: %s", want, st.Name, strings.Join(names, ", "))
	}
	p := projects[i]
	ids, names := p.leads()
	who, at := argString(args, "agent"), 0
	if who != "" {
		at = slices.IndexFunc(names, func(n string) bool { return strings.EqualFold(n, who) })
	} else if len(ids) != 1 {
		at = -1
	}
	if at < 0 {
		return planned{}, fmt.Errorf("say which root lead of %s on %s: %s", p.Name, st.Name, strings.Join(names, ", "))
	}
	o := op{Kind: opFar, Machine: st.ID, ProjectID: p.ID, AgentID: ids[at], Body: map[string]any{"text": text}, Follow: args["follow"] != false,
		Before: map[string]any{"machine": st.Name, "project": p.Name, "agent": names[at]}}
	return planned{title: fmt.Sprintf("Message %s (%s on %s)", names[at], p.Name, st.Name), direct: true, ops: []op{o},
		changes: []Change{{Label: "To", To: fmt.Sprintf("%s, %s on %s", names[at], p.Name, st.Name)}, {Label: "Message", To: text, Full: true}}}, nil
}

// applyFar sends the message, then follows it. Nothing was sent when the machine is away or the lead is another one now.
func (m *Manager) applyFar(o *op) error {
	ctx := context.Background()
	name := func(k string) string { return argString(o.Before, k) }
	if m.d.Machines == nil {
		return errors.New("other machines are not available")
	}
	if st, err := m.d.Machines.Get(o.Machine); err != nil {
		return errors.New("the machine was removed from Settings → Machines")
	} else if st.State != remote.StateConnected {
		return keepErr{fmt.Errorf("%s is not connected; connect it, then Apply again", st.Name)}
	}
	projects, err := m.farProjects(ctx, o.Machine)
	if err != nil {
		return keepErr{err}
	}
	var p farProject
	there := false
	for _, x := range projects {
		if x.ID != o.ProjectID || x.Name != name("project") {
			continue
		}
		p = x
		ids, names := x.leads()
		i := slices.Index(ids, o.AgentID)
		there = i >= 0 && names[i] == name("agent")
	}
	if !there {
		return errors.New("that lead or project changed there since this was proposed, so nothing was sent; look again")
	}
	info := farInfo{Machine: name("machine"), Project: p.Name, Agent: name("agent"), State: "waiting for an answer", Paused: p.Paused}
	follow := o.Follow && !m.prefs().FollowOff
	if follow { // asked before the message goes, so it never promises to come back when it cannot
		if _, status, err := m.farWork(ctx, o.Machine, o.AgentID, nil); status == http.StatusNotFound {
			follow = false
			o.Result = "you will NOT hear back by yourself: the HobStack there is older and must be updated for that; tell the user, and read the answer later with api_get"
		} else if err != nil {
			return keepErr{err}
		}
	}
	out, status, err := m.farDo(ctx, o.Machine, "POST", fmt.Sprintf("/api/agents/%d/messages", o.AgentID), o.Body)
	if err != nil {
		if status == 0 {
			return fmt.Errorf("%w. The message may have arrived: read the chat there before sending it again", err)
		}
		return err
	}
	o.CreatedID = idOf(out)
	if p.Paused {
		o.Result = strings.TrimPrefix(o.Result+"; the project's team there is stopped: agents answer messages, but no task starts until Start team", "; ")
	}
	if !follow || o.CreatedID == 0 {
		return nil
	}
	if err := m.followFar(o, info); err != nil { // the message itself is sent
		log.Printf("assistant: following message %d on %s: %v", o.CreatedID, info.Machine, err)
	}
	m.publishFollows()
	go func() {
		m.lookFar(o.Machine, o.ProjectID) // what happened before the stream was open
		m.MachinesChanged()
	}()
	return nil
}

func (m *Manager) followFar(o *op, info farInfo) error {
	m.followMu.Lock()
	defer m.followMu.Unlock()
	open, err := m.farFollows(o.Machine, 0)
	if err != nil {
		return err
	}
	var f store.Follow
	if o.Into != 0 {
		if f, err = m.d.DB.GetFollow(o.Into); err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
	} else if i := slices.IndexFunc(open, func(x store.Follow) bool { return x.ProjectID == o.ProjectID && x.AgentID == o.AgentID }); i >= 0 {
		f = open[i]
	}
	data, _ := json.Marshal(info)
	if f.ID == 0 {
		f = store.Follow{MachineID: o.Machine, ProjectID: o.ProjectID, Kind: store.FollowMessage, AgentID: o.AgentID, Remote: string(data),
			About: cut(strings.Join(strings.Fields(argString(o.Body, "text")), " "), 200)}
		if err := m.d.DB.AddFollow(&f); err != nil {
			return err
		}
	} else if f.Status == store.FollowEnded { // it ended with the answer this message replies to
		f.Status = store.FollowOpen
		if err := m.d.DB.SaveFollow(f, nil, m.now()); err != nil {
			return err
		}
	}
	return m.d.DB.AddFollowItem(f.ID, store.FollowMessage, o.CreatedID)
}

// farFollows: the open follows on a machine ("" = on any), in one of its projects (0 = in all)
func (m *Manager) farFollows(machineID string, projectID int64) ([]store.Follow, error) {
	all, err := m.d.DB.OpenFollows(0)
	return slices.DeleteFunc(all, func(f store.Follow) bool {
		return f.MachineID == "" || machineID != "" && f.MachineID != machineID || projectID != 0 && f.ProjectID != projectID
	}), err
}

// ---- how the work stands there ----

// MessageWork: how the messages to the agent stand, with the tasks they led to: what the HobStack of another computer asks
// (GET /api/agents/{id}/work). Saves nothing. Messages of another agent, or gone ones, come back as Gone.
func (m *Manager) MessageWork(agentID int64, messages []int64) (any, error) {
	now := facts{Since: m.now()}
	gone := func(id int64) {
		now.Messages = append(now.Messages, msgFact{ID: id, AgentID: agentID, Agent: "The agent", Gone: true})
	}
	a, err := m.d.DB.GetAgent(agentID)
	if errors.Is(err, store.ErrNotFound) {
		for _, id := range messages {
			gone(id)
		}
		return now, nil
	} else if err != nil {
		return nil, err
	}
	src, err := m.sourceOf(a.ProjectID)
	if err != nil {
		return nil, err
	}
	var items store.FollowItems
	var lost []int64
	since := now.Since
	for _, id := range messages {
		msg, err := m.d.DB.GetMessage(id)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		if err != nil || msg.AgentID != agentID {
			lost = append(lost, id)
			continue
		}
		items.Messages = append(items.Messages, id)
		if msg.CreatedAt.Before(since) {
			since = msg.CreatedAt
		}
	}
	now, err = m.factsFor(store.Follow{ProjectID: a.ProjectID, Kind: store.FollowMessage, AgentID: agentID, CreatedAt: since}, src, items)
	for _, id := range lost {
		gone(id)
	}
	return now, err
}

func (m *Manager) farWork(ctx context.Context, machineID string, agentID int64, messages []int64) (facts, int, error) {
	var now facts
	ids := strings.Trim(strings.ReplaceAll(fmt.Sprint(messages), " ", ","), "[]")
	raw, status, err := m.farDo(ctx, machineID, "GET", fmt.Sprintf("/api/agents/%d/work?messages=%s", agentID, url.QueryEscape(ids)), nil)
	if err != nil {
		return now, status, err
	}
	return now, status, json.Unmarshal(raw, &now)
}

// lookFar compares what is followed on the machine (projectID 0 = in every project there) with the last look.
func (m *Manager) lookFar(machineID string, projectID int64) {
	if m.isClosed() || m.prefs().FollowOff {
		return
	}
	m.far.look.Lock()
	follows, err := m.farFollows(machineID, projectID)
	for _, f := range follows {
		if err = m.lookFarAt(f); err != nil {
			break
		}
	}
	m.far.look.Unlock()
	if err != nil {
		if st, gone := m.d.Machines.Get(machineID); gone == nil && st.State == remote.StateConnected { // away: the next connection looks again
			log.Printf("assistant: following work on %s: %v", st.Name, err)
			m.after(farAgain, func() { go m.lookFar(machineID, projectID) })
		}
	}
	if len(follows) > 0 {
		m.publishFollows()
		m.wake()
		m.MachinesChanged() // nothing left to follow there: its stream closes
	}
}

func (m *Manager) lookFarAt(f store.Follow) error {
	items, err := m.d.DB.FollowItems(f.ID)
	if err != nil || len(items.Messages) == 0 {
		return err
	}
	now, status, err := m.farWork(context.Background(), f.MachineID, f.AgentID, items.Messages)
	if status == http.StatusNotFound { // an older HobStack runs there now; asking again would not help
		log.Printf("assistant: %s has no answer about the work followed there; update its HobStack", farOf(f).Machine)
		return nil
	} else if err != nil {
		return err
	}
	m.followMu.Lock()
	defer m.followMu.Unlock()
	if f, err = m.d.DB.GetFollow(f.ID); err != nil || f.Status == store.FollowEnded { // stopped meanwhile
		return err
	}
	if latest, err := m.d.DB.FollowItems(f.ID); err != nil || len(latest.Messages) != len(items.Messages) {
		return err // another message joined it: that one looks too
	}
	var prev seen
	_ = json.Unmarshal([]byte(f.Seen), &prev)
	r := compare(f.Kind, prev, now, m.now())
	if r.ended {
		f.Status = store.FollowEnded
	}
	info := farOf(f)
	info.State, info.TaskID, info.Paused = farState(now)
	data, _ := json.Marshal(info)
	f.Remote = string(data)
	if err := m.saveSeen(f, r.seen, r.news, r.gone...); err != nil {
		return err
	}
	if again := max(r.again, now.Again); again > 0 && !r.ended {
		m.after(again, func() { go m.lookFar(f.MachineID, f.ProjectID) })
	}
	return nil
}

// farState: the follow's state on the pages, with the one task it opens (as Follows does for the work here)
func farState(now facts) (state string, taskID int64, paused bool) {
	state = "waiting for an answer"
	open := 0
	for _, t := range now.Tasks {
		if !t.Top || t.Status == store.StatusDone || t.Status == store.StatusArchived {
			continue
		}
		open++
		taskID = t.ID
		state = map[string]string{store.StatusQueued: "queued", store.StatusInProgress: "working", store.StatusReview: "in review", store.StatusBlocked: "blocked"}[t.Status]
	}
	if open > 1 {
		return count(open, "task", "tasks") + " to go", 0, now.Paused
	}
	if now.Paused && open == 1 && state != "in review" && state != "blocked" {
		state = "waiting for Start team"
	}
	return state, taskID, now.Paused
}

// ---- the streams ----

// MachinesChanged opens the stream of every connected machine with something followed on it, and closes the others. Called at
// every change of a machine's state; returns at once.
func (m *Manager) MachinesChanged() {
	if m.d.Machines == nil {
		return
	}
	follows, err := m.farFollows("", 0)
	if err != nil {
		log.Printf("assistant: follows: %v", err)
		return
	}
	want := map[string]bool{}
	removed := false
	for _, f := range follows {
		st, err := m.d.Machines.Get(f.MachineID)
		if errors.Is(err, remote.ErrNotFound) { // removed in Settings → Machines: nothing can come from it anymore
			removed = m.StopFollowing(f.ID) == nil || removed
		} else if err == nil && st.State == remote.StateConnected {
			want[f.MachineID] = true
		}
	}
	if m.isClosed() || m.prefs().FollowOff {
		want = nil
	}
	m.far.mu.Lock()
	defer m.far.mu.Unlock()
	for id, stop := range m.far.streams {
		if !want[id] {
			stop()
			delete(m.far.streams, id)
		}
	}
	for id := range want {
		if m.far.streams[id] == nil {
			ctx, stop := context.WithCancel(context.Background())
			m.far.streams[id] = stop
			go m.listenFar(ctx, id)
		}
	}
}

// listenFar keeps the machine's stream open until MachinesChanged closes it
func (m *Manager) listenFar(ctx context.Context, id string) {
	for ctx.Err() == nil {
		// each opening looks at everything there: what happened while there was no stream
		_ = m.d.Machines.Listen(ctx, id, func() { go m.lookFar(id, 0) }, func(projectID int64) {
			if list, err := m.farFollows(id, projectID); err == nil && len(list) > 0 {
				go m.lookFar(id, projectID)
			}
		})
		select {
		case <-ctx.Done():
		case <-time.After(farRetry):
		}
	}
}

// ---- what the assistant reads ----

// machinesView: the other machines for get_overview, with the projects and the root leads of the connected ones
func (m *Manager) machinesView() []map[string]any {
	out := []map[string]any{}
	if m.d.Machines == nil {
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), farOverview)
	defer cancel()
	var wg sync.WaitGroup
	for _, st := range m.d.Machines.List() {
		v := map[string]any{"name": st.Name, "state": st.State}
		if st.Error != "" {
			v["error"] = st.Error
		}
		out = append(out, v)
		if st.State != remote.StateConnected {
			continue
		}
		v["route"] = "#/m/" + st.ID
		wg.Add(1)
		go func() {
			defer wg.Done()
			projects, err := m.farProjects(ctx, st.ID)
			if err != nil {
				v["error"] = err.Error()
				return
			}
			list := []map[string]any{}
			for _, p := range projects {
				_, leads := p.leads()
				list = append(list, map[string]any{"id": p.ID, "name": p.Name, "paused": p.Paused, "leads": leads})
			}
			v["projects"] = list
		}()
	}
	wg.Wait()
	return out
}

// farGet: api_get on another machine, with the same limits on what is readable
func (m *Manager) farGet(machine, path string) (string, error) {
	st, err := m.findMachine(machine)
	if err != nil {
		return "", err
	}
	return m.readAPI(path, func(path string) (int, []byte, error) {
		return m.d.Machines.Proxy(context.Background(), st.ID, "GET", path, nil)
	})
}
