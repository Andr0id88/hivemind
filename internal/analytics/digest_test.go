package analytics

import (
	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/store"
	"github.com/Andr0id88/hivemind/internal/tasks"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDigestCalendarRangeHandlesDSTAndWeek(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Oslo")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 30, 10, 0, 0, 0, loc)
	r, err := DigestPeriod("", false, now)
	if err != nil || r.From.Format("2006-01-02") != "2026-03-29" || r.To.Sub(r.From) != 23*time.Hour {
		t.Fatalf("%+v %v", r, err)
	}
	w, _ := DigestPeriod("", true, now)
	if w.From.Format("2006-01-02") != "2026-03-23" || w.Days != 7 {
		t.Fatalf("%+v", w)
	}
	for _, day := range []string{"2026-02-30", "tomorrow", "2026-04-01"} {
		if _, e := DigestPeriod(day, false, now); e == nil {
			t.Fatalf("accepted %s", day)
		}
	}
}
func TestDigestCountsMetadataWithoutLeakingBodies(t *testing.T) {
	st, e := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	now := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	r, _ := DigestPeriod("", false, now)
	at := r.From.Add(time.Hour)
	events := []agent.Event{
		agent.Prompt{Agent: "claude", Key: "first", Session: "old", Project: "/work/app", At: r.From.Add(-time.Hour), Text: "PRIVATE initial prompt"},
		agent.Prompt{Agent: "claude", Key: "correction", Session: "old", Project: "/work/app", At: at, Text: "No, do not use the PRIVATE_CORRECTION_BODY ever again"},
		agent.Prompt{Agent: "codex", Key: "only", Session: "prompt-only", Project: "/work/app", At: at, Text: "PRIVATE_PROMPT_BODY"},
		agent.Usage{Agent: "claude", Key: "u", Session: "old", Project: "/work/app", At: at, Model: "claude-haiku-4-5", Input: 1000000, Output: 200, CacheRead: 100},
		agent.Usage{Agent: "codex", Key: "v", Session: "prompt-only", Project: "/work/app", At: at, Model: "claude-haiku-4-5", Input: 500},
		agent.Usage{Agent: "claude", Key: "end", Session: "tomorrow", Project: "/work/app", At: r.To, Input: 99999999},
		agent.FileWrite{Agent: "claude", Key: "w1", Session: "old", Path: "/work/app/main.go", At: at, Tool: "Edit"},
		agent.FileWrite{Agent: "claude", Key: "w2", Session: "old", Path: "/work/app/main.go", At: at.Add(time.Minute), Tool: "Edit"},
		agent.FileWrite{Agent: "claude", Key: "w3", Session: "old", Path: "/work/worktree/main.go", At: at, Tool: "Edit"},
	}
	if e = st.Apply("fixture", store.FileState{}, events); e != nil {
		t.Fatal(e)
	}
	ts := []tasks.Task{{Title: "Fix cache", Prompt: "PRIVATE_TASK_PROMPT", Agent: "claude", Repo: "/work/app", Worktree: "/work/worktree", Created: at, State: tasks.Merged, Ended: at.Add(time.Hour)}}
	d, e := BuildDigest(st, ts, r, "")
	if e != nil {
		t.Fatal(e)
	}
	if len(d.Groups) != 2 || len(d.Tasks) != 2 || len(d.Files) != 1 || d.Files[0].Writes != 3 || d.Files[0].Path != "main.go" {
		t.Fatalf("%+v", d)
	}
	if d.Groups[0].Sessions != 1 || d.Groups[0].Corrections != 1 || d.Groups[1].Cost != 0 || d.Groups[1].UnpricedCalls != 1 {
		t.Fatalf("%+v", d.Groups)
	}
	md := DigestMarkdown(d)
	for _, secret := range []string{"PRIVATE", "99999999", "/work/"} {
		if strings.Contains(md, secret) {
			t.Fatalf("leaked %q: %s", secret, md)
		}
	}
	for _, wanted := range []string{"Fix cache", "1 started · 1 merged", "main.go", "Not priced", "Codex", "2026-11-02"} {
		if !strings.Contains(md, wanted) {
			t.Fatalf("missing %q: %s", wanted, md)
		}
	}
	scoped, e := BuildDigest(st, ts, r, "/work/app-sibling")
	if e != nil || len(scoped.Groups) != 0 || len(scoped.Tasks) != 0 || len(scoped.Files) != 0 {
		t.Fatalf("sibling scope %+v %v", scoped, e)
	}
	st.Close()
	if _, e = BuildDigest(st, nil, r, ""); e == nil {
		t.Fatal("failed cache read accepted as empty")
	}
}

func TestDigestOpencodeCountsTokensWithoutCost(t *testing.T) {
	st, e := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	r, _ := DigestPeriod("", false, time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC))
	ev := agent.Usage{Agent: "opencode", Key: "u", Session: "s", Project: "/work/app", At: r.From.Add(time.Hour), Model: "claude-haiku-4-5", Input: 700, Output: 30}
	if e = st.Apply("fixture", store.FileState{}, []agent.Event{ev}); e != nil {
		t.Fatal(e)
	}
	d, e := BuildDigest(st, nil, r, "")
	if e != nil {
		t.Fatal(e)
	}
	if len(d.Groups) != 1 || d.Groups[0].Tokens != 730 || d.Groups[0].Cost != 0 || d.Groups[0].UnpricedCalls != 0 || d.Groups[0].PricedCalls != 0 {
		t.Fatalf("%+v", d.Groups)
	}
}
