package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"hobstack/internal/avatars"
)

// ListAvatarShapes: the user's own avatar shapes, the oldest first.
func (s *Store) ListAvatarShapes() ([]avatars.Shape, error) {
	rows, err := s.db.Query(`SELECT id, name, parts, eye_at FROM avatar_shapes ORDER BY created_at, rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []avatars.Shape{}
	for rows.Next() {
		var a avatars.Shape
		var parts, eyes string
		if err := rows.Scan(&a.ID, &a.Name, &parts, &eyes); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(parts), &a.Parts); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(eyes), &a.EyeAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AddAvatarShape saves a shape that passed avatars.Clean; the same drawing again only takes the new name.
func (s *Store) AddAvatarShape(a avatars.Shape) error {
	parts, err := json.Marshal(a.Parts)
	if err != nil {
		return err
	}
	eyes, err := json.Marshal(a.EyeAt)
	if err != nil {
		return err
	}
	res, err := s.db.Exec(`INSERT INTO avatar_shapes (id, name, parts, eye_at, created_at)
		SELECT ?, ?, ?, ?, ? WHERE (SELECT COUNT(*) FROM avatar_shapes) < ? OR EXISTS (SELECT 1 FROM avatar_shapes WHERE id = ?)
		ON CONFLICT(id) DO UPDATE SET name = excluded.name`, a.ID, a.Name, string(parts), string(eyes), now(), avatars.MaxOwn, a.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ShapeError(fmt.Sprintf("there are already %d shapes of yours; delete one first", avatars.MaxOwn))
	}
	return nil
}

// ShapeError: why a shape could not be added or deleted, for the user.
type ShapeError string

func (e ShapeError) Error() string { return string(e) }

func (s *Store) HasAvatarShape(id string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM avatar_shapes WHERE id = ?`, id).Scan(&n)
	return n > 0, err
}

// DeleteAvatarShape deletes a shape nobody wears; otherwise a ShapeError names the agents that do.
func (s *Store) DeleteAvatarShape(id string) error {
	rows, err := s.db.Query(`SELECT name FROM agents WHERE deleted = 0 AND avatar LIKE 'bot:' || ? || ':%' ORDER BY id LIMIT 6`, id)
	if err != nil {
		return err
	}
	names, err := scanStrings(rows)
	if err != nil {
		return err
	}
	if len(names) > 5 {
		names = append(names[:5], "others")
	}
	if len(names) > 0 {
		return ShapeError("it is the avatar of " + strings.Join(names, ", ") + "; give them another one first")
	}
	return mustAffect(s.db.Exec(`DELETE FROM avatar_shapes WHERE id = ?`, id))
}

func scanStrings(rows *sql.Rows) ([]string, error) {
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// leadAvatars gives the root leads of a just-created project an avatar of their own, inside its creation transaction: a shape
// and a color few other agents have (avatars.ForLead).
func leadAvatars(tx *sql.Tx, team []Agent) error {
	rows, err := tx.Query(`SELECT avatar FROM agents WHERE deleted = 0 AND avatar <> ''`)
	if err != nil {
		return err
	}
	used, err := scanStrings(rows)
	if err != nil {
		return err
	}
	for i := range team {
		a := &team[i]
		if a.ParentID != nil || a.Detached || a.Avatar != "" {
			continue
		}
		a.Avatar = avatars.ForLead(used)
		used = append(used, a.Avatar)
		if _, err := tx.Exec(`UPDATE agents SET avatar = ? WHERE id = ?`, a.Avatar, a.ID); err != nil {
			return err
		}
	}
	return nil
}
