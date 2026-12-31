package web

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"hobstack/internal/notify"
	"hobstack/internal/store"
	"hobstack/internal/team"
)

// viewingTTL: a page that no longer reports (closed without blur) stops counting after this long.
const viewingTTL = 45 * time.Second

// viewer: what a page (a tab or the app window) last reported.
type viewer struct {
	project int64
	kai     bool  // the assistant's chat is on screen
	agent   int64 // the agent whose chat is on screen, 0 = none
	focused bool
	at      time.Time
}

// viewers: who is looking at which project, reported by pages through POST /api/app/viewing.
type viewers struct {
	mu  sync.Mutex
	m   map[string]viewer
	now func() time.Time // nil = time.Now (the tests change it)
}

func (v *viewers) clock() time.Time {
	if v.now != nil {
		return v.now()
	}
	return time.Now()
}

// setViewing: the page says which project it has open and whether it has focus.
func (s *Server) setViewing(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Client  string `json:"client"`
		Project int64  `json:"project"`
		Kai     bool   `json:"kai"`
		Agent   int64  `json:"agent"`
		Focused bool   `json:"focused"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	if in.Client == "" || len(in.Client) > 64 {
		writeErr(w, http.StatusBadRequest, "bad client")
		return
	}
	s.viewing.mu.Lock()
	now := s.viewing.clock()
	if s.viewing.m == nil {
		s.viewing.m = map[string]viewer{}
	}
	for k, v := range s.viewing.m { // pages closed long ago drop out, so the map does not grow
		if now.Sub(v.at) > viewingTTL {
			delete(s.viewing.m, k)
		}
	}
	s.viewing.m[in.Client] = viewer{project: in.Project, kai: in.Kai, agent: in.Agent, focused: in.Focused, at: now}
	s.viewing.mu.Unlock()
	if in.Kai && in.Focused && s.assistant != nil {
		s.assistant.Seen()
	}
	if in.Agent != 0 && in.Focused && s.team != nil {
		s.team.SeeNotice(in.Agent)
	}
	w.WriteHeader(http.StatusNoContent)
}

// Viewing says whether a page with focus has the project open (reported in the last 45 s).
func (s *Server) Viewing(projectID int64) bool {
	return s.looking(func(v viewer) bool { return v.project == projectID })
}

// ViewingKai: a page with focus shows the assistant's chat (its page or the open panel).
func (s *Server) ViewingKai() bool { return s.looking(func(v viewer) bool { return v.kai }) }

func (s *Server) looking(at func(viewer) bool) bool {
	s.viewing.mu.Lock()
	defer s.viewing.mu.Unlock()
	now := s.viewing.clock()
	for _, v := range s.viewing.m {
		if v.focused && at(v) && now.Sub(v.at) <= viewingTTL {
			return true
		}
	}
	return false
}

// NotifySnapshots: each project's state for notifications (same sources as "N need you" in the UI).
func (s *Server) NotifySnapshots() ([]notify.Snapshot, error) {
	projects, err := s.st.ListProjects()
	if err != nil {
		return nil, err
	}
	out := make([]notify.Snapshot, 0, len(projects))
	for _, p := range projects {
		snap, err := s.notifySnapshot(p)
		if err != nil {
			return nil, err
		}
		out = append(out, snap)
	}
	return out, nil
}

func (s *Server) notifySnapshot(p store.Project) (notify.Snapshot, error) {
	snap := notify.Snapshot{ProjectID: p.ID, Name: p.Name, Enabled: p.Notify, Needs: []notify.Item{}}
	agents, err := s.st.ListAgents(p.ID)
	if err != nil {
		return snap, err
	}
	tasks, err := s.st.ListTasks(p.ID)
	if err != nil {
		return snap, err
	}
	names := map[int64]string{}
	for _, a := range agents {
		names[a.ID] = a.Name
		if s.team.ActiveTaskID(a.ID) != 0 {
			snap.TaskWork = true
		}
	}
	name := func(id int64) string {
		if n := names[id]; n != "" {
			return n
		}
		return "An agent"
	}
	refs, titles := map[int64]string{}, map[int64]string{}
	for _, t := range tasks {
		refs[t.ID], titles[t.ID] = t.Ref(), t.Title
		if s.team.UserDecides(t, agents, p.Autonomy) {
			snap.Decides = append(snap.Decides, t.ID)
		}
		if t.Status == store.StatusDone {
			snap.Done++
		}
	}
	// on pause (Stop team) the project is stopped, even with tasks in the queue
	if !p.Paused {
		snap.Busy = s.team.ProjectActive(p.ID)
		if running, err := s.st.RunningLongCommands(p.ID); err == nil && len(running) > 0 { // it is not finished
			snap.Busy = true
		}
		for _, a := range agents {
			if snap.Busy {
				break
			}
			if st, _ := s.team.AgentStatus(a, tasks); st == team.StatusQueued {
				snap.Busy = true
			}
		}
	}
	for _, r := range s.team.ActiveRuns(p.ID) {
		run := notify.Run{Agent: name(r.AgentID), AgentID: r.AgentID, TaskID: r.TaskID, Kind: "chat", Since: r.Since}
		switch {
		case r.CardID != 0:
			run.Kind = "brainstorm"
		case r.TaskID != 0:
			run.Kind, run.Ref, run.Title = "task", refs[r.TaskID], titles[r.TaskID]
		}
		snap.Running = append(snap.Running, run)
	}
	// add records an item; detail sets the menu bar's task / time / urgency on it
	type detail struct {
		task   *int64
		agent  int64
		at     time.Time
		urgent bool
	}
	add := func(key, line string, d ...detail) {
		it := notify.Item{Key: key, Line: line}
		if len(d) > 0 {
			if d[0].task != nil {
				it.TaskID = *d[0].task
			}
			it.At, it.Urgent, it.AgentID = d[0].at, d[0].urgent, d[0].agent
		}
		snap.Needs = append(snap.Needs, it)
	}
	id := func(v int64) *int64 { return &v }

	questions, err := s.st.ListOpenQuestions(p.ID)
	if err != nil {
		return snap, err
	}
	for _, q := range questions {
		add(fmt.Sprintf("q:%d", q.ID), name(q.AgentID)+" asks: "+clip(plainLine(q.Text), 100), detail{task: q.TaskID, agent: q.AgentID, at: q.CreatedAt})
	}
	stuck, err := s.team.StuckTasks(p.ID, s.team.Now())
	if err != nil {
		return snap, err
	}
	for _, t := range stuck {
		line := "Nobody is working on " + t.Ref
		if t.Kind == "decision" {
			line = t.AgentName + " has not decided on " + t.Ref + " yet"
		}
		add(fmt.Sprintf("s:%d", t.TaskID), line, detail{task: id(t.TaskID), at: t.Since, urgent: true})
	}
	longs, err := s.longAsks(p.ID, tasks)
	if err != nil {
		return snap, err
	}
	for _, c := range longs {
		add(fmt.Sprintf("lc:%d", c.ID), c.Ref+": "+c.Label+" has been running for hours", detail{task: id(c.TaskID), at: c.StartedAt})
	}
	access, err := s.st.ListOpenAccessRequests(p.ID)
	if err != nil {
		return snap, err
	}
	dangers, err := s.st.ProjectDangers(p.ID)
	if err != nil {
		return snap, err
	}
	for _, r := range access {
		line := name(r.AgentID) + " was denied " + r.Tool
		switch {
		case r.Kind == store.AccessMCPAuth && mcpAuthName(r.Detail) != "":
			line = mcpAuthName(r.Detail) + " needs you to sign in"
		case skillOf(r) != "":
			line = fmt.Sprintf("%s wanted the skill %q", name(r.AgentID), skillOf(r))
		case r.Kind == store.AccessBlocked:
			line = name(r.AgentID) + " can't go on without " + clip(r.Prefix, 60) + " (blocked)"
		case r.Kind == store.AccessDanger:
			what := r.Effect
			if what == "" {
				what = dangerText(dangers, r.Prefix)
			}
			line = name(r.AgentID) + " wants your OK: " + clip(what, 90)
		case r.Prefix != "":
			line = name(r.AgentID) + " wants to run " + clip(r.Prefix, 60)
		}
		add(fmt.Sprintf("a:%d", r.ID), line, detail{task: r.TaskID, agent: r.AgentID, at: r.UpdatedAt, urgent: r.Kind == store.AccessBlocked})
	}
	agentReqs, err := s.st.ListOpenAgentRequests(p.ID)
	if err != nil {
		return snap, err
	}
	for _, r := range agentReqs {
		add(fmt.Sprintf("r:%d", r.ID), name(r.LeadID)+" wants to add "+r.Spec.Name, detail{agent: r.LeadID, at: r.CreatedAt})
	}
	work, err := s.st.ListPendingWork(p.ID)
	if err != nil {
		return snap, err
	}
	for _, r := range work {
		from := "A linked project"
		if fp, err := s.st.GetProject(r.FromProject); err == nil {
			from = fp.Name
		}
		add(fmt.Sprintf("w:%d", r.ID), from+" asks for work", detail{at: r.CreatedAt})
	}
	mcps, err := s.st.ListOpenMCPRequests(p.ID)
	if err != nil {
		return snap, err
	}
	for _, r := range mcps {
		add(fmt.Sprintf("m:%d", r.ID), name(r.AgentID)+" wants the MCP server "+r.Name, detail{agent: r.AgentID, at: r.CreatedAt})
	}
	hookReqs, err := s.st.ListOpenHookRequests(p.ID)
	if err != nil {
		return snap, err
	}
	for _, r := range hookReqs {
		add(fmt.Sprintf("hk:%d", r.ID), name(r.AgentID)+" wants a hook: "+clip(r.Hook.Name, 60), detail{agent: r.AgentID, at: r.CreatedAt})
	}
	modReqs, err := s.st.OpenModRequests(p.ID)
	if err != nil {
		return snap, err
	}
	for _, r := range modReqs {
		add(fmt.Sprintf("mod:%d", r.ID), name(r.AgentID)+" proposed the mod "+r.Name, detail{agent: r.AgentID, at: r.CreatedAt})
	}
	proposals, err := s.st.ListOpenProposals(p.ID)
	if err != nil {
		return snap, err
	}
	for _, it := range proposals {
		by := it.MadeBy
		if by == "" {
			by = "An agent"
		}
		if it.Update != nil {
			add(fmt.Sprintf("lu:%d", it.Update.ID), by+" made a new version of "+it.Name, detail{at: it.Update.CreatedAt})
			continue
		}
		add(fmt.Sprintf("l:%d", it.ID), by+" proposed "+it.Name+" for the Library", detail{at: it.CreatedAt})
	}
	// with Full autonomy the steps left to the user do not enter "need you" (as in the card)
	fills, err := s.st.ListFillIns(p.ID, !p.Autonomy)
	if err != nil {
		return snap, err
	}
	for _, f := range fills {
		ref := refs[f.TaskID]
		if ref == "" {
			ref = fmt.Sprintf("T-%d", f.Number)
		}
		add(fmt.Sprintf("f:%d", f.TaskID), ref+" has steps for you", detail{task: id(f.TaskID)})
	}
	acct, err := s.st.ProjectAccount(p.ID)
	if err != nil {
		return snap, err
	}
	if acct != nil && acct.LastError != "" {
		add(fmt.Sprintf("c:%d", acct.ID), "Claude account "+acct.Name+" failed", detail{urgent: true})
	}
	if p.Paused && p.LimitWait {
		name := store.DefaultAccountName
		if acct != nil {
			name = acct.Name
		}
		add(fmt.Sprintf("u:%d", p.ID), "Claude usage limit on "+name, detail{urgent: true})
	}
	return snap, nil
}

// clip cuts the text to n characters (on one line), with "…".
func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

var (
	mdStart = regexp.MustCompile(`(?m)^\s*(?:#{1,6}|>|[-*+])\s+`)
	mdLink  = regexp.MustCompile(`\[([^\]\n]+)\]\([^)\s]+\)`)
	mdMarks = strings.NewReplacer("**", "", "`", "")
)

// plainLine: a text on one line without its markdown marks, for places that do not draw markdown (the same as plain in needs-logic.js).
func plainLine(s string) string {
	s = mdLink.ReplaceAllString(mdStart.ReplaceAllString(s, " "), "$1")
	return strings.Join(strings.Fields(mdMarks.Replace(s)), " ")
}

// ProjectSnapshot: one project's state, for what the assistant follows there.
func (s *Server) ProjectSnapshot(id int64) (notify.Snapshot, error) {
	p, err := s.st.GetProject(id)
	if err != nil {
		return notify.Snapshot{}, err
	}
	return s.notifySnapshot(p)
}
