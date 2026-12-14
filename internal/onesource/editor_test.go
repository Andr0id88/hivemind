package onesource

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestConcurrentEditorsOnlyOneWins(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "note.md")
	if err := os.WriteFile(p, []byte("start"), 0o640); err != nil {
		t.Fatal(err)
	}
	// A restrictive umask can strip the group bit during creation.
	if err := os.Chmod(p, 0o640); err != nil {
		t.Fatal(err)
	}
	doc, err := ReadDocument(p)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, text := range []string{"one", "two"} {
		wg.Add(1)
		go func(text string) {
			defer wg.Done()
			e := &Engine{State: filepath.Join(d, "state.json")}
			_, err := e.SaveDocument(doc, text)
			results <- err
		}(text)
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("%d editors overwrote the same revision", wins)
	}
	st, _ := os.Stat(p)
	if st.Mode().Perm() != 0o640 {
		t.Fatal("permissions changed")
	}
}

func TestEditorLimitsAndSyncDoesNotRecreateDeletedFile(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "note.md")
	os.WriteFile(p, []byte(strings.Repeat("x", MaxDocument+1)), 0o600)
	if _, err := ReadDocument(p); err == nil {
		t.Fatal("read unbounded file")
	}
	e := &Engine{State: filepath.Join(d, "state.json")}
	sc := Scope{Name: "global", Source: filepath.Join(d, "source.md"), Targets: []Target{{Name: "note.md", Path: p}}}
	os.Remove(p)
	os.WriteFile(sc.Source, []byte("first"), 0o600)
	plan, err := e.Preview(sc, p)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.Write(sc, plan); err != nil {
		t.Fatal(err)
	}
	os.Remove(p)
	os.WriteFile(sc.Source, []byte("second"), 0o600)
	if n, err := e.SyncManaged(sc); err != nil || n != 0 {
		t.Fatalf("%d %v", n, err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("recreated deliberately deleted file")
	}
}

func TestSyncRejectsChangedLinkEvenWithIdenticalContent(t *testing.T) {
	d := t.TempDir()
	e := &Engine{State: filepath.Join(d, "state.json")}
	target := filepath.Join(d, "AGENTS.md")
	sc := Scope{Name: "global", Source: filepath.Join(d, "source.md"), Targets: []Target{{Name: "AGENTS.md", Path: target}}}
	os.WriteFile(sc.Source, []byte("first"), 0o600)
	p, err := e.Preview(sc, target)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.Write(sc, p); err != nil {
		t.Fatal(err)
	}
	copy := filepath.Join(d, "unrelated.md")
	os.WriteFile(copy, []byte(p.Text), 0o600)
	os.Remove(target)
	os.Symlink(copy, target)
	os.WriteFile(sc.Source, []byte("next"), 0o600)
	if n, err := e.SyncManaged(sc); err != nil || n != 0 {
		t.Fatalf("%d %v", n, err)
	}
	b, _ := os.ReadFile(copy)
	if string(b) != p.Text {
		t.Fatal("wrote to a different destination")
	}
	if st := e.Status(sc); st.Targets[0].State != Drifted {
		t.Fatalf("%+v", st)
	}
}
