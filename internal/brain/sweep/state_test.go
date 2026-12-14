package sweep

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileRoundTripAndMode(t *testing.T) {
	f := &File{Path: filepath.Join(t.TempDir(), "brain-sweep.json")}
	err := f.Update(func(s *State) error {
		s.Sessions[Key("claude", "s1")] = &Session{Agent: "claude", ID: "s1", Status: "done", Offset: 42}
		s.Candidates = append(s.Candidates, &Candidate{ID: CandidateID("s1", "a", "b"), Slug: "a", State: "open"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	st, err := f.Read()
	if err != nil || st.Sessions["claude/s1"].Offset != 42 || len(st.Candidates) != 1 {
		t.Fatalf("%+v %v", st, err)
	}
	fi, _ := os.Stat(f.Path)
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, want 0600", fi.Mode().Perm())
	}
}

func TestFileMissingIsEmptyAndCorruptIsAnError(t *testing.T) {
	dir := t.TempDir()
	f := &File{Path: filepath.Join(dir, "x.json")}
	if st, err := f.Read(); err != nil || st.Sessions == nil {
		t.Fatalf("missing file: %+v %v", st, err)
	}
	os.WriteFile(f.Path, []byte("{nope"), 0o600)
	if _, err := f.Read(); err == nil {
		t.Fatal("a corrupt file must be an error, never an empty state")
	}
	if err := f.Update(func(*State) error { return nil }); err == nil {
		t.Fatal("Update must not overwrite a corrupt file")
	}
}

func TestCandidateIDIsStable(t *testing.T) {
	// Persisted decisions must still match after an upgrade.
	const want = "4e65bb87eb0b7b2e"
	if got := CandidateID("s", "a", "b"); got != want {
		t.Fatalf("candidate ID = %q, want %q", got, want)
	}
	if CandidateID("t", "a", "b") == want || CandidateID("s", "c", "b") == want || CandidateID("s", "a", "c") == want {
		t.Fatal("changing session, slug or body should change the ID")
	}
}

func TestDropReasonsRoundTrip(t *testing.T) {
	f := &File{Path: filepath.Join(t.TempDir(), "brain-sweep.json")}
	f.Update(func(s *State) error {
		s.Sessions["claude/s1"] = &Session{Agent: "claude", ID: "s1", Status: "dropped", Dropped: 3, DropReasons: map[string]int{"evidence": 2, "slug": 1}}
		return nil
	})
	b, _ := os.ReadFile(f.Path)
	if !strings.Contains(string(b), `"dropReasons"`) {
		t.Fatalf("written as dropReasons: %s", b)
	}
	st, _ := f.Read()
	if r := st.Sessions["claude/s1"].DropReasons; r["evidence"] != 2 || r["slug"] != 1 {
		t.Fatalf("%v", r)
	}
}
