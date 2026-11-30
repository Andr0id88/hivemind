package services

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/store"
)

func TestDirectoriesAreRecentExistingAndUnique(t *testing.T) {
	dir := t.TempDir()
	hub, err := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "c.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer hub.Close()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	os.Mkdir(a, 0o755)
	os.Mkdir(b, 0o755)
	gone := filepath.Join(dir, "deleted")
	t0 := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	var evs []agent.Event
	for i, p := range []string{a, gone, b, a} { // a is newest, then b
		evs = append(evs, agent.Prompt{Agent: "claude", Key: string(rune('k' + i)), Session: string(rune('s' + i)), Project: p, At: t0.Add(time.Duration(i) * time.Minute), Text: "x"})
	}
	if err := hub.Store.Apply("f", storeState(), evs); err != nil {
		t.Fatal(err)
	}
	got, err := NewSessionsService(hub).Directories(10)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{a, b}; !reflect.DeepEqual(got, want) {
		t.Errorf("directories = %v, want %v (newest first, no duplicates, no deleted ones)", got, want)
	}
}

func storeState() store.FileState { return store.FileState{Size: 1, Offset: 1} }

func TestTimelineReadsTheSessionsOwnTranscript(t *testing.T) {
	dir := t.TempDir()
	hub, err := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "c.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer hub.Close()
	tr, _ := filepath.Abs("../timeline/testdata/claude.jsonl")
	at := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	if err := hub.Store.Apply(tr, storeState(), []agent.Event{agent.Prompt{Agent: "claude", Key: "k", Session: "s1", Project: "/home/u/proj", At: at, Text: "make the store faster"}}); err != nil {
		t.Fatal(err)
	}
	steps, err := NewSessionsService(hub).Timeline("claude", "s1")
	if err != nil || len(steps.Rows) == 0 || steps.Rows[0].Text != "make the store faster" {
		t.Fatalf("rows %+v, %v", steps, err)
	}
	if st, err := NewSessionsService(hub).Timeline("claude", "unknown"); err != nil || !st.NoFile {
		t.Errorf("a session with no transcript: %+v %v", st, err)
	}
}

func TestRecordResetCountsFromThen(t *testing.T) {
	dir := t.TempDir()
	hub, err := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "c.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer hub.Close()
	s := NewRecordService(hub, prefs.Open(filepath.Join(dir, "prefs.json")))
	if v, err := s.Record(); err != nil || len(v.Rows) != 0 || v.Min != 5 {
		t.Fatalf("empty record = %+v %v", v, err)
	}
	if err := s.Reset(); err != nil {
		t.Fatal(err)
	}
	if since := recordSince(hub); since.IsZero() || time.Since(since) > time.Minute || since.Nanosecond() == 0 && since.Second() == 0 {
		t.Errorf("since = %v", since)
	}
}

func TestProjectSessionsAndSearchFilterBeforeLimit(t *testing.T) {
	dir := t.TempDir()
	hub, err := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "c.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer hub.Close()
	at := time.Now()
	var events []agent.Event
	for i := 0; i < 12; i++ {
		project := "/repo/other"
		if i == 0 {
			project = "/repo/app"
		}
		if i == 1 {
			project = "/repo/app/sub"
		}
		if i == 2 {
			project = "/repo/application"
		}
		key := string(rune('a' + i))
		events = append(events, agent.Prompt{Agent: "codex", Key: key, Session: key, Project: project, At: at.Add(time.Duration(i) * time.Minute), Text: "review keyboard"})
	}
	if err = hub.Store.Apply("f", storeState(), events); err != nil {
		t.Fatal(err)
	}
	svc := NewSessionsService(hub)
	rows, err := svc.ListProject("", 2, "/repo/app")
	if err != nil || len(rows) != 2 {
		t.Fatalf("scoped list: %+v %v", rows, err)
	}
	hits, err := svc.SearchProject("keyboard", "", 2, "/repo/app")
	if err != nil || len(hits) != 2 {
		t.Fatalf("scoped search: %+v %v", hits, err)
	}
	for _, h := range hits {
		if !projectMatch(h.Project, "/repo/app") || h.Project == "/repo/application" {
			t.Fatal("sibling matched", h.Project)
		}
	}
	all, err := svc.ListProject("", 100, "")
	if err != nil || len(all) != 12 {
		t.Fatalf("All projects: %d %v", len(all), err)
	}
}
