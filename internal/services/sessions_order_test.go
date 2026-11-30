package services

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/worklist"
)

// The sessions you worked in come first; a favourite above them, even a
// short one; short and automated ones last.
func TestSessionsListYourWorkFirst(t *testing.T) {
	dir := t.TempDir()
	hub, err := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "c.db")})
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 10, 6, 8, 0, 0, 0, time.UTC)
	var evs []agent.Event
	for i := range 5 {
		evs = append(evs, agent.Prompt{Agent: "claude", Key: "work@" + string(rune('a'+i)), Session: "work", Project: "/p", At: t0.Add(time.Duration(i) * time.Minute), Text: "w"})
	}
	evs = append(evs, agent.Prompt{Agent: "codex", Key: "brief@1", Session: "brief", Project: "/p", At: t0.Add(time.Hour), Text: "you are a specialist"})
	if err := hub.Store.Apply("f", storeState(), evs); err != nil {
		t.Fatal(err)
	}
	s := NewSessionsService(hub)
	s.marks = worklist.OpenMarks(filepath.Join(dir, "marks.json"))
	order := func() string {
		rows, err := s.ListProject("", 10, "")
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range rows {
			x := r.ID
			if r.Fav {
				x += "*"
			}
			if r.Short {
				x += "~"
			}
			out = append(out, x)
		}
		return strings.Join(out, " ")
	}
	if got := order(); got != "work brief~" {
		t.Errorf("order = %s", got)
	}
	if err := s.Favourite("codex", "brief", true); err != nil {
		t.Fatal(err)
	}
	if got := order(); got != "brief* work" {
		t.Errorf("with a favourite = %s", got)
	}
}
