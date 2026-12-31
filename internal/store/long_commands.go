package store

import "time"

// The states of a long command.
const (
	LongRunning     = "running"
	LongEnded       = "ended"       // by itself, with any exit code
	LongStopped     = "stopped"     // by the user or its agent
	LongInterrupted = "interrupted" // nobody knows how it ended: the computer was restarted
)

// LongAsked / LongLeave: after two hours the user is asked once whether it may go on.
const (
	LongAsked = "asked"
	LongLeave = "leave"
)

// LongCommand: a command HobStack runs for an agent on a task (run_long_command).
type LongCommand struct {
	ID        int64     `json:"id"`
	ProjectID int64     `json:"projectId"`
	TaskID    int64     `json:"taskId"`
	AgentID   int64     `json:"agentId"`
	RunID     string    `json:"-"`
	Command   string    `json:"command"`
	Label     string    `json:"label"`
	Plan      string    `json:"-"`
	Workdir   string    `json:"-"`
	Status    string    `json:"status"`
	Exit      int       `json:"exit"`
	Ask       string    `json:"ask"`
	StartedAt time.Time `json:"startedAt"`
	EndedAt   time.Time `json:"-"`
}

const longCols = `id, project_id, task_id, agent_id, run_id, command, label, plan, workdir, status, exit_code, long_ask, started_at, ended_at`

func (s *Store) longCommands(where string, args ...any) ([]LongCommand, error) {
	rows, err := s.db.Query(`SELECT `+longCols+` FROM long_commands WHERE `+where+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LongCommand{}
	for rows.Next() {
		var c LongCommand
		var start, end string
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.TaskID, &c.AgentID, &c.RunID, &c.Command, &c.Label, &c.Plan, &c.Workdir,
			&c.Status, &c.Exit, &c.Ask, &start, &end); err != nil {
			return nil, err
		}
		c.StartedAt = parseTime(start)
		if end != "" {
			c.EndedAt = parseTime(end)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// AddLongCommand saves a command about to start; it sets the ID and the start time.
func (s *Store) AddLongCommand(c *LongCommand) error {
	at := now()
	r, err := s.db.Exec(`INSERT INTO long_commands (project_id, task_id, agent_id, run_id, command, label, plan, workdir, started_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.ProjectID, c.TaskID, c.AgentID, c.RunID, c.Command, c.Label, c.Plan, c.Workdir, at)
	if err != nil {
		return err
	}
	c.Status, c.StartedAt = LongRunning, parseTime(at)
	c.ID, err = r.LastInsertId()
	return err
}

// DropLongCommand forgets one that could not start.
func (s *Store) DropLongCommand(id int64) error {
	_, err := s.db.Exec(`DELETE FROM long_commands WHERE id = ?`, id)
	return err
}

// RunningLongCommands: projectID 0 = every project's.
func (s *Store) RunningLongCommands(projectID int64) ([]LongCommand, error) {
	return s.longCommands(`status = 'running' AND (? = 0 OR project_id = ?)`, projectID, projectID)
}

// TaskLongCommand: the command running on the task, nil = none.
func (s *Store) TaskLongCommand(taskID int64) (*LongCommand, error) {
	list, err := s.longCommands(`status = 'running' AND task_id = ?`, taskID)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// EndLongCommand closes a running command; ended = this call did it (Stop and the end can meet).
func (s *Store) EndLongCommand(id int64, status string, exit int) (ended bool, err error) {
	r, err := s.db.Exec(`UPDATE long_commands SET status = ?, exit_code = ?, ended_at = ? WHERE id = ? AND status = 'running'`, status, exit, now(), id)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

// SetLongAsk records the question about a command that runs for hours, or the user's "leave it".
func (s *Store) SetLongAsk(id int64, ask string) error {
	return mustAffect(s.db.Exec(`UPDATE long_commands SET long_ask = ? WHERE id = ? AND status = 'running'`, ask, id))
}

// LongCommandEndedInRun: a command the run asked for ended by itself before the run did.
func (s *Store) LongCommandEndedInRun(runID string) (bool, error) {
	var yes bool
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM long_commands WHERE run_id = ? AND run_id != '' AND status IN ('ended', 'interrupted'))`, runID).Scan(&yes)
	return yes, err
}
