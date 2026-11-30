package sweep

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/brain"
)

func vault(t *testing.T) *brain.Vault {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "flaky.md"), []byte("---\nname: flaky\ndescription: internal/hive TestCancel TempDir cleanup race on CI; rerun the failed job\n---\nold body\n"), 0o644)
	v, err := brain.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestPromptCarriesContext(t *testing.T) {
	v := vault(t)
	p := Prompt(Digest{Text: "USER: hi", Day: time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)},
		Context{RootIndex: "- [Flaky](flaky.md)", ProjectIndex: "- [P](p.md)", Folder: "projects/repo-x",
			Related: v.Notes, Open: []string{"open one"}, Dismissed: []string{"rejected one"}})
	for _, want := range []string{"USER: hi", "2026-09-20", "- [Flaky](flaky.md)", "- [P](p.md)", "projects/repo-x",
		"flaky.md", "old body", "open one", "rejected one", "evidence"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	// An update is appended, never put in place of the note: it carries
	// only what is new.
	if strings.Contains(p, "full new text") || !strings.Contains(p, `propose action "update" with target set to that note's path and body set to only the new fact or facts to add to that note, not the note's full text.`) {
		t.Error("an update carries only the new facts")
	}
}

func TestParse(t *testing.T) {
	ok := `{"candidates":[{"action":"new","slug":"x","type":"feedback","topic":"t","folder":"","description":"d","body":"b","why":"w","how":"h","confidence":"high","evidence":"e"}]}`
	for _, in := range []string{ok, "```json\n" + ok + "\n```"} {
		ps, err := Parse([]byte(in))
		if err != nil || len(ps) != 1 || ps[0].Slug != "x" {
			t.Fatalf("Parse(%q) = %v, %v", in, ps, err)
		}
	}
	if ps, err := Parse([]byte(`{"candidates":[]}`)); err != nil || len(ps) != 0 {
		t.Fatal("an empty list is a valid answer")
	}
	for _, bad := range []string{"", "Sure! Here are some notes.", `{"notes":[]}`, `{"candidates":[{"action":"delete"}]}`} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("Parse(%q) must fail", bad)
		}
	}
}

func TestCheck(t *testing.T) {
	v := vault(t)
	d := Digest{Text: "USER: No, don't touch the test. It's a CI race, just rerun the job."}
	c := Context{Folder: "projects/repo-x", Related: v.Notes}
	ps := []Proposal{
		{Action: "new", Slug: "rerun-ci", Type: "feedback", Folder: "projects/repo-x", Description: "rerun CI on flaky races", Body: "b",
			Confidence: "high", Evidence: "It's a CI race,  just rerun the job."}, // whitespace differs: still found
		{Action: "new", Slug: "made-up", Type: "user", Description: "invented", Body: "b", Confidence: "high", Evidence: "never said this"},
		{Action: "new", Slug: "dup", Type: "project", Description: "internal/hive TestCancel TempDir cleanup race on CI; rerun the failed job", Body: "nb",
			Confidence: "medium", Evidence: "rerun the job"},
		{Action: "update", Slug: "flaky", Type: "project", Target: "elsewhere.md", Description: "x", Body: "b", Confidence: "high", Evidence: "rerun the job"},
		{Action: "new", Slug: "bad-folder", Type: "user", Folder: "../etc", Description: "y", Body: "b", Confidence: "low", Evidence: "rerun the job"},
		{Action: "new", Slug: "../x", Type: "user", Description: "d", Body: "b", Confidence: "high", Evidence: "rerun the job"},
		{Action: "new", Slug: "", Type: "user", Description: "d", Body: "b", Confidence: "high", Evidence: "rerun the job"},
		{Action: "new", Slug: "t", Type: "bogus", Description: "d", Body: "b", Confidence: "high", Evidence: "rerun the job"},
		{Action: "new", Slug: "c", Type: "user", Description: "d", Body: "b", Confidence: "certain", Evidence: "rerun the job"},
		{Action: "new", Slug: "eb", Type: "user", Description: "d", Body: " ", Confidence: "high", Evidence: "rerun the job"},
		{Action: "new", Slug: "also", Type: "user", Description: "d2", Body: "b", Confidence: "high", Evidence: "rerun the job", AlsoFor: "claudemd"},
		{Action: "update", Slug: "up", Type: "project", Target: "../flaky.md", Description: "d", Body: "b", Confidence: "high", Evidence: "rerun the job"},
		{Action: "new", Slug: "af", Type: "user", Description: "d3", Body: "b", Confidence: "high", Evidence: "rerun the job", AlsoFor: "elsewhere", AlsoLine: "x"},
		{Action: "new", Slug: "bad-topic", Type: "user", Topic: "ci\nname: other", Description: "d", Body: "b", Confidence: "high", Evidence: "rerun the job"},
	}
	keep, why := Check(ps, d, c, v, "claude", "s1", time.Now())
	want := map[string]int{"evidence": 1, "update-target": 2, "slug": 2, "type": 1, "confidence": 1, "empty": 1, "also-for": 1}
	if !maps.Equal(why, want) {
		t.Fatalf("drop reasons = %v, want %v", why, want)
	}
	if dropped := total(why); dropped != 9 {
		t.Fatalf("dropped = %d", dropped)
	}
	got := map[string]*Candidate{}
	for _, k := range keep {
		got[k.Slug] = k
	}
	if got["rerun-ci"] == nil || got["rerun-ci"].State != "pending" || got["rerun-ci"].ID == "" {
		t.Fatal("a sound candidate is kept as pending")
	}
	if dup := got["dup"]; dup == nil || dup.Action != "update" || dup.Target != "flaky.md" || dup.BaseHash == "" || !dup.Converted {
		t.Fatalf("a near-duplicate becomes an update of its note, marked converted: %+v", dup)
	}
	if rc := got["rerun-ci"]; rc.Converted {
		t.Fatal("a new note is not converted")
	}
	if a := got["also"]; a == nil || a.AlsoFor != "" || a.AlsoLine != "" {
		t.Fatalf("AlsoFor without AlsoLine is cleared: %+v", a)
	}
	if bt := got["bad-topic"]; bt == nil || bt.Topic != "ci-name-other" {
		t.Fatalf("a topic that is not a slug is made one: %+v", bt)
	}
	if bf := got["bad-folder"]; bf == nil || bf.Folder != "" {
		t.Fatal("an unknown folder falls back to the vault root")
	}
}

// A topic written as a phrase is made a slug, never the reason a proposal
// is thrown out (the model wrote phrases; nearly all were dropped).
func TestTopicIsNormalised(t *testing.T) {
	for in, want := range map[string]string{
		"Redis 7.2 container gotchas":                "redis-7-2-container-gotchas",
		"Search index hub":                           "search-index-hub",
		"Vite dev server IPv6-only":                  "vite-dev-server-ipv6-only",
		"Rejects perpetual animations that cost CPU": "rejects-perpetual-animations-that-cost",
		"North/South ÆØÅ":                            "north-south",
		"ÆØÅ":                                        "",
		"":                                           "",
		"kubernetes":                                 "kubernetes",
		"ci\nname: other":                            "ci-name-other",
		strings.Repeat("x", 60):                      strings.Repeat("x", 40),
	} {
		if got := topicSlug(in); got != want {
			t.Errorf("topicSlug(%q) = %q, want %q", in, got, want)
		}
	}
	v := vault(t)
	d := Digest{Text: "USER: Redis needs the socket mounted."}
	ps := []Proposal{
		{Action: "new", Slug: "redis-socket", Type: "reference", Topic: "Redis 7.2 container gotchas", Description: "redis socket", Body: "b", Confidence: "high", Evidence: "Redis needs the socket"},
		{Action: "new", Slug: "redis-other", Type: "reference", Topic: "ÆØÅ", Description: "redis other", Body: "b", Confidence: "high", Evidence: "Redis needs the socket"},
	}
	keep, _ := Check(ps, d, Context{Related: v.Notes}, v, "claude", "s1", time.Now())
	if len(keep) != 2 || keep[0].Topic != "redis-7-2-container-gotchas" || keep[1].Topic != "" {
		t.Fatalf("a phrase topic is normalised, not dropped: %+v", keep)
	}
}

// The model is told what a topic looks like; the schema does not hold it
// to it.
func TestTopicShapeIsAskedFor(t *testing.T) {
	p := Prompt(Digest{Day: time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)}, Context{})
	if !strings.Contains(p, `- Topic is one to three lowercase words joined by hyphens naming the subject area, e.g. "kubernetes", "hivemind", "postgres".`) {
		t.Error("the prompt does not say what a topic looks like")
	}
	var s struct {
		Properties struct {
			Candidates struct {
				Items struct {
					Properties map[string]struct {
						Pattern string `json:"pattern"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"candidates"`
		} `json:"properties"`
	}
	if err := json.Unmarshal([]byte(Schema), &s); err != nil {
		t.Fatal(err)
	}
	// No pattern for topic: a miss would fail the run, and Check repairs it.
	if got := s.Properties.Candidates.Items.Properties["topic"].Pattern; got != "" {
		t.Errorf("topic pattern = %q, want none", got)
	}
	if got := s.Properties.Candidates.Items.Properties["slug"].Pattern; got != slugPattern {
		t.Errorf("slug pattern = %q, want %q", got, slugPattern)
	}
}

// A session in a catch-all folder (the vault root, ~/repo) is offered the
// vault's project folders, and may put a fact in the one it is about.
func TestPromptOffersProjectFoldersToACatchAllSession(t *testing.T) {
	c := Context{Folder: "", Choices: []Choice{{Folder: "projects/hivemind", Project: "~/repo/hivemind", Hint: "- [a](a.md) — Hivemind"}, {Folder: "projects/orderbot", Project: "~/repo/orderbot", Hint: "- [b](b.md) — Orderbot"}}}
	p := Prompt(Digest{Day: time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)}, c)
	for _, want := range []string{`"projects/hivemind" (~/repo/hivemind): - [a](a.md) — Hivemind`, `"projects/orderbot" (~/repo/orderbot): - [b](b.md) — Orderbot`, "or one of the project folders listed below"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	if strings.Contains(Prompt(Digest{}, Context{Folder: "projects/x"}), "## Project folders to choose from") {
		t.Error("a session in a project folder is offered no others")
	}
}

func TestCheckAcceptsOnlyTheOfferedFolders(t *testing.T) {
	v := vault(t)
	d := Digest{Text: "USER: rerun the job"}
	ps := func(folder string) []Proposal {
		return []Proposal{{Action: "new", Slug: "s-" + topicSlug(folder), Type: "user", Folder: folder, Description: "d " + folder, Body: "b", Confidence: "high", Evidence: "rerun the job"}}
	}
	catch := Context{Folder: "projects/repo", Related: v.Notes, Choices: []Choice{{Folder: "projects/hivemind"}}}
	for folder, want := range map[string]string{"projects/hivemind": "projects/hivemind", "projects/repo": "projects/repo", "projects/other": "", "": "", "../etc": ""} {
		keep, _ := Check(ps(folder), d, catch, v, "claude", "s1", time.Now())
		if len(keep) != 1 || keep[0].Folder != want {
			t.Errorf("catch-all, folder %q: kept %+v, want folder %q", folder, keep, want)
		}
	}
	// No choices: only the session's own folder, as before.
	own := Context{Folder: "projects/repo-x", Related: v.Notes}
	if keep, _ := Check(ps("projects/hivemind"), d, own, v, "claude", "s1", time.Now()); len(keep) != 1 || keep[0].Folder != "" {
		t.Errorf("a folder not offered falls back to the root: %+v", keep)
	}
}
