package store

import "time"

// Notice is what a lead told the user with notify_user and the user has not seen yet.
type Notice struct {
	ID        int64     `json:"id"`
	ProjectID int64     `json:"projectId"`
	Project   string    `json:"project"`
	AgentID   int64     `json:"agentId"`
	AgentName string    `json:"agentName"`
	Text      string    `json:"text"`
	Message   bool      `json:"message,omitempty"` // an ordinary message in its chat, not notify_user (team/unread.go)
	CreatedAt time.Time `json:"createdAt"`
}

// SetNotice saves the agent's notice; the one it had is replaced.
func (s *Store) SetNotice(agentID int64, text string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM agent_notices WHERE agent_id = ?`, agentID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO agent_notices (agent_id, text, created_at) VALUES (?, ?, ?)`, agentID, text, now()); err != nil {
		return err
	}
	return tx.Commit()
}

// SetMessageNotice: the agent wrote in its chat and the user has not read it. The last message counts; what it told with
// notify_user stays until seen.
func (s *Store) SetMessageNotice(agentID int64, text string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM agent_notices WHERE agent_id = ? AND message = 1`, agentID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO agent_notices (agent_id, text, created_at, message) VALUES (?, ?, ?, 1)
		ON CONFLICT (agent_id) DO NOTHING`, agentID, text, now()); err != nil {
		return err
	}
	return tx.Commit()
}

// ListNotices returns the unseen notices, the newest first; projectID 0 = every project's.
func (s *Store) ListNotices(projectID int64) ([]Notice, error) {
	rows, err := s.db.Query(`SELECT n.id, a.project_id, p.name, a.id, a.name, n.text, n.created_at, n.message
		FROM agent_notices n JOIN agents a ON a.id = n.agent_id JOIN projects p ON p.id = a.project_id
		WHERE a.deleted = 0 AND (? = 0 OR a.project_id = ?) ORDER BY n.id DESC`, projectID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Notice{}
	for rows.Next() {
		var n Notice
		var at string
		if err := rows.Scan(&n.ID, &n.ProjectID, &n.Project, &n.AgentID, &n.AgentName, &n.Text, &at, &n.Message); err != nil {
			return nil, err
		}
		n.CreatedAt = parseTime(at)
		out = append(out, n)
	}
	return out, rows.Err()
}

// SeeNotice: the user has the agent's chat before their eyes; seen = there was a notice.
func (s *Store) SeeNotice(agentID int64) (seen bool, err error) {
	r, err := s.db.Exec(`DELETE FROM agent_notices WHERE agent_id = ?`, agentID)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}
