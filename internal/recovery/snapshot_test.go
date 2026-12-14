package recovery

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixture() Snapshot {
	return Snapshot{Version: Version, Saved: time.Now().UTC(), Entries: []Entry{{ID: "one", Kind: "codex", Dir: "/tmp/repo", Conversation: "abc-123"}}}
}
func TestAtomicRevisionAndCrashTemporary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workspace.json")
	first := fixture()
	rev, err := Write(path, "", first)
	if err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(path)
	if st.Mode().Perm() != 0600 {
		t.Fatal(st.Mode())
	}
	// Power loss during a new write leaves a truncated temporary file, never
	// truncates the published snapshot and never causes it to be replayed.
	os.WriteFile(filepath.Join(filepath.Dir(path), ".workspace-crash.tmp"), []byte(`{"entries":`), 0600)
	got, current, err := Read(path)
	if err != nil || current != rev || got.Entries[0].Conversation != "abc-123" {
		t.Fatalf("%+v %v", got, err)
	}
	second := first
	second.UI.Project = "/tmp/new"
	next, err := Write(path, rev, second)
	if err != nil || next == rev {
		t.Fatalf("%s %v", next, err)
	}
	if _, err := Write(path, rev, first); err == nil {
		t.Fatal("stale revision overwrote snapshot")
	}
	got, _, _ = Read(path)
	if got.UI.Project != "/tmp/new" {
		t.Fatal("lost winner")
	}
}

// tmux 3.8 reports window_layout as JSON. Rejecting it made every capture
// fail silently, freezing the snapshot at the last pre-3.8 workspace.
func TestTmux38JSONLayoutIsSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workspace.json")
	s := fixture()
	s.Entries[0].Pane, s.Entries[0].SourcePane = "%3", "%3"
	s.Entries[0].Layout = `{"V":2,"L":{"t":"h","w":80,"h":24,"x":0,"y":0,"c":[{"t":"p","w":40,"h":24,"x":0,"y":0,"l":0,"i":0,"I":"%3"},{"t":"p","w":39,"h":24,"x":41,"y":0,"a":true,"i":1,"I":"%4"}]}}`
	s.Entries[0].SourceLayout = s.Entries[0].Layout
	if _, err := Write(path, "", s); err != nil {
		t.Fatalf("JSON layout rejected: %v", err)
	}
	for _, bad := range []string{`{"V":2,"L":`, `{"V":2} trailing`, `[1,2]`} {
		s.Entries[0].Layout = bad
		if err := Validate(s); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestInvalidSnapshots(t *testing.T) {
	for _, data := range []string{`{`, `{"version":999}`, `{"version":1,"entries":[{"id":"x","dir":"relative"}]}`, strings.Repeat("x", MaxBytes+1)} {
		path := filepath.Join(t.TempDir(), "workspace.json")
		os.WriteFile(path, []byte(data), 0600)
		if _, _, err := Read(path); err == nil {
			t.Fatalf("accepted %q", data[:min(len(data), 50)])
		}
	}
	for _, id := range []string{"--help", "x; touch /tmp/unsafe", "$(echo bad)", "a\nb"} {
		if ValidConversation(id) {
			t.Fatalf("accepted %q", id)
		}
	}
}

func TestMissingSchemaCannotBeOverwritten(t *testing.T) {
	for _, data := range []string{"null", "{}", `{"entries":[]}`} {
		path := filepath.Join(t.TempDir(), "workspace.json")
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		_, rev, err := Read(path)
		if err == nil || rev == "" {
			t.Errorf("unversioned snapshot %q: revision %q, error %v", data, rev, err)
		}
		if _, err := Write(path, rev, fixture()); err == nil {
			t.Errorf("overwrote unversioned snapshot %q", data)
		}
	}
}

func TestPreserveInvalidRefusesReadFailures(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workspace.json")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	_, rev, err := Read(path)
	if err == nil {
		t.Fatal("expected a directory read error")
	}
	if err := PreserveInvalid(path, rev); err == nil {
		t.Error("treated an unreadable path as corrupt JSON")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("moved unreadable path: %v", err)
	}
}
