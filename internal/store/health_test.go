package store

import (
	"path/filepath"
	"testing"
)

func TestCacheHealthReadsSchemaAndCountsWithoutRepairing(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.Health()
	if err != nil {
		t.Fatal(err)
	}
	if got.Schema != schemaVersion || got.ExpectedSchema != schemaVersion || got.Files != 0 {
		t.Fatalf("unexpected health: %+v", got)
	}
	if _, err := s.db.Exec("PRAGMA user_version = 1"); err != nil {
		t.Fatal(err)
	}
	got, err = s.Health()
	if err != nil {
		t.Fatal(err)
	}
	if got.Schema != 1 || got.ExpectedSchema != schemaVersion {
		t.Fatalf("health repaired or hid wrong schema: %+v", got)
	}
	var v int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		t.Fatal(err)
	}
	if v != 1 {
		t.Fatal("health changed cache schema")
	}
}
