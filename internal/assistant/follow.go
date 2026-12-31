package assistant

// follow.go: the assistant follows the work it was given. Nothing is checked on a schedule: a change in a project
// (events.Hub.OnProjectChange) makes the server compare what is followed there with the last look (follow_state.go), without
// a model. News gather for a moment, then start one run that nobody asked for (a woken run), or join the user's next one.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"hobstack/internal/notify"
	"hobstack/internal/remote"
	"hobstack/internal/store"
)

const (
	gatherNews   = 20 * time.Second // news wait this long, so several things that end together are one report
	wakeEvery    = time.Minute      // at most one woken run in this time
	wakesPerDay  = 30
	replyGrace   = 5 * time.Second // the answer is saved a moment after the run is marked as ended
	maxExchanges = 5               // what a woken run may do about one follow since the user's last word
)

// now / after: the clock (the tests have their own)
func (m *Manager) now() time.Time {
	if m.d.Now != nil {
		return m.d.Now()
	}
	return time.Now()
}

func (m *Manager) after(d time.Duration, f func()) {
	if m.d.After != nil {
		m.d.After(d, f)
		return
	}
	time.AfterFunc(d, f)
}

func (m *Manager) isClosed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed
}

// ProjectChanged: something changed in the project. Returns at once when nothing is followed there.
func (m *Manager) ProjectChanged(projectID int64) {
	m.considerLook()
	if m.lookAt(projectID) {
		m.publishFollows()
		m.wake()
	}
}

// lookAt: false = nothing is followed there (or following is off)
func (m *Manager) lookAt(projectID int64) bool {
	if m.isClosed() || m.prefs().FollowOff {
		return false
	}
	follows, err := m.d.DB.OpenFollows(projectID)
	if err != nil || len(follows) == 0 {
		return false
	}
	m.followMu.Lock()
	err = m.look(projectID)
	m.followMu.Unlock()
	if err != nil {
		log.Printf("assistant: following project %d: %v", projectID, err)
	}
	return true
}

// CheckFollows looks at everything followed: at start (what changed while HobStack was closed) and when following is
// turned on again.
func (m *Manager) CheckFollows() {
	follows, err := m.d.DB.OpenFollows(0)
	if err != nil {
		log.Printf("assistant: follows: %v", err)
		return
	}
	done := map[int64]bool{}
	for _, f := range follows {
		if f.MachineID == "" && !done[f.ProjectID] {
			done[f.ProjectID] = true
			m.lookAt(f.ProjectID)
		}
	}
	go m.MachinesChanged()
	m.publishFollows()
	m.wake() // after every look: the news saved before the restart may no longer be true
}

// look compares every open follow of the project with its last look and saves what is new. Called with followMu held.
func (m *Manager) look(projectID int64) error {
	follows, err := m.d.DB.OpenFollows(projectID) // again, under the lock
	if err != nil || len(follows) == 0 {
		return err
	}
	src, err := m.sourceOf(projectID)
	if err != nil {
		return err
	}
	for _, f := range follows {
		now, err := m.factsOf(f, src)
		if err != nil {
			return err
		}
		var prev seen
		_ = json.Unmarshal([]byte(f.Seen), &prev)
		at := m.now()
		r := compare(f.Kind, prev, now, at)
		if r.ended {
			f.Status = store.FollowEnded
		}
		if err := m.saveSeen(f, r.seen, r.news, r.gone...); err != nil {
			return err
		}
		if again := max(r.again, now.Again); again > 0 {
			m.lookAgain(f.ID, projectID, again)
		}
	}
	return nil
}

func (m *Manager) saveSeen(f store.Follow, s seen, list []news, gone ...string) error {
	data, _ := json.Marshal(s)
	f.Seen = string(data)
	events := make([]store.FollowEvent, len(list))
	for i, n := range list {
		events[i] = store.FollowEvent{Key: n.Key, Text: redactText(n.Text)}
	}
	return m.d.DB.SaveFollow(f, events, m.now(), gone...)
}

// lookAgain: one timer per follow, for what no change will announce (a followed project went quiet, an answer on its way).
func (m *Manager) lookAgain(followID, projectID int64, d time.Duration) {
	m.mu.Lock()
	set := m.looks[followID]
	m.looks[followID] = true
	m.mu.Unlock()
	if set {
		return
	}
	m.after(d, func() {
		m.mu.Lock()
		delete(m.looks, followID)
		m.mu.Unlock()
		m.ProjectChanged(projectID)
	})
}

// source: what the project's follows are read from, once per look
type source struct {
	p    store.Project
	snap notify.Snapshot
	name map[int64]string // agents
}

func (m *Manager) sourceOf(projectID int64) (source, error) {
	p, err := m.d.DB.GetProject(projectID)
	if err != nil {
		return source{}, err
	}
	src := source{p: p, name: map[int64]string{}}
	if m.d.Snapshot == nil {
		return src, errors.New("following is not available")
	}
	if src.snap, err = m.d.Snapshot(projectID); err != nil {
		return src, err
	}
	agents, err := m.d.DB.ListAgents(projectID)
	for _, a := range agents {
		src.name[a.ID] = a.Name
	}
	return src, err
}

// factsOf reads how things stand for the follow; the tasks its messages led to, and the ones that continue its tasks, join it.
func (m *Manager) factsOf(f store.Follow, src source) (facts, error) {
	if f.Kind == store.FollowProject {
		return m.factsFor(f, src, store.FollowItems{})
	}
	items, err := m.d.DB.FollowItems(f.ID)
	if err != nil {
		return facts{}, err
	}
	return m.factsFor(f, src, items)
}

// factsFor: factsOf with the follow's items given. A follow with no id (MessageWork) is not saved.
func (m *Manager) factsFor(f store.Follow, src source, items store.FollowItems) (facts, error) {
	now := facts{Since: f.CreatedAt, Project: src.p.Name, Paused: src.p.Paused, PauseReason: src.p.PauseReason, Busy: src.snap.Busy, TaskWork: src.snap.TaskWork,
		Done: src.snap.Done}
	for _, n := range src.snap.Needs {
		now.Needs = append(now.Needs, needFact{Key: n.Key, Line: n.Line, TaskID: n.TaskID, AgentID: n.AgentID, At: n.At})
	}
	var err error
	if f.Kind == store.FollowProject {
		now.Wrote, err = m.d.DB.UserLastWrote(src.p.ID)
		return now, err
	}
	join := func(id int64) error {
		if slices.Contains(items.Tasks, id) {
			return nil
		}
		items.Tasks = append(items.Tasks, id)
		if f.ID == 0 {
			return nil
		}
		return m.d.DB.AddFollowItem(f.ID, store.FollowTask, id)
	}
	for _, id := range items.Messages {
		msg, run, err := m.messageFact(id, src)
		if err != nil {
			return now, err
		}
		now.Messages, now.Again = append(now.Messages, msg), max(now.Again, msg.Again)
		if run.TaskID != 0 { // it was delivered inside a task that was already running
			if err := join(run.TaskID); err != nil {
				return now, err
			}
		}
		made, err := m.d.DB.TasksOfRun(msg.Run)
		if err != nil {
			return now, err
		}
		for _, id := range made {
			if err := join(id); err != nil {
				return now, err
			}
		}
	}
	for i := 0; i < len(items.Tasks); i++ { // it grows: a task that continues one that continues...
		more, err := m.d.DB.ThreadTasks(items.Tasks[i])
		if err != nil {
			return now, err
		}
		for _, id := range more {
			if t, err := m.d.DB.GetTask(id); err != nil || t.CreatedAt.Before(f.CreatedAt) {
				continue // older work of the same thread was not part of what the user asked
			}
			if err := join(id); err != nil {
				return now, err
			}
		}
	}
	if now.Tasks, err = m.taskFacts(items.Tasks, src, f.CreatedAt); err != nil {
		return now, err
	}
	if _, there := src.name[f.AgentID]; there {
		waiting, err := m.d.DB.HasUndelivered(f.AgentID)
		if err != nil {
			return now, err
		}
		now.AgentBusy = waiting || slices.ContainsFunc(src.snap.Running, func(r notify.Run) bool { return r.AgentID == f.AgentID })
	}
	return now, nil
}

// messageFact: what became of a message the assistant wrote, with the run that received it (zero = none yet).
func (m *Manager) messageFact(id int64, src source) (msgFact, store.Run, error) {
	out := msgFact{ID: id, Agent: "The agent"}
	msg, err := m.d.DB.GetMessage(id)
	if errors.Is(err, store.ErrNotFound) { // its chat went with the agent
		out.Gone = true
		return out, store.Run{}, nil
	} else if err != nil {
		return out, store.Run{}, err
	}
	out.AgentID = msg.AgentID
	name, there := src.name[msg.AgentID]
	if there {
		out.Agent = name
	} else if a, err := m.d.DB.GetAgent(msg.AgentID); err == nil {
		out.Agent = a.Name
	}
	if out.Run, err = m.d.DB.MessageRun(id); err != nil {
		return out, store.Run{}, err
	}
	if out.Run == "" {
		out.Gone = !there
		return out, store.Run{}, nil
	}
	run, err := m.d.DB.GetRun(out.Run)
	if errors.Is(err, store.ErrNotFound) {
		out.Gone = true
		return out, store.Run{}, nil
	} else if err != nil {
		return out, run, err
	}
	out.Status, out.Ended = run.Status, run.Status != store.RunRunning
	if out.Ended {
		if out.Reply, err = m.d.DB.RunReply(out.Run); err != nil {
			return out, run, err
		}
		if out.Reply == "" && out.Status != store.RunInterrupted && run.EndedAt != nil {
			if wait := replyGrace - m.now().Sub(*run.EndedAt); wait > 0 {
				out.Ended, out.Again = false, min(wait, replyGrace)
				return out, run, nil
			}
		}
		if out.Asked, err = m.d.DB.OpenQuestionOfRun(out.Run); err != nil {
			return out, run, err
		}
	}
	return out, run, nil
}

// taskFacts: the tasks with their sub-tasks; a run that failed before since (the start of the follow) does not count. One that is part of another in the list is not followed itself.
func (m *Manager) taskFacts(ids []int64, src source, since time.Time) ([]taskFact, error) {
	var out []taskFact
	at := map[int64]int{}
	for _, id := range ids {
		tree, err := m.d.DB.TaskTree(id)
		if err != nil {
			return nil, err
		}
		for _, t := range tree {
			if i, ok := at[t.ID]; ok {
				if t.ID != id {
					out[i].Top = false
				}
				continue
			}
			f := taskFact{ID: t.ID, AgentID: t.AssigneeID, Ref: t.Ref(), Title: t.Title, Status: t.Status, Outcome: t.Outcome, Top: t.ID == id,
				UserDecides: slices.Contains(src.snap.Decides, t.ID)}
			if f.FailedRun, f.FailedError, err = m.d.DB.LastFailedRun(t.ID); err != nil {
				return nil, err
			}
			if f.FailedRun != "" {
				if run, err := m.d.DB.GetRun(f.FailedRun); err == nil && run.EndedAt != nil && run.EndedAt.Before(since) {
					f.FailedRun, f.FailedError = "", ""
				}
			}
			at[t.ID] = len(out)
			out = append(out, f)
		}
	}
	return out, nil
}

// ---- starting and stopping a follow ----

// followMessage: hear back about the message the assistant wrote (called with followMu held). It joins the follow already
// open on that agent's chat, or the follow into, when the message was written while reporting on it. from: the followed
// project a woken run reported on when it wrote; both count together against maxExchanges.
func (m *Manager) followMessage(projectID, agentID, messageID, into, from int64, text string) error {
	f := store.Follow{ProjectID: projectID, Kind: store.FollowMessage, AgentID: agentID, About: cut(strings.Join(strings.Fields(text), " "), 200)}
	open, err := m.d.DB.OpenFollows(projectID)
	if err != nil {
		return err
	}
	if into != 0 {
		if f, err = m.d.DB.GetFollow(into); err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
	} else if i := slices.IndexFunc(open, func(o store.Follow) bool { return o.Kind == store.FollowMessage && o.AgentID == agentID }); i >= 0 {
		f = open[i]
	}
	if f.ID == 0 {
		if err := m.addFollow(&f, store.FollowMessage, messageID); err != nil {
			return err
		}
	} else if err := m.d.DB.AddFollowItem(f.ID, store.FollowMessage, messageID); err != nil {
		return err
	}
	if from != 0 {
		if err := m.d.DB.InheritExchanges(f.ID, from); err != nil {
			return err
		}
	}
	if f.Status == store.FollowEnded { // it ended with the answer this message replies to
		f.Status = store.FollowOpen
		return m.d.DB.SaveFollow(f, nil, m.now())
	}
	return nil
}

// addFollow saves a new follow; how things stand now is not news. kind, itemID: the task or message it is about (0 = none).
func (m *Manager) addFollow(f *store.Follow, kind string, itemID int64) error {
	src, err := m.sourceOf(f.ProjectID)
	if err != nil {
		return err
	}
	if err := m.d.DB.AddFollow(f); err != nil {
		return err
	}
	if itemID != 0 {
		if err := m.d.DB.AddFollowItem(f.ID, kind, itemID); err != nil {
			return err
		}
	}
	now, err := m.factsOf(*f, src)
	if err != nil {
		return err
	}
	s := baseline(f.Kind, now, m.now())
	s.Answered = nil // the message was just written: an answer that quick is still news
	return m.saveSeen(*f, s, nil)
}

const alreadyFollowed = "You already follow it."

// followTask follows a task (called with followMu held); false = it already is.
func (m *Manager) followTask(t store.Task) (bool, error) {
	open, err := m.d.DB.OpenFollows(t.ProjectID)
	if err != nil {
		return false, err
	}
	for _, f := range open {
		items, err := m.d.DB.FollowItems(f.ID)
		if err != nil {
			return false, err
		}
		if slices.Contains(items.Tasks, t.ID) {
			return false, nil
		}
	}
	return true, m.addFollow(&store.Follow{ProjectID: t.ProjectID, Kind: store.FollowTask, About: t.Ref() + " " + t.Title}, store.FollowTask, t.ID)
}

// answersUser: the run that works answers a message of the user (not an Apply, a yes to a suggestion, nor news)
func (m *Manager) answersUser() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cur != nil && slices.ContainsFunc(m.cur.msgs, func(msg store.AssistantMessage) bool { return msg.Role == "user" })
}

// followWork is the follow_work tool: a task, or the whole project when no task is given.
func (m *Manager) followWork(args map[string]any) (string, error) {
	if m.prefs().FollowOff {
		return "", errors.New("following work is turned off in Assistant settings (" + SettingsRoute + "); tell the user")
	}
	p, err := m.findProject(args["project"])
	if err != nil {
		return "", err
	}
	m.followMu.Lock()
	defer m.publishFollows()
	defer m.followMu.Unlock()
	if v, ok := args["task"]; ok && v != nil && v != "" {
		t, err := m.findTask(p, v)
		if err != nil {
			return "", err
		}
		if t.Status == store.StatusDone {
			return "", fmt.Errorf("%s is already done", t.Ref())
		}
		if added, err := m.followTask(t); err != nil {
			return "", err
		} else if !added {
			return alreadyFollowed, nil
		}
		return fmt.Sprintf("You follow %s now: you are started again when it is done, waits for the user, is stuck or needs them.", t.Ref()) + m.teamNote(p.ID, false), nil
	}
	if !m.answersUser() {
		return "", errors.New("a whole project is followed only when the user asks for it in a message; name the task you want to hear about")
	}
	open, err := m.d.DB.OpenFollows(p.ID)
	if err != nil {
		return "", err
	}
	if slices.ContainsFunc(open, func(f store.Follow) bool { return f.Kind == store.FollowProject }) {
		return alreadyFollowed, nil
	}
	if err := m.addFollow(&store.Follow{ProjectID: p.ID, Kind: store.FollowProject, About: "the whole project"}, "", 0); err != nil {
		return "", err
	}
	return fmt.Sprintf("You follow the whole project %s now: you are started again when its team stops working or something needs the user, until they stop it.", p.Name) + m.teamNote(p.ID, false), nil
}

// teamNote: whether the team works, said each time the assistant gives or follows work: without it, it tells the user "if the
// team is stopped...". message = what it gave is a message, which the agent answers also with the team stopped.
func (m *Manager) teamNote(projectID int64, message bool) string {
	p, err := m.d.DB.GetProject(projectID)
	if err != nil {
		return ""
	}
	return teamNote(p.Paused, message)
}

func teamNote(stopped, message bool) string {
	switch {
	case !stopped:
		return " The project's team is running: do not mention Start team."
	case message:
		return " The project's team is stopped: the agent answers this message all the same, but a task it leads to starts only after Start team. Tell the user so, as a fact."
	}
	return " The project's team is stopped: no task starts until Start team. Tell the user so, as a fact, and propose start_team."
}

// offNote: following is off, so it must not promise to come back.
func (m *Manager) offNote() string {
	if !m.prefs().FollowOff {
		return ""
	}
	return " Following work is off in Assistant settings (" + SettingsRoute + "): you will not hear back by yourself. Tell the user."
}

// StopFollowing: the user's × or the stop_following tool.
func (m *Manager) StopFollowing(id int64) error {
	m.followMu.Lock()
	err := m.d.DB.StopFollow(id)
	m.followMu.Unlock()
	if err == nil {
		m.publishFollows()
	}
	return err
}

// absorb: the state the assistant itself just left the task in is not news to it (called with followMu held).
func (m *Manager) absorb(projectID, taskID int64) {
	follows, err := m.d.DB.OpenFollows(projectID)
	if err != nil || len(follows) == 0 {
		return
	}
	src, err := m.sourceOf(projectID)
	if err != nil {
		return
	}
	tree, err := m.d.DB.TaskTree(taskID)
	if err != nil {
		return
	}
	for _, f := range follows {
		now, err := m.factsOf(f, src)
		if err != nil {
			continue
		}
		var s seen
		_ = json.Unmarshal([]byte(f.Seen), &s)
		if s.Tasks == nil {
			s.Tasks = map[int64]string{}
		}
		var gone []string
		for _, t := range now.Tasks {
			if t.ID == taskID || slices.ContainsFunc(tree, func(x store.Task) bool { return x.ID == t.ID }) {
				if state := newsState(t); s.Tasks[t.ID] != state {
					s.Tasks[t.ID] = state
					gone = append(gone, fmt.Sprintf("task:%d", t.ID))
				}
			}
		}
		if err := m.saveSeen(f, s, nil, gone...); err != nil {
			log.Printf("assistant: follow %d: %v", f.ID, err)
		}
	}
}

// ---- waking ----

// wake starts a run for the news that wait, when it may; otherwise it says when to try again.
func (m *Manager) wake() {
	if m.prefs().FollowOff {
		return
	}
	events, err := m.d.DB.WaitingFollowEvents()
	if err != nil || len(events) == 0 {
		return
	}
	at := m.now()
	state, err := m.d.DB.WakeState(at)
	if err != nil {
		return
	}
	m.mu.Lock()
	held := m.held
	// held with messages waiting: they could not start a run either, so the news show at least
	free := m.cur == nil && !m.closed && (len(m.pending) == 0 || held)
	m.mu.Unlock()
	if !free {
		return // the run that works calls wake again when it ends; waiting messages take the news along
	}
	if wait := gatherNews - at.Sub(events[0].CreatedAt); wait > 0 {
		m.wakeIn(wait)
		return
	}
	if held || state.Today >= wakesPerDay {
		if !held && !state.Told {
			_ = m.d.DB.TellWakeLimit(at)
			m.eventRow(fmt.Sprintf("%s already reported %d times today by itself, so the news about the work it follows show here as they come. Write to it to talk about them.",
				m.prefs().DisplayName(), wakesPerDay), "")
		}
		m.showNews(events)
		if !held {
			local := at.Local()
			m.wakeIn(time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 1, 0, local.Location()).Sub(at))
		}
		return
	}
	if wait := wakeEvery - at.Sub(state.Last); wait > 0 && !state.Last.IsZero() {
		m.wakeIn(wait)
		return
	}
	m.next(true)
}

// wakeIn: one timer at a time, the soonest
func (m *Manager) wakeIn(d time.Duration) {
	due := m.now().Add(d)
	m.mu.Lock()
	sooner := m.wakeDue.IsZero() || due.Before(m.wakeDue)
	if sooner {
		m.wakeDue = due
	}
	m.mu.Unlock()
	if !sooner {
		return
	}
	m.after(d, func() {
		m.mu.Lock()
		if m.wakeDue.Equal(due) {
			m.wakeDue = time.Time{}
		}
		m.mu.Unlock()
		m.wake()
	})
}

func (m *Manager) eventRow(text, runID string) {
	row := store.AssistantMessage{Role: "event", Text: text, RunID: runID}
	if m.d.DB.AddAssistantMessage(&row) == nil {
		m.publish("message", row)
	}
}

// showNews: the assistant cannot run now, so the user sees the news as they are; the next run gets them too.
func (m *Manager) showNews(events []store.FollowEvent) {
	told := map[string]bool{}
	for _, e := range events {
		f, err := m.d.DB.GetFollow(e.FollowID)
		if err != nil {
			continue
		}
		key := f.MachineID + fmt.Sprintf("%d/%s", f.ProjectID, e.Key)
		if !e.Shown && !told[key] {
			name, _, ok := m.followedProject(f)
			if ok {
				name += ": "
			}
			m.eventRow(name+e.Text, "")
		}
		told[key] = true
		_ = m.d.DB.MarkFollowEventShown(e.ID)
	}
}

// followedProject: the name of the follow's project, and whether its team is stopped
func (m *Manager) followedProject(f store.Follow) (name string, paused, ok bool) {
	if f.MachineID != "" {
		far := farOf(f)
		return far.Project + " (" + far.Machine + ")", far.Paused, true
	}
	p, err := m.d.DB.GetProject(f.ProjectID)
	return p.Name, p.Paused, err == nil
}

// newsText: the news as the run's turn lists them, per follow; "" = none. The same news of two follows is told once.
func (m *Manager) newsText(events []store.FollowEvent) string {
	var b strings.Builder
	told := map[string]bool{}
	for i, e := range events {
		if slices.ContainsFunc(events[:i], func(x store.FollowEvent) bool { return x.FollowID == e.FollowID }) {
			continue // its follow is already written
		}
		f, err := m.d.DB.GetFollow(e.FollowID)
		if err != nil {
			continue
		}
		project, paused, ok := m.followedProject(f)
		if !ok {
			continue
		}
		var lines []string
		for _, x := range events[i:] {
			key := f.MachineID + fmt.Sprintf("%d/%s", f.ProjectID, x.Key)
			if x.FollowID == f.ID && !told[key] {
				told[key] = true
				lines = append(lines, "  - "+x.Text)
			}
		}
		if len(lines) == 0 {
			continue
		}
		what := f.About
		if f.Kind == store.FollowMessage {
			who := "an agent"
			if f.MachineID != "" {
				who = farOf(f).Agent
			} else if a, err := m.d.DB.GetAgent(f.AgentID); err == nil {
				who = a.Name
			}
			what = fmt.Sprintf("your message to %s: %q", who, redactText(f.About))
		}
		fmt.Fprintf(&b, "\n- Follow %d, project %s (id %d), %s", f.ID, project, f.ProjectID, what)
		if f.MachineID != "" {
			far := farOf(f)
			fmt.Fprintf(&b, " [on the other machine %s: read more with api_get and machine %q, e.g. /api/agents/%d/messages?limit=10; the user opens it at %s]",
				far.Machine, far.Machine, f.AgentID, farRoute(f.MachineID, f.ProjectID, far.TaskID))
		}
		if f.Status == store.FollowEnded {
			b.WriteString(" [ended with this]")
		} else if paused {
			b.WriteString(" [the team is stopped: the work waits for Start team]")
		}
		if f.Exchanges > 0 {
			fmt.Fprintf(&b, " [you already did %d of the %d things you may do about it before the user writes]", f.Exchanges, maxExchanges)
		}
		b.WriteString("\n" + strings.Join(lines, "\n"))
	}
	return strings.TrimPrefix(b.String(), "\n")
}

// projectsOf: the names of the projects the news are about
func (m *Manager) projectsOf(events []store.FollowEvent) string {
	var names []string
	for _, e := range events {
		f, err := m.d.DB.GetFollow(e.FollowID)
		if err != nil {
			continue
		}
		if name, _, ok := m.followedProject(f); ok && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}

// ---- what a woken run may do ----

const askWoken = "Always asks you: nobody asked for this, it came up while reporting on work I follow"
const askStartTeam = "Always asks you: I would start the team without you asking for it"
const askEnough = "Always asks you: I already did 5 things about this work since you last wrote"

// wokenRun: the run runID started by itself, with the follows it reports on.
func (m *Manager) wokenRun(runID string) (follows []int64, woken bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cur == nil || m.cur.id != runID || !m.cur.woken {
		return nil, false
	}
	for _, e := range m.cur.events {
		if !slices.Contains(follows, e.FollowID) {
			follows = append(follows, e.FollowID)
		}
	}
	return follows, true
}

// aloneOn: the follow (of those the woken run reports on) that the change goes on with; 0 = it is something else.
func (m *Manager) aloneOn(follows []int64, ops []op) int64 {
	if len(ops) != 1 {
		return 0
	}
	o := ops[0]
	task, agent := o.TaskID, int64(0)
	switch o.Kind {
	case opComment, opDecide:
	case opMessage, opFar:
		agent = o.AgentID
	case opAnswer:
		q, err := m.d.DB.GetQuestion(o.ItemID)
		if err != nil {
			return 0
		}
		if agent = q.AgentID; q.TaskID != nil {
			task, agent = *q.TaskID, 0
		}
	default:
		return 0
	}
	for _, id := range follows {
		f, err := m.d.DB.GetFollow(id)
		if err != nil || f.ProjectID != o.ProjectID || f.MachineID != o.Machine {
			continue
		}
		if f.Kind == store.FollowProject || agent != 0 && f.AgentID == agent {
			return id
		}
		if f.MachineID != "" {
			continue
		}
		items, err := m.d.DB.FollowItems(id)
		if err != nil {
			continue
		}
		for _, root := range items.Tasks {
			tree, err := m.d.DB.TaskTree(root)
			if err != nil {
				continue
			}
			for _, t := range tree {
				if task != 0 && t.ID == task || agent != 0 && t.AssigneeID == agent {
					return id
				}
			}
		}
	}
	return 0
}

// limitWoken: in a woken run nobody asked for the change, so only the ones that go on with what it reports on happen by
// themselves, a few per follow; the rest wait for the user whatever the mode.
func (m *Manager) limitWoken(runID string, p *planned) {
	follows, woken := m.wokenRun(runID)
	if !woken {
		return
	}
	p.asked = false // nobody wrote to it
	id := m.aloneOn(follows, p.ops)
	if o := &p.ops[0]; (o.Kind == opMessage || o.Kind == opFar) && id != 0 {
		if f, err := m.d.DB.GetFollow(id); err == nil && f.Kind != store.FollowProject {
			o.Into = id // the answer comes back into the follow it was about
		} else {
			o.From = id
		}
	}
	switch {
	case p.ops[0].Kind == opTeam && p.always == askStartTeam:
		p.always = askWoken
	case mustAsk(m.prefs().Mode, *p):
	case id == 0:
		p.always = askWoken
	default:
		if ok, err := m.d.DB.CountExchange(id, maxExchanges); err != nil || !ok {
			p.always = askEnough
		}
	}
}

// applyFollowed applies the operation, then follows what it made, or takes its own effect as seen. No look at the follows
// happens in between, so the assistant never gets its own doing as news.
func (m *Manager) applyFollowed(o *op, keys map[string]string) error {
	if o.Kind == opFar {
		return m.applyFar(o)
	}
	if o.Kind != opTask && (!isWork(o.Kind) || o.Kind == opProjAdd || o.Kind == opProjDel) {
		return m.applyOp(o, keys)
	}
	m.followMu.Lock()
	defer m.publishFollows()
	defer m.followMu.Unlock()
	if err := m.applyOp(o, keys); err != nil {
		return err
	}
	var err error
	switch {
	case o.Kind == opMessage && o.Follow && o.CreatedID != 0 && !m.prefs().FollowOff:
		err = m.followMessage(o.ProjectID, o.AgentID, o.CreatedID, o.Into, o.From, argString(o.Body, "text"))
	case o.Kind == opTask && o.Follow && !m.prefs().FollowOff:
		var t store.Task
		if t, err = m.d.DB.GetTask(o.CreatedID); err == nil {
			_, err = m.followTask(t)
		}
	case o.TaskID != 0:
		m.absorb(o.ProjectID, o.TaskID)
	}
	if err != nil { // the change itself is done
		log.Printf("assistant: following #%d: %v", o.CreatedID, err)
	}
	return nil
}

// ---- the page ----

// FollowView is a follow as Kai's page shows it.
type FollowView struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	ProjectID int64  `json:"projectId"`
	TaskID    int64  `json:"taskId,omitempty"` // the task it opens
	AgentID   int64  `json:"agentId,omitempty"`
	Title     string `json:"title"`
	State     string `json:"state"`
	// on another machine: its id, and the names (the pages know only this computer's projects)
	MachineID string `json:"machineId,omitempty"`
	Machine   string `json:"machine,omitempty"`
	Project   string `json:"project,omitempty"`
}

// heldState: a followed task that nobody starts before the user approves it
const heldState = "waits for your OK"

// Follows: what is followed now, newest first.
func (m *Manager) Follows() []FollowView {
	out := []FollowView{}
	open, err := m.d.DB.OpenFollows(0)
	if err != nil {
		return out
	}
	slices.Reverse(open)
	for _, f := range open {
		if f.MachineID != "" {
			far := farOf(f)
			v := FollowView{ID: f.ID, Kind: f.Kind, ProjectID: f.ProjectID, TaskID: far.TaskID, AgentID: f.AgentID, Title: f.About, State: far.State,
				MachineID: f.MachineID, Machine: far.Machine, Project: far.Project}
			if m.prefs().FollowOff {
				v.State = "paused"
			} else if m.d.Machines == nil {
				v.State = "not connected"
			} else if st, err := m.d.Machines.Get(f.MachineID); err != nil || st.State != remote.StateConnected {
				v.State = "not connected"
			}
			out = append(out, v)
			continue
		}
		p, err := m.d.DB.GetProject(f.ProjectID)
		if err != nil {
			continue
		}
		v := FollowView{ID: f.ID, Kind: f.Kind, ProjectID: f.ProjectID, AgentID: f.AgentID, Title: f.About, State: "working"}
		if f.Kind == store.FollowProject {
			v.Title = p.Name
		}
		items, _ := m.d.DB.FollowItems(f.ID)
		tasks := 0
		for _, id := range items.Tasks {
			t, err := m.d.DB.GetTask(id)
			if err != nil || t.Status == store.StatusDone || t.Status == store.StatusArchived {
				continue
			}
			tasks++
			v.TaskID = t.ID
			v.State = map[string]string{store.StatusQueued: "queued", store.StatusInProgress: "working", store.StatusReview: "in review", store.StatusBlocked: "blocked"}[t.Status]
			if t.Held {
				v.State = heldState
			}
		}
		switch {
		case m.prefs().FollowOff:
			v.State = "paused"
		case p.Paused && (tasks > 0 || f.Kind == store.FollowProject) && v.State != "in review" && v.State != "blocked" && v.State != heldState:
			v.State = "waiting for Start team"
		case tasks == 0 && f.Kind == store.FollowTask:
			v.State = "done" // until the look that ends it, a second later
		case tasks == 0 && f.Kind == store.FollowMessage:
			v.State = "waiting for an answer"
		case tasks > 1:
			v.State = fmt.Sprintf("%d tasks to go", tasks)
		}
		if tasks > 1 {
			v.TaskID = 0
		}
		out = append(out, v)
	}
	return out
}

// publishFollows tells the open pages, when the list changed
func (m *Manager) publishFollows() {
	list := m.Follows()
	data, _ := json.Marshal(list)
	m.mu.Lock()
	same := string(data) == m.follows
	m.follows = string(data)
	m.mu.Unlock()
	if !same {
		m.publish("follows", list)
	}
}
