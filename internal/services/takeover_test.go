package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/overview"
)

func takeoverHub(t *testing.T) (*TakeoverService, string) {
	s, data, _ := takeoverHubIn(t)
	return s, data
}

func takeoverHubIn(t *testing.T) (*TakeoverService, string, string) {
	t.Helper()
	dir := t.TempDir()
	hub, err := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "c.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hub.Close() })
	proj := filepath.Join(dir, "proj")
	os.Mkdir(proj, 0o755)
	tr, _ := filepath.Abs("../takeover/testdata/claude.jsonl")
	t0 := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	evs := []agent.Event{
		agent.Prompt{Agent: "claude", Key: "1", Session: "sess-aaaa-1", Project: proj, At: t0, Text: "make the store faster"},
		agent.Prompt{Agent: "claude", Key: "2", Session: "sess-aaaa-1", Project: proj, At: t0.Add(time.Minute), Text: "and keep it small"},
		agent.Prompt{Agent: "claude", Key: "3", Session: "sess-aaaa-1", Project: proj, At: t0.Add(2 * time.Minute), Text: "!export TOKEN=hunter2"},
		agent.Prompt{Agent: "claude", Key: "4", Session: "gone/../../x", Project: "/no/such/dir", At: t0, Text: "x"},
		agent.Prompt{Agent: "claude", Key: "5", Session: "nodir", Project: "", At: t0, Text: "x"},
	}
	if err := hub.Store.Apply(tr, storeState(), evs); err != nil {
		t.Fatal(err)
	}
	return NewTakeoverService(hub), dir, proj
}

func TestPrepareWritesAHandoffFromTheTranscript(t *testing.T) {
	s, data, proj := takeoverHubIn(t)
	d, err := s.Prepare("claude", "sess-aaaa-1", "codex")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"make the store faster", "and keep it small", "internal/store/index.go", "Batch the writes", "Next I was going to batch"} {
		if !strings.Contains(d.Text, want) {
			t.Errorf("handoff lacks %q", want)
		}
	}
	if strings.Contains(d.Text, "hunter2") || strings.Contains(d.Text, "SECRET") {
		t.Error("tool output or a command leaked (a ! line is a shell command, not a prompt)")
	}
	if d.Dir != proj || d.To != "codex" || !strings.HasPrefix(d.Path, filepath.Join(data, "handoffs", "continue")) {
		t.Errorf("draft = %+v", d)
	}
	if b, _ := os.ReadFile(d.Path); string(b) != d.Text {
		t.Error("file and text differ")
	}
	if fi, _ := os.Stat(d.Path); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	if d2, err := s.PrepareDir("claude", proj+"/", "copilot"); err != nil || d2.Session != "sess-aaaa-1" {
		t.Errorf("by directory: %+v %v", d2, err)
	}
	if _, err := s.Prepare("claude", "sess-aaaa-1", "claude"); err == nil {
		t.Error("handed to itself")
	}
	if _, err := s.PrepareDir("codex", proj, "claude"); err == nil {
		t.Error("no codex session there")
	}
	if _, err := s.Prepare("claude", "nodir", "codex"); err == nil || !strings.Contains(err.Error(), "directory") {
		t.Errorf("no directory: %v", err)
	}
	if _, err := s.Prepare("claude", "gone/../../x", "codex"); err == nil || !strings.Contains(err.Error(), "no longer there") {
		t.Errorf("directory gone: %v", err)
	}
	es, _ := os.ReadDir(filepath.Join(data, "handoffs"))
	for _, e := range es {
		if e.Name() != "continue" {
			t.Errorf("a draft escaped the drafts directory: %s", e.Name())
		}
	}
}

func TestDraftNamesAreSafe(t *testing.T) {
	if n := safeName("gone/../../x"); strings.ContainsAny(n, "/.") {
		t.Errorf("name = %q", n)
	}
}

func TestSaveWritesOnlyDrafts(t *testing.T) {
	s, data := takeoverHub(t)
	d, _ := s.Prepare("claude", "sess-aaaa-1", "codex")
	if err := s.Save(d.Path, "edited"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(d.Path); string(b) != "edited" {
		t.Errorf("= %q", b)
	}
	outside := filepath.Join(data, "prefs.md")
	os.WriteFile(outside, []byte("x"), 0o600)
	link := filepath.Join(filepath.Dir(d.Path), "link.md")
	os.Symlink(outside, link)
	for _, p := range []string{outside, filepath.Join(filepath.Dir(d.Path), "..", "..", "prefs.md"), link, "/etc/passwd"} {
		if err := s.Save(p, "pwned"); err == nil {
			t.Errorf("saved to %s", p)
		}
	}
	if b, _ := os.ReadFile(outside); string(b) != "x" {
		t.Error("wrote outside the drafts")
	}
	if _, err := s.Load(link); err == nil {
		t.Error("loaded through a link out of the drafts")
	}
	os.WriteFile(d.Path, []byte("edited in nvim"), 0o600)
	if got, err := s.Load(d.Path); err != nil || got != "edited in nvim" {
		t.Errorf("load = %q %v", got, err)
	}
	if err := s.Save(d.Path, strings.Repeat("x", 61<<10)); err == nil {
		t.Error("too long to start an agent with")
	}
	if err := s.Save(d.Path, "  "); err == nil {
		t.Error("empty")
	}
	os.WriteFile(d.Path, []byte(strings.Repeat("x", 61<<10)), 0o600)
	if _, err := s.Load(d.Path); err == nil {
		t.Error("loaded a draft too long to start an agent with")
	}
}
