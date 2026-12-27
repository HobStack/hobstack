package store

import (
	"errors"
	"strings"
)

// assistant_work.go: what the assistant's actions in projects need (assistant/changes_work.go).

// ProjectUsed: the project has tasks, messages or runs (a project just created has none).
func (s *Store) ProjectUsed(id int64) (bool, error) {
	var used bool
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM tasks WHERE project_id = ?1) OR EXISTS (SELECT 1 FROM messages WHERE project_id = ?1)
		OR EXISTS (SELECT 1 FROM runs r JOIN agents a ON a.id = r.agent_id WHERE a.project_id = ?1)`, id).Scan(&used)
	return used, err
}

// SetAssistantBatchProject ties a batch to the project it created.
func (s *Store) SetAssistantBatchProject(id, projectID int64) error {
	_, err := s.db.Exec(`UPDATE assistant_batches SET project_id = ? WHERE id = ?`, projectID, id)
	return err
}

// LastTaskEventID: the newest step in the task's history; 0 = none.
func (s *Store) LastTaskEventID(taskID int64) (int64, error) {
	var id int64
	err := s.db.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM task_events WHERE task_id = ?`, taskID).Scan(&id)
	return id, err
}

// MarkTaskEventsVia: the user's own steps after the event `after` were made through via: "You sent it back: x" ->
// "You sent it back (via Kai): x". actor is how the history names the user.
func (s *Store) MarkTaskEventsVia(taskID, after int64, actor, via string) error {
	events, err := s.ListTaskEvents(taskID)
	if err != nil {
		return err
	}
	for _, e := range events {
		if e.ID <= after || e.Actor != actor || !strings.HasPrefix(e.Text, "You ") || strings.Contains(e.Text, "(via "+via+")") {
			continue
		}
		mark := " (via " + via + ")"
		text := e.Text + mark
		if head, rest, ok := strings.Cut(e.Text, ": "); ok {
			text = head + mark + ": " + rest
		}
		if _, err := s.db.Exec(`UPDATE task_events SET text = ? WHERE id = ?`, text, e.ID); err != nil {
			return err
		}
	}
	return nil
}

// ProjectFootprint sums up what a project is made of: its settings, its agents and how many rows each table holds for
// it. The assistant's Undo of a new project compares it, so it never removes what the user added since. What HobStack
// writes by itself in a new project (code notes and their run) and the assistant's own cards are left out.
func (s *Store) ProjectFootprint(id int64) (string, error) {
	rows, err := s.db.Query(`SELECT m.name FROM sqlite_master m JOIN pragma_table_info(m.name) c ON c.name = 'project_id'
		WHERE m.type = 'table' AND m.name NOT IN ('assistant_batches', 'project_memory_runs') ORDER BY m.name`)
	if err != nil {
		return "", err
	}
	var tables []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			rows.Close()
			return "", err
		}
		tables = append(tables, t)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil { // one connection: released before the next query
		return "", err
	}
	var b strings.Builder
	one := func(query string) error {
		var v string
		if err := s.db.QueryRow(query, id).Scan(&v); err != nil {
			return err
		}
		b.WriteString(v + "\n")
		return nil
	}
	queries := []string{
		`SELECT json_array(name, goal, context, category, max_parallel, budget_usd, autonomy, avatar, COALESCE(account_id, 0)) FROM projects WHERE id = ?`,
		`SELECT json_group_array(json_array(id, name, role, model, effort, responsibilities, background, instructions, done_def, parent_id, reviewer_id))
			FROM (SELECT * FROM agents WHERE project_id = ? ORDER BY id)`,
		`SELECT json_group_array(json_array(id, name, path, context)) FROM (SELECT * FROM project_folders WHERE project_id = ? ORDER BY id)`,
		`SELECT 'project_links ' || COUNT(*) FROM project_links WHERE ?1 IN (project_a, project_b)`,
	}
	for _, t := range tables {
		where := ""
		if t == "project_memory" {
			where = ` AND author_name <> 'HobStack'`
		}
		queries = append(queries, `SELECT '`+t+` ' || COUNT(*) FROM `+t+` WHERE project_id = ?`+where)
	}
	for _, q := range queries {
		if err := one(q); err != nil {
			return "", err
		}
	}
	return b.String(), nil
}
