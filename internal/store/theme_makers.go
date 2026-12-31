package store

import (
	"database/sql"
	"errors"
)

// ThemeMaker: the project whose agent installed the theme (install_theme); 0 = the user imported it.
func (s *Store) ThemeMaker(slug string) (int64, error) {
	var id int64
	err := s.db.QueryRow(`SELECT project_id FROM theme_makers WHERE slug = ?`, slug).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// SetThemeMaker: projectID 0 = the user's own from now on (imported by hand, or removed).
func (s *Store) SetThemeMaker(slug string, projectID int64) error {
	if projectID == 0 {
		_, err := s.db.Exec(`DELETE FROM theme_makers WHERE slug = ?`, slug)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO theme_makers (slug, project_id) VALUES (?, ?)
		ON CONFLICT(slug) DO UPDATE SET project_id = excluded.project_id`, slug, projectID)
	return err
}
