package store

import "database/sql"

// git_seen: the refs (remote branches, or tags) HobStack last saw for a checkout, so the
// "New commits on remote" / "New version" hooks fire once per change, also across restarts.

// GitSeen returns the refs recorded for a checkout (ref -> sha). recorded is false when the
// checkout was never recorded (then nothing should fire: the first look only records).
func (s *Store) GitSeen(checkout string) (refs map[string]string, recorded bool, err error) {
	var one int
	switch err := s.db.QueryRow(`SELECT 1 FROM git_seen_checkouts WHERE checkout = ?`, checkout).Scan(&one); err {
	case nil:
	case sql.ErrNoRows:
		return map[string]string{}, false, nil
	default:
		return nil, false, err
	}
	rows, err := s.db.Query(`SELECT ref, sha FROM git_seen WHERE checkout = ?`, checkout)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	refs = map[string]string{}
	for rows.Next() {
		var ref, sha string
		if err := rows.Scan(&ref, &sha); err != nil {
			return nil, false, err
		}
		refs[ref] = sha
	}
	return refs, true, rows.Err()
}

// SetGitSeen replaces every recorded ref of the checkout with refs.
func (s *Store) SetGitSeen(checkout string, refs map[string]string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM git_seen WHERE checkout = ?`, checkout); err != nil {
		return err
	}
	for ref, sha := range refs {
		if _, err := tx.Exec(`INSERT INTO git_seen (checkout, ref, sha) VALUES (?, ?, ?)`, checkout, ref, sha); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO git_seen_checkouts (checkout) VALUES (?)`, checkout); err != nil {
		return err
	}
	return tx.Commit()
}
