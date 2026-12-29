package store

import (
	"database/sql"
	"time"
)

// ToolUpdate is a new version of a published tool that waits for the user, because it asks for more than the one in use
// (Reasons). One per tool: a newer one takes its place.
type ToolUpdate struct {
	ID          int64     `json:"id"`
	ItemID      int64     `json:"itemId"`
	ProjectID   int64     `json:"projectId"`
	AgentID     int64     `json:"agentId"`
	AgentName   string    `json:"agentName"`
	TaskID      int64     `json:"taskId"`
	Base        int64     `json:"base"` // the version it was made from (LibraryVersion.ID)
	Description string    `json:"description"`
	Needs       []string  `json:"needs"`
	Secrets     []string  `json:"secrets"`
	Note        string    `json:"note"`
	Reasons     []string  `json:"reasons"`
	Dir         string    `json:"-"`
	CreatedAt   time.Time `json:"createdAt"`
}

const toolUpdateCols = `u.id, u.item_id, u.project_id, u.agent_id, COALESCE(a.name, ''), u.task_id, u.base, u.description, u.needs, u.secrets, u.note, u.reasons, u.dir, u.created_at
	FROM library_updates u LEFT JOIN agents a ON a.id = u.agent_id`

func scanToolUpdate(sc scanner) (ToolUpdate, error) {
	var u ToolUpdate
	var agent, task sql.NullInt64
	var needs, secrets, reasons, created string
	err := sc.Scan(&u.ID, &u.ItemID, &u.ProjectID, &agent, &u.AgentName, &task, &u.Base, &u.Description, &needs, &secrets, &u.Note, &reasons, &u.Dir, &created)
	if err == sql.ErrNoRows {
		return u, ErrNotFound
	}
	u.AgentID, u.TaskID = agent.Int64, task.Int64
	u.Needs, u.Secrets, u.Reasons, u.CreatedAt = parseList(needs), parseList(secrets), parseList(reasons), parseTime(created)
	return u, err
}

// SaveToolUpdate keeps the new version for the user's decision, in the place of the tool's previous one.
func (s *Store) SaveToolUpdate(u *ToolUpdate) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM library_updates WHERE item_id = ?`, u.ItemID); err != nil {
		return err
	}
	ts := now()
	res, err := tx.Exec(`INSERT INTO library_updates (item_id, project_id, agent_id, task_id, base, description, needs, secrets, note, reasons, dir, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, u.ItemID, u.ProjectID, nullID(u.AgentID), nullID(u.TaskID), u.Base, u.Description,
		jsonList(u.Needs), jsonList(u.Secrets), u.Note, jsonList(u.Reasons), u.Dir, ts)
	if err != nil {
		return err
	}
	if u.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	u.CreatedAt = parseTime(ts)
	return tx.Commit()
}

// ToolUpdateOf: the tool's version that waits for the user. ErrNotFound when none does.
func (s *Store) ToolUpdateOf(itemID int64) (ToolUpdate, error) {
	return scanToolUpdate(s.db.QueryRow(`SELECT `+toolUpdateCols+` WHERE u.item_id = ?`, itemID))
}

// ToolUpdates: the ones made in a project, the oldest first.
func (s *Store) ToolUpdates(projectID int64) ([]ToolUpdate, error) {
	rows, err := s.db.Query(`SELECT `+toolUpdateCols+` WHERE u.project_id = ? ORDER BY u.id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ToolUpdate
	for rows.Next() {
		u, err := scanToolUpdate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) DeleteToolUpdate(id int64) error {
	_, err := s.db.Exec(`DELETE FROM library_updates WHERE id = ?`, id)
	return err
}

// MoveTool puts the tool on a new version: what it says about itself, and the projects that were on the version before it
// (one pinned on an older version stays there).
func (s *Store) MoveTool(itemID, from, to int64, description string, needs, secrets []string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := mustAffect(tx.Exec(`UPDATE library_items SET description = ?, needs = ?, secrets = ? WHERE id = ?`, description, jsonList(needs), jsonList(secrets), itemID)); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE library_installs SET version_id = ? WHERE item_id = ? AND version_id = ?`, to, itemID, from); err != nil {
		return err
	}
	return tx.Commit()
}

// ToolsFrom: the published tools that come from a project.
func (s *Store) ToolsFrom(projectID int64) ([]LibraryItem, error) {
	all, err := s.ListLibraryItems(KindTool)
	if err != nil {
		return nil, err
	}
	var out []LibraryItem
	for _, it := range all {
		if it.SourceProjectID == projectID && it.Status == ItemPublished {
			out = append(out, it)
		}
	}
	return out, nil
}

// ToolWorkSince: a tool of the project was proposed, or got a new version (published or waiting for the user), since then.
func (s *Store) ToolWorkSince(projectID int64, since time.Time) (bool, error) {
	at := since.UTC().Format(time.RFC3339Nano)
	var n bool
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM library_items i WHERE i.kind = 'tool' AND i.source_project_id = ? AND (i.created_at >= ?
			OR EXISTS (SELECT 1 FROM library_versions v WHERE v.item_id = i.id AND v.created_at >= ?)
			OR EXISTS (SELECT 1 FROM library_updates u WHERE u.item_id = i.id AND u.created_at >= ?)))`, projectID, at, at, at).Scan(&n)
	return n, err
}

// ToolFromTask: the task proposed a tool.
func (s *Store) ToolFromTask(taskID int64) (bool, error) {
	var n bool
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM library_items WHERE kind = 'tool' AND source_task_id = ?)`, taskID).Scan(&n)
	return n, err
}
