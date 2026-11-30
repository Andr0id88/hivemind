package record

import (
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/tasks"
)

var t0 = time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)

func task(agent, prompt string, merged bool, langs ...string) tasks.Task {
	st := tasks.Discarded
	if merged {
		st = tasks.Merged
	}
	lang := ""
	if len(langs) > 0 {
		lang = langs[0]
	}
	return tasks.Task{Agent: agent, Prompt: prompt, Title: prompt, State: st, Langs: langs, Lang: lang, Ended: t0}
}

func TestKind(t *testing.T) {
	for p, want := range map[string]string{
		"fix the flaky login test":            "fix",
		"Bug: crash when the config is empty": "fix",
		"add a --dry-run flag":                "feature",
		"implement the export view":           "feature",
		"review the diff on main":             "review",
		"refactor the store into packages":    "refactor",
		"write tests for the parser":          "test",
		"update the README":                   "docs",
		"hmm":                                 "other",
		"fiks feilen i innloggingen":          "fix",
	} {
		if got := Kind(p); got != want {
			t.Errorf("Kind(%q) = %s, want %s", p, got, want)
		}
	}
}

func TestForAndReset(t *testing.T) {
	var ts []tasks.Task
	for i := 0; i < 8; i++ {
		ts = append(ts, task("codex", "fix the parser", true, "Go"))
	}
	ts = append(ts, task("codex", "fix the parser", false, "Go"))
	ts = append(ts, task("claude", "fix the cache", true, "Go"), task("claude", "fix the cache", false, "Go"), task("claude", "fix x", false, "Go"),
		task("claude", "fix y", true, "Go"), task("claude", "fix z", false, "Go"), task("claude", "fix w", true, "Go"))
	ts = append(ts, tasks.Task{Agent: "codex", Prompt: "fix open", State: tasks.Active})
	r := FromTasks(ts, time.Time{})
	if m, n := r.For("codex", "fix", "Go"); m != 8 || n != 9 {
		t.Errorf("codex = %d of %d", m, n)
	}
	if m, n := r.For("claude", "fix", "Go"); m != 3 || n != 6 {
		t.Errorf("claude = %d of %d", m, n)
	}
	if _, n := r.For("codex", "fix", "Python"); n != 0 {
		t.Error("another language counted")
	}
	if _, n := FromTasks(ts, t0.Add(time.Hour)).For("codex", "fix", "Go"); n != 0 {
		t.Error("a reset record still counts")
	}
	if s := Describe(8, 9, "fix", "Go"); !strings.Contains(s, "8 of 9 Go fix tasks merged") {
		t.Errorf("describe = %q", s)
	}
}

// A discard that changed nothing still counts against the work's language:
// the language is the repository's, recorded when the task started.
func TestADiscardWithNoChangesCounts(t *testing.T) {
	ts := []tasks.Task{
		{Agent: "codex", Prompt: "fix x", State: tasks.Merged, Lang: "Go", Langs: []string{"Go"}, Ended: t0},
		{Agent: "codex", Prompt: "fix y", State: tasks.Discarded, Lang: "Go", Ended: t0},
		{Agent: "codex", Prompt: "fix old", State: tasks.Discarded, Langs: []string{"Go"}, Ended: t0}, // from before Lang
	}
	if m, n := FromTasks(ts, time.Time{}).For("codex", "fix", "Go"); m != 1 || n != 3 {
		t.Errorf("= %d of %d", m, n)
	}
}

func TestRowsAgreeWithFor(t *testing.T) {
	var ts []tasks.Task
	for i := 0; i < 3; i++ {
		ts = append(ts, task("claude", "fix a", true, "Go"), task("claude", "fix b", false, "Python"))
	}
	ts = append(ts, task("claude", "hmm", true, "Go"))
	r := FromTasks(ts, time.Time{})
	var anyRow *Row
	for _, row := range r.Rows() {
		if row.Kind == "other" {
			t.Errorf("an other row: %+v", row)
		}
		if row.Lang == "" && row.Kind == "fix" {
			c := row
			anyRow = &c
		}
		if m, n := r.For(row.Agent, row.Kind, row.Lang); m != row.Merged || n != row.Total {
			t.Errorf("row %+v, For says %d of %d", row, m, n)
		}
	}
	if anyRow == nil || anyRow.Total != 6 || !anyRow.Counted {
		t.Errorf("any-language row = %+v (6 fixes in two languages count)", anyRow)
	}
}
