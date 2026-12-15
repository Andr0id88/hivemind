package sqlsnap

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestCopyInTemporaryFolderWithURIPunctuation(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "session.db")
	db, err := sql.Open("sqlite", source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE messages (id INTEGER); INSERT INTO messages VALUES (7)"); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(dir, "run#1?test")
	if err := os.Mkdir(tmp, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tmp)
	copyDB, closeCopy, err := Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer closeCopy()
	var got int
	if err := copyDB.QueryRow("SELECT id FROM messages").Scan(&got); err != nil || got != 7 {
		t.Fatalf("read %d from snapshot: %v", got, err)
	}
}
