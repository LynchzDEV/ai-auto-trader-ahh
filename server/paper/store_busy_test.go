package paper

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// A reader holding a lock during Save must not wedge the store: after the reader goes
// away the next Save has to succeed (regression: w5 ledger stuck 2026-12-06).
func TestSaveRecoversAfterBusyCommit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l.db")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.db.Exec(`PRAGMA busy_timeout = 50`); err != nil {
		t.Fatal(err)
	}
	b := NewBroker(1000, 4, 2)
	if err := s.Save(b, SessionState{}); err != nil {
		t.Fatal(err)
	}
	r, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	r.SetMaxOpenConns(1)
	tx, err := r.Begin()
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRow(`SELECT count(*) FROM account`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	b.Cash = 1100
	err = s.Save(b, SessionState{})
	t.Logf("save while reader holds lock: %v", err)
	tx.Rollback()
	r.Close()
	b.Cash = 1200
	if err := s.Save(b, SessionState{}); err != nil {
		t.Fatalf("save after reader released: %v", err)
	}
	got, _, ok, err := s.Load()
	if err != nil || !ok {
		t.Fatalf("load: %v %v", ok, err)
	}
	if got.Cash != 1200 {
		t.Fatalf("cash %v want 1200", got.Cash)
	}
}
