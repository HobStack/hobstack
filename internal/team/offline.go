package team

import (
	"log"
	"time"

	"hobstack/internal/runner"
	"hobstack/internal/store"
)

// No network: a run that failed because Claude could not be reached says nothing about the work. The task goes back to
// Queued instead of Review, the messages the run could not even start on wait for the next one, and the project tries
// again by itself after a wait that grows. A new message from the user tries at once.

// offline: a project whose last runs could not reach Claude; guarded by t.mu.
type offline struct {
	until time.Time // no run starts before it
	tries int
}

// offlineWaits: how long the project waits after each failure in a row; the last one repeats.
var offlineWaits = []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 5 * time.Minute, 15 * time.Minute}

const offlineText = "Claude can't be reached (no internet?). HobStack tries again by itself."

// wentOffline notes the failure; first = the project was not known to be offline. Runs that fail together count once.
func (t *Team) wentOffline(projectID int64) (first bool) {
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	o, known := t.offline[projectID]
	if known && now.Before(o.until) {
		return false
	}
	wait := offlineWaits[min(o.tries, len(offlineWaits)-1)]
	t.offline[projectID] = offline{until: now.Add(wait), tries: o.tries + 1}
	time.AfterFunc(wait+time.Second, func() { t.Kick(projectID) })
	return !known
}

func (t *Team) isOffline(projectID int64) bool {
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	return now.Before(t.offline[projectID].until)
}

// backOnline: a run reached Claude, or the user wants to try now.
func (t *Team) backOnline(projectID int64) {
	t.mu.Lock()
	delete(t.offline, projectID)
	t.mu.Unlock()
}

// offlineFailed: what a run that could not reach Claude leaves in the chat, and its messages back in the queue when it had
// done nothing yet. The task is recordOutcome's.
func (t *Team) offlineFailed(ar activeRun, a store.Agent, o runner.Outcome) error {
	first := t.wentOffline(ar.projectID)
	log.Printf("project %d: agent %s could not reach Claude: %s", ar.projectID, a.Name, o.Error)
	again := len(o.ToolUses) == 0
	if again {
		if err := t.st.ReturnMessages(o.RunID); err != nil {
			return err
		}
	}
	switch {
	case !again && ar.taskID == 0:
		return t.note(ar.projectID, a.ID, "Run failed: "+o.Error, true)
	case first:
		return t.note(ar.projectID, a.ID, offlineText, true)
	}
	return nil
}
