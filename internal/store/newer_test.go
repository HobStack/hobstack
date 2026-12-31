package store

import (
	"errors"
	"path/filepath"
	"testing"
)

// An older HobStack must not work on a database a newer one has changed.
func TestOpenRefusesNewerDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`PRAGMA user_version = 9999`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = Open(path); err == nil {
		s.Close()
	}
	if !errors.Is(err, ErrNewerDatabase) {
		t.Fatalf("got %v", err)
	}
}
