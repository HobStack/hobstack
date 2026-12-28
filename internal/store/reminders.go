package store

import (
	"sort"
	"time"
)

// ReminderRun is the run_id of an assistant message that no run wrote: a reminder that came due.
const ReminderRun = "reminder"

// Reminder is a short message the user gets at DueAt; AgentID 0 = from the assistant.
type Reminder struct {
	ID      int64     `json:"id"`
	AgentID int64     `json:"agentId,omitempty"`
	Text    string    `json:"text"`
	DueAt   time.Time `json:"dueAt"`
}

func (s *Store) AddReminder(r *Reminder) error {
	var agent any
	if r.AgentID != 0 {
		agent = r.AgentID
	}
	res, err := s.db.Exec(`INSERT INTO reminders (agent_id, text, due_at, created_at) VALUES (?, ?, ?, ?)`,
		agent, r.Text, r.DueAt.UTC().Format(time.RFC3339Nano), now())
	if err != nil {
		return err
	}
	r.ID, err = res.LastInsertId()
	return err
}

// ListReminders returns those still waiting, everyone's, the first due first.
func (s *Store) ListReminders() ([]Reminder, error) {
	rows, err := s.db.Query(`SELECT id, COALESCE(agent_id, 0), text, due_at FROM reminders ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Reminder{}
	for rows.Next() {
		var r Reminder
		var due string
		if err := rows.Scan(&r.ID, &r.AgentID, &r.Text, &due); err != nil {
			return nil, err
		}
		r.DueAt = parseTime(due)
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].DueAt.Before(out[j].DueAt) })
	return out, rows.Err()
}

// TakeReminder removes it; false = it was already told or cancelled.
func (s *Store) TakeReminder(id int64) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM reminders WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
