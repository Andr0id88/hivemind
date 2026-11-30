package onesource

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRestoreGuardBlocksPreviouslyQueuedSyncAndKeepsOtherAdoptions(t *testing.T) {
	v := setup(t)
	os.MkdirAll(filepath.Dir(v.sc.Source), 0700)
	os.WriteFile(v.sc.Source, []byte("Original"), 0600)
	target := v.sc.Targets[0].Path
	p, err := v.e.Preview(v.sc, target)
	if err != nil {
		t.Fatal(err)
	}
	if err = v.e.Write(v.sc, p); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(v.homes.Home, "repo")
	os.MkdirAll(project, 0700)
	other := Repo(v.cfg, project)
	os.MkdirAll(filepath.Dir(other.Source), 0700)
	os.WriteFile(other.Source, []byte("Other"), 0600)
	p, err = v.e.Preview(other, other.Targets[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	if err = v.e.Write(other, p); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(v.homes.Home, "sync.json")
	os.WriteFile(cfg, []byte(`{"scopes":["global"]}`), 0600)
	d, _ := ReadDocument(cfg)
	state, _ := v.e.RestoreState()
	entered := make(chan struct{})
	resume := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- v.e.RestoreGuard(v.sc, d, state, `{"scopes":[]}`, func() error { return nil }, func() error { close(entered); <-resume; return os.WriteFile(v.sc.Source, []byte("Restored"), 0600) })
	}()
	<-entered
	worker := &Engine{State: v.e.State}
	syncDone := make(chan error, 1)
	go func() {
		n, e := worker.SyncManaged(v.sc)
		if n != 0 && e == nil {
			e = os.ErrInvalid
		}
		syncDone <- e
	}()
	select {
	case e := <-syncDone:
		t.Fatalf("sync bypassed restore lock: %v", e)
	case <-time.After(30 * time.Millisecond):
	}
	close(resume)
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if e := <-syncDone; e != nil {
		t.Fatal(e)
	}
	got, _ := os.ReadFile(target)
	if string(got) != Render(v.sc.Source, "Original") {
		t.Fatal("queued sync applied restored text without adoption")
	}
	last, e := v.e.load()
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := last[target]; ok {
		t.Fatal("selected adoption survived")
	}
	if _, ok := last[other.Targets[0].Path]; !ok {
		t.Fatal("other scope adoption cleared")
	}
}
