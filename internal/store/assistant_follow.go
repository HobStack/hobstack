package store

import (
	"database/sql"
	"errors"
	"time"
)

// assistant_follow.go: what HobStack's assistant follows for the user, and the news about it that waits for its next run.

// What a follow is about, its status, and the kinds of its items.
const (
	FollowTask    = "task"
	FollowMessage = "message"
	FollowProject = "project"

	FollowOpen  = "open"
	FollowEnded = "ended"
)

// Follow is one thing the assistant follows.
type Follow struct {
	ID        int64
	ProjectID int64
	MachineID string // the machine the project is on (project and agent ids are then its own); "" = this computer
	Remote    string // JSON of such a follow, owned by the assistant package
	Kind      string
	AgentID   int64  // a message: who got it
	About     string // what was asked: the task's title or the message, cut
	Status    string
	Seen      string // JSON of the state at the last look (the assistant package owns its shape); "" = never looked
	Exchanges int    // what the assistant did about it by itself since the user's last word
	CreatedAt time.Time
	EndedAt   *time.Time
}

// FollowEvent is one piece of news about a follow.
type FollowEvent struct {
	ID        int64
	FollowID  int64
	Key       string // what it is about ("task:12"): newer news of it replaces the one still waiting
	Text      string
	Shown     bool // already in the chat as a plain row
	CreatedAt time.Time
}

// FollowItems: the tasks and the messages a follow covers.
type FollowItems struct{ Tasks, Messages []int64 }

const followCols = `id, project_id, machine_id, remote, kind, agent_id, about, status, seen, exchanges, created_at, ended_at`

func scanFollow(sc scanner) (Follow, error) {
	var f Follow
	var created string
	var ended sql.NullString
	err := sc.Scan(&f.ID, &f.ProjectID, &f.MachineID, &f.Remote, &f.Kind, &f.AgentID, &f.About, &f.Status, &f.Seen, &f.Exchanges, &created, &ended)
	if errors.Is(err, sql.ErrNoRows) {
		return f, ErrNotFound
	} else if err != nil {
		return f, err
	}
	f.CreatedAt = parseTime(created)
	if ended.Valid {
		t := parseTime(ended.String)
		f.EndedAt = &t
	}
	return f, nil
}

// AddFollow saves an open follow and sets its ID, Status and CreatedAt.
func (s *Store) AddFollow(f *Follow) error {
	ts := now()
	res, err := s.db.Exec(`INSERT INTO assistant_follows (project_id, machine_id, remote, kind, agent_id, about, seen, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		f.ProjectID, f.MachineID, f.Remote, f.Kind, f.AgentID, f.About, f.Seen, ts)
	if err != nil {
		return err
	}
	if f.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	f.Status, f.CreatedAt = FollowOpen, parseTime(ts)
	return nil
}

func (s *Store) GetFollow(id int64) (Follow, error) {
	return scanFollow(s.db.QueryRow(`SELECT `+followCols+` FROM assistant_follows WHERE id = ?`, id))
}

// OpenFollows: the open follows of a project of this computer (0 = all of them, other machines' too), oldest first.
func (s *Store) OpenFollows(projectID int64) ([]Follow, error) {
	rows, err := s.db.Query(`SELECT `+followCols+` FROM assistant_follows WHERE status = 'open' AND (?1 = 0 OR project_id = ?1 AND machine_id = '') ORDER BY id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Follow
	for rows.Next() {
		f, err := scanFollow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// SaveFollow writes the state of the last look (Seen, Status) together with the news it found, so a restart neither loses
// nor repeats them. gone: keys of news no longer true; the ones still waiting are dropped.
func (s *Store) SaveFollow(f Follow, news []FollowEvent, at time.Time, gone ...string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ts := at.UTC().Format(time.RFC3339Nano)
	var ended any
	if f.Status == FollowEnded {
		ended = ts
	}
	if err := mustAffect(tx.Exec(`UPDATE assistant_follows SET seen = ?, remote = ?, status = ?, ended_at = ? WHERE id = ?`, f.Seen, f.Remote, f.Status, ended, f.ID)); err != nil {
		return err
	}
	for _, key := range gone {
		if _, err := tx.Exec(`DELETE FROM assistant_events WHERE follow_id = ? AND key = ? AND delivered_at IS NULL`, f.ID, key); err != nil {
			return err
		}
	}
	for _, e := range news {
		// the row's id changes with its text: a run that already read the old one does not mark the new one as delivered
		if _, err := tx.Exec(`DELETE FROM assistant_events WHERE follow_id = ? AND key = ? AND delivered_at IS NULL`, f.ID, e.Key); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO assistant_events (follow_id, key, text, created_at) VALUES (?, ?, ?, ?)`, f.ID, e.Key, e.Text, ts); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// AddFollowItem adds a task or a message to the follow (nothing when it is already there).
func (s *Store) AddFollowItem(followID int64, kind string, itemID int64) error {
	_, err := s.db.Exec(`INSERT OR IGNORE INTO assistant_follow_items (follow_id, kind, item_id) VALUES (?, ?, ?)`, followID, kind, itemID)
	return err
}

func (s *Store) FollowItems(followID int64) (FollowItems, error) {
	var out FollowItems
	rows, err := s.db.Query(`SELECT kind, item_id FROM assistant_follow_items WHERE follow_id = ? ORDER BY item_id`, followID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		var id int64
		if err := rows.Scan(&kind, &id); err != nil {
			return out, err
		}
		if kind == FollowTask {
			out.Tasks = append(out.Tasks, id)
		} else {
			out.Messages = append(out.Messages, id)
		}
	}
	return out, rows.Err()
}

// WaitingFollowEvents: the news no run of the assistant got yet, oldest first.
func (s *Store) WaitingFollowEvents() ([]FollowEvent, error) {
	rows, err := s.db.Query(`SELECT id, follow_id, key, text, shown, created_at FROM assistant_events WHERE delivered_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FollowEvent
	for rows.Next() {
		var e FollowEvent
		var created string
		if err := rows.Scan(&e.ID, &e.FollowID, &e.Key, &e.Text, &e.Shown, &created); err != nil {
			return nil, err
		}
		e.CreatedAt = parseTime(created)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) MarkFollowEventsDelivered(ids []int64, at time.Time) error {
	for _, id := range ids {
		if _, err := s.db.Exec(`UPDATE assistant_events SET delivered_at = ? WHERE id = ?`, at.UTC().Format(time.RFC3339Nano), id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) MarkFollowEventShown(id int64) error {
	_, err := s.db.Exec(`UPDATE assistant_events SET shown = 1 WHERE id = ?`, id)
	return err
}

// CountExchange: the assistant is about to do something about the follow by itself; false = it already did max things.
func (s *Store) CountExchange(followID int64, max int) (bool, error) {
	res, err := s.db.Exec(`UPDATE assistant_follows SET exchanges = exchanges + 1 WHERE id = ? AND exchanges < ?`, followID, max)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// InheritExchanges: work begun while reporting on the follow from counts together with it, so it brings no new allowance.
func (s *Store) InheritExchanges(followID, from int64) error {
	_, err := s.db.Exec(`UPDATE assistant_follows SET exchanges = MAX(exchanges, COALESCE((SELECT exchanges FROM assistant_follows WHERE id = ?), 0)) WHERE id = ?`, from, followID)
	return err
}

// ResetExchanges: the user said something.
func (s *Store) ResetExchanges() error {
	_, err := s.db.Exec(`UPDATE assistant_follows SET exchanges = 0 WHERE exchanges != 0`)
	return err
}

// Wakes: the assistant's runs nobody asked for.
type Wakes struct {
	Today int
	Last  time.Time // zero = never
	Told  bool      // the user was told today that the limit was reached
}

func wakeDay(at time.Time) string { return at.Local().Format("2006-01-02") }

func (s *Store) WakeState(at time.Time) (Wakes, error) {
	var w Wakes
	var day, last, told string
	err := s.db.QueryRow(`SELECT wake_day, wake_count, wake_at, wake_told FROM assistant_state WHERE id = 1`).Scan(&day, &w.Today, &last, &told)
	if day != wakeDay(at) {
		w.Today = 0
	}
	if last != "" {
		w.Last = parseTime(last)
	}
	w.Told = told == wakeDay(at)
	return w, err
}

func (s *Store) CountWake(at time.Time) error {
	_, err := s.db.Exec(`UPDATE assistant_state SET wake_count = CASE WHEN wake_day = ?1 THEN wake_count + 1 ELSE 1 END, wake_day = ?1, wake_at = ?2
		WHERE id = 1`, wakeDay(at), at.UTC().Format(time.RFC3339Nano))
	return err
}

func (s *Store) TellWakeLimit(at time.Time) error {
	_, err := s.db.Exec(`UPDATE assistant_state SET wake_told = ? WHERE id = 1`, wakeDay(at))
	return err
}

// ---- from a message to its work ----

// MessageRun: the run that received the message; "" = not delivered yet (or delivered by a version that did not keep it).
func (s *Store) MessageRun(id int64) (string, error) {
	var run string
	err := s.db.QueryRow(`SELECT taken_run FROM messages WHERE id = ?`, id).Scan(&run)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return run, err
}

// SetTaskOriginRun: the run created the task, or took it at the user's request.
func (s *Store) SetTaskOriginRun(taskID int64, runID string) error {
	_, err := s.db.Exec(`UPDATE tasks SET origin_run = ? WHERE id = ?`, runID, taskID)
	return err
}

// TasksOfRun: the tasks the run created or took, and the ones made from the user's answers to its questions.
func (s *Store) TasksOfRun(runID string) ([]int64, error) {
	if runID == "" {
		return nil, nil
	}
	return s.ids(`SELECT id FROM tasks WHERE origin_run = ?1
		UNION SELECT task_id FROM questions WHERE run_id = ?1 AND task_id IS NOT NULL ORDER BY 1`, runID)
}

// ThreadTasks: the tasks that continue the given one.
func (s *Store) ThreadTasks(taskID int64) ([]int64, error) {
	return s.ids(`SELECT id FROM tasks WHERE thread_id = ? AND id > ? ORDER BY id`, taskID, taskID)
}

// LastFailedRun: the newest failed run on the task and its error; "" = none.
func (s *Store) LastFailedRun(taskID int64) (id, cause string, err error) {
	err = s.db.QueryRow(`SELECT id, error FROM runs WHERE task_id = ? AND status = 'failed' ORDER BY rowid DESC LIMIT 1`, taskID).Scan(&id, &cause)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	return id, cause, err
}

// StopFollow ends the follow and drops its news still waiting: the user no longer wants to hear about it.
func (s *Store) StopFollow(id int64) error {
	if err := mustAffect(s.db.Exec(`UPDATE assistant_follows SET status = 'ended', ended_at = ? WHERE id = ? AND status = 'open'`, now(), id)); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM assistant_events WHERE follow_id = ? AND delivered_at IS NULL`, id)
	return err
}

// OpenQuestionOfRun: the run asked the user something that still waits.
func (s *Store) OpenQuestionOfRun(runID string) (bool, error) {
	var yes bool
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM questions WHERE run_id = ? AND status = 'open')`, runID).Scan(&yes)
	return yes, err
}

// RunReply: what the run said in the agent's chat ("" = nothing).
func (s *Store) RunReply(runID string) (string, error) {
	var text string
	err := s.db.QueryRow(`SELECT text FROM messages WHERE run_id = ? AND kind = 'msg' AND author != 'user' ORDER BY id DESC LIMIT 1`, runID).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return text, err
}
