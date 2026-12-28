// Package remind tells the user something at a set time ("notify me in 10 seconds", "remind me at 17:00"): one clock for the
// assistant and the leads. The reminders are in the database, so one that came due while HobStack was closed is told at start.
package remind

import (
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"hobstack/internal/store"
)

const (
	MaxText    = 140 // it has to fit beside the desktop icon
	maxWaiting = 20  // per agent, and for the assistant
	maxAhead   = 366 * 24 * time.Hour
	late       = 2 * time.Minute // told later than this, the message says when it was due
	// a timer does not advance while the computer sleeps: with something waiting the clock is read again at least this often
	maxNap = 30 * time.Second
)

// Clock keeps the reminders and calls tell when one is due (never with its lock held).
type Clock struct {
	st    *store.Store
	tell  func(store.Reminder)
	mu    sync.Mutex
	timer *time.Timer
	done  bool
}

func New(st *store.Store, tell func(store.Reminder)) *Clock { return &Clock{st: st, tell: tell} }

// Start tells what came due while HobStack was closed and sets the timer for the rest.
func (c *Clock) Start() { c.tick() }

func (c *Clock) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.done = true
	if c.timer != nil {
		c.timer.Stop()
	}
}

// Add saves a reminder of an agent (0 = the assistant) for the moment asked: in = seconds from now, or at = a local time.
func (c *Clock) Add(agentID int64, text string, in any, at string) (store.Reminder, error) {
	r := store.Reminder{AgentID: agentID, Text: strings.Join(strings.Fields(text), " ")}
	if r.Text == "" {
		return r, errors.New("text: one short sentence, what the user is to be told")
	}
	if len([]rune(r.Text)) > MaxText {
		return r, fmt.Errorf("text is too long: one short sentence, at most %d characters", MaxText)
	}
	var err error
	if r.DueAt, err = When(in, at, time.Now()); err != nil {
		return r, err
	}
	mine, err := c.Waiting(agentID)
	if err != nil {
		return r, err
	}
	if len(mine) >= maxWaiting {
		return r, fmt.Errorf("%d are already waiting; cancel some first", maxWaiting)
	}
	if err := c.st.AddReminder(&r); err != nil {
		return r, err
	}
	c.arm()
	return r, nil
}

// Waiting: the agent's own (0 = the assistant's), the first due first.
func (c *Clock) Waiting(agentID int64) ([]store.Reminder, error) {
	all, err := c.st.ListReminders()
	mine := []store.Reminder{}
	for _, r := range all {
		if r.AgentID == agentID {
			mine = append(mine, r)
		}
	}
	return mine, err
}

// Cancel drops one of the agent's reminders, id 0 = all of them; it returns how many were waiting.
func (c *Clock) Cancel(agentID, id int64) (int, error) {
	mine, err := c.Waiting(agentID)
	n := 0
	for _, r := range mine {
		if id != 0 && r.ID != id {
			continue
		}
		taken, terr := c.st.TakeReminder(r.ID)
		if terr != nil {
			return n, terr
		}
		if taken {
			n++
		}
	}
	return n, err
}

// tick tells what is due and sets the timer for the next one.
func (c *Clock) tick() {
	list, err := c.st.ListReminders()
	if err != nil {
		log.Printf("reminders: %v", err)
	}
	for _, r := range list {
		over := time.Since(r.DueAt)
		if over < 0 {
			break
		}
		// taken before it is told: a crash in between loses one, it is never told twice
		if ok, err := c.st.TakeReminder(r.ID); err != nil || !ok {
			continue
		}
		if over > late {
			r.Text += " (" + r.DueAt.Local().Format("Jan 2, 15:04") + ")"
		}
		c.tell(r)
	}
	c.arm()
}

func (c *Clock) arm() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.timer != nil {
		c.timer.Stop()
	}
	list, err := c.st.ListReminders()
	if c.done || (err == nil && len(list) == 0) {
		return
	}
	nap := maxNap
	if err == nil {
		nap = max(0, min(maxNap, time.Until(list[0].DueAt)))
	}
	c.timer = time.AfterFunc(nap, c.tick)
}

// When reads the moment asked: in = a number of seconds, or at = "17:00" (today, tomorrow when it has passed) or
// "2026-12-31 17:00", local time. Neither = now.
func When(in any, at string, now time.Time) (time.Time, error) {
	at = strings.TrimSpace(at)
	if in != nil && in != "" {
		if at != "" {
			return time.Time{}, errors.New("give either in_seconds or at, not both")
		}
		secs, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(in)), 64)
		if err != nil || !(secs >= 0) {
			return time.Time{}, errors.New("in_seconds must be a number of seconds from now")
		}
		if secs > maxAhead.Seconds() {
			return time.Time{}, errors.New("too far away: at most a year from now")
		}
		return now.Add(time.Duration(secs * float64(time.Second))), nil
	}
	if at == "" {
		return now, nil
	}
	now = now.Local()
	if t, err := time.ParseInLocation("15:04", at, time.Local); err == nil {
		due := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, time.Local)
		if !due.After(now) {
			due = time.Date(now.Year(), now.Month(), now.Day()+1, t.Hour(), t.Minute(), 0, 0, time.Local)
		}
		return due, nil
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", strings.Replace(at, "T", " ", 1), time.Local)
	switch {
	case err != nil:
		return t, errors.New(`at must be a local time: "17:00" or "2026-12-31 17:00"`)
	case !t.After(now):
		return t, fmt.Errorf("that time has passed; it is %s now", now.Format("2006-01-02 15:04"))
	case t.Sub(now) > maxAhead:
		return t, errors.New("too far away: at most a year from now")
	}
	return t, nil
}

// Say: when it is due, for the tools' answers.
func Say(due time.Time) string { return due.Local().Format("Mon, Jan 2, 15:04:05") }
