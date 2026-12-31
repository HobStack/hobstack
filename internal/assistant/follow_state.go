package assistant

// follow_state.go: what is news about the work the assistant follows. Pure: the state at the last look, saved with the
// follow, against the state now. Whatever happened in between, only where things stand now is told, so a look missed or a
// restart changes nothing.

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"hobstack/internal/notify"
	"hobstack/internal/store"
)

// quiet: how long a followed project must stay without work to have stopped (as for the system notifications)
const quiet = notify.Quiet

const maxNews = 600 // characters of one piece of news

// facts: how things stand now, for one follow.
type facts struct {
	Since       time.Time     // the follow's start
	Again       time.Duration // look again after this long: an answer is being saved; 0 = no need
	Project     string
	Paused      bool
	PauseReason string // why HobStack paused the team; "" = the user did, or it runs
	Busy        bool   // something runs or can run now
	TaskWork    bool   // a run on a task is active
	Done        int    // the project's Done tasks
	AgentBusy   bool   // a message's agent works or has something to read
	Messages    []msgFact
	Tasks       []taskFact // the followed tasks (Top) with their sub-tasks
	Needs       []needFact // everything in the project's Needs you
	Wrote       time.Time  // a followed project: when the user last wrote to its lead themselves; zero = never
}

type msgFact struct {
	ID      int64
	AgentID int64
	Agent   string
	Gone    bool   // the agent (or its chat) was deleted
	Run     string // the run that received it; "" = still waiting
	Ended   bool
	Status  string // the run's, once it ended
	Reply   string
	Asked   bool          // the run asked the user something that still waits
	Again   time.Duration // it just ended without an answer: look again after this long
}

type taskFact struct {
	ID, AgentID            int64
	Ref, Title, Status     string
	Outcome                string
	Top                    bool // followed itself, not a part of another followed task
	UserDecides            bool
	FailedRun, FailedError string // the newest failed run on it
}

type needFact struct {
	Key, Line       string
	TaskID, AgentID int64
	At              time.Time // when it appeared; zero = unknown
}

// old: it already waited for the user when the follow began (its agent or task joined the follow later).
func (n needFact) old(since time.Time) bool {
	kind, _, _ := strings.Cut(n.Key, ":")
	return slices.Contains([]string{"q", "a", "r", "m", "hk", "mod"}, kind) && !n.At.IsZero() && n.At.Before(since)
}

// seen: what the last look saw, kept as JSON with the follow.
type seen struct {
	Pause    string           `json:"pause,omitempty"`
	Answered []int64          `json:"answered,omitempty"`
	Tasks    map[int64]string `json:"tasks,omitempty"`  // taskState
	Failed   map[int64]string `json:"failed,omitempty"` // task -> run
	Needs    []string         `json:"needs,omitempty"`
	// a followed project
	Worked    bool      `json:"worked,omitempty"` // a task was worked on since the last "stopped working"
	Idle      time.Time `json:"idle,omitzero"`    // since when nothing works
	DoneStart int       `json:"doneStart,omitempty"`
	Stop      time.Time `json:"stop,omitzero"` // when it last stopped working; zero = not since the follow began
}

type news struct{ Key, Text string }

type lookResult struct {
	seen  seen
	news  []news
	gone  []string // keys of older news that are no longer true
	ended bool
	again time.Duration // look again after this long even if nothing changes; 0 = no need
}

// baseline: the state a follow starts from; what already is so is not news.
func baseline(kind string, now facts, at time.Time) seen {
	return compare(kind, seen{DoneStart: now.Done}, now, at).seen
}

// newsState: where a task stands, as far as the user is concerned; "" = agents take care of it.
func newsState(t taskFact) string {
	switch {
	case t.UserDecides && t.Status == store.StatusReview:
		return "review"
	case !t.Top && t.Status != store.StatusBlocked: // blocked waits for a person, wherever it is
		return ""
	case t.Status == store.StatusDone, t.Status == store.StatusArchived, t.Status == store.StatusBlocked:
		return t.Status
	}
	return ""
}

func taskNews(t taskFact, state string) string {
	name := fmt.Sprintf("%s %q", t.Ref, t.Title)
	out := map[string]string{"review": name + " waits for the user's decision.", store.StatusDone: name + " is done.",
		store.StatusArchived: name + " was deleted.", store.StatusBlocked: name + " is blocked."}[state]
	if t.Outcome != "" && state != store.StatusArchived {
		out += " Outcome: " + t.Outcome
	}
	return out
}

func compare(kind string, prev seen, now facts, at time.Time) lookResult {
	r := lookResult{seen: seen{Tasks: map[int64]string{}, Failed: map[int64]string{}, Worked: prev.Worked, Idle: prev.Idle, DoneStart: prev.DoneStart, Stop: prev.Stop}}
	tell := func(key, text string) {
		r.news = append(r.news, news{key, cut(strings.Join(strings.Fields(text), " "), maxNews)})
	}

	// the user talks to the lead of the followed project themselves: it tells them in its own chat, a second report is noise
	last := prev.Stop
	if last.IsZero() {
		last = now.Since
	}
	direct := kind == store.FollowProject && now.Wrote.After(last)

	open := false // something is still to come
	tree, agents := map[int64]bool{}, map[int64]bool{}
	for _, m := range now.Messages {
		agents[m.AgentID] = true
		if !m.Gone && !m.Ended {
			open = true
			continue
		}
		open = open || m.Asked
		r.seen.Answered = append(r.seen.Answered, m.ID)
		if slices.Contains(prev.Answered, m.ID) {
			continue
		}
		key := fmt.Sprintf("message:%d", m.ID)
		switch {
		case m.Gone:
			tell(key, m.Agent+" was deleted before answering.")
		case m.Reply != "":
			tell(key, m.Agent+" answered: "+m.Reply)
		case m.Status == store.RunDone:
			tell(key, m.Agent+" read the message and wrote no answer.")
		default:
			tell(key, fmt.Sprintf("%s's run was %s before it answered.", m.Agent, map[string]string{store.RunFailed: "cut by an error",
				store.RunStopped: "stopped", store.RunInterrupted: "interrupted"}[m.Status]))
		}
	}

	for _, t := range now.Tasks {
		tree[t.ID], agents[t.AgentID] = true, true
		if t.Top && t.Status != store.StatusDone && t.Status != store.StatusArchived {
			open = true
		}
		if state := newsState(t); state != "" {
			r.seen.Tasks[t.ID] = state
			if prev.Tasks[t.ID] != state {
				tell(fmt.Sprintf("task:%d", t.ID), taskNews(t, state))
			}
		}
		if t.FailedRun != "" {
			r.seen.Failed[t.ID] = t.FailedRun
			if prev.Failed[t.ID] != t.FailedRun {
				tell(fmt.Sprintf("failed:%d", t.ID), fmt.Sprintf("A run on %s %q failed: %s", t.Ref, t.Title, t.FailedError))
			}
		}
	}

	for _, n := range now.Needs {
		switch {
		case strings.HasPrefix(n.Key, "u:"): // a usage limit is told by the pause
			continue
		case kind == store.FollowProject, strings.HasPrefix(n.Key, "c:"), tree[n.TaskID], n.TaskID == 0 && agents[n.AgentID]:
		default:
			continue
		}
		r.seen.Needs = append(r.seen.Needs, n.Key)
		if !direct && !slices.Contains(prev.Needs, n.Key) && !n.old(now.Since) {
			tell("need:"+n.Key, n.Line)
		}
	}

	if now.Paused {
		r.seen.Pause = now.PauseReason
		if now.PauseReason != "" && now.PauseReason != prev.Pause {
			tell("pause", "The team of "+now.Project+" was stopped by HobStack: "+now.PauseReason)
		}
	}

	for id := range prev.Tasks {
		if r.seen.Tasks[id] == "" {
			r.gone = append(r.gone, fmt.Sprintf("task:%d", id))
		}
	}
	for _, key := range prev.Needs {
		if !slices.Contains(r.seen.Needs, key) {
			r.gone = append(r.gone, "need:"+key)
		}
	}
	if prev.Pause != "" && r.seen.Pause == "" {
		r.gone = append(r.gone, "pause")
	}

	switch kind {
	case store.FollowTask:
		r.ended = !open
	case store.FollowMessage:
		r.ended = !open && (now.Paused || !now.AgentBusy)
	case store.FollowProject:
		stopped(&r, now, at, direct, tell)
	}
	return r
}

// stopped: a followed project worked and has been quiet for a minute. direct: the user hears it from the lead.
func stopped(r *lookResult, now facts, at time.Time, direct bool, tell func(key, text string)) {
	s := &r.seen
	if now.Busy {
		s.Idle = time.Time{}
		s.Worked = s.Worked || now.TaskWork
		return
	}
	if s.Idle.IsZero() {
		s.Idle = at
	}
	if now.Paused { // the user stopped it, or the pause already told why
		s.Worked, s.DoneStart = false, now.Done
	}
	if !s.Worked {
		return
	}
	if left := quiet - at.Sub(s.Idle); left > 0 {
		r.again = left
		return
	}
	text := "The team of " + now.Project + " stopped working"
	if n := now.Done - s.DoneStart; n > 0 {
		text += ": " + count(n, "task", "tasks") + " done since the last time"
	}
	s.Worked, s.DoneStart, s.Stop = false, now.Done, at
	if !direct {
		tell("stopped", text+".")
	}
}
