package search

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)

func idx(texts ...string) *Index {
	var items []Item
	for i, s := range texts {
		// Newest first, as the store returns them.
		items = append(items, Item{Agent: "claude", Session: "s", Text: s, At: t0.Add(-time.Duration(i) * time.Hour)})
	}
	return New(items)
}

func texts(hits []Hit) []string {
	var out []string
	for _, h := range hits {
		out = append(out, h.Item.Text)
	}
	return out
}

func TestFuzzyTerm(t *testing.T) {
	got := texts(idx("fix the flaky test", "deploy to prod", "flaky").Search("flky", 10))
	if len(got) != 2 {
		t.Fatalf("got %q, want the two flaky prompts", got)
	}
	// The tight match beats the one spread across a longer string only when
	// its score is higher; both contain "flaky" contiguously, so recency
	// decides.
	if got[0] != "fix the flaky test" {
		t.Errorf("order %q; want the newer first on equal scores", got)
	}
}

func TestContiguousBeatsScattered(t *testing.T) {
	got := texts(idx("a scattered t e s t word", "run the test").Search("test", 10))
	if len(got) != 2 || got[0] != "run the test" {
		t.Errorf("got %q; want the contiguous match first despite being older", got)
	}
}

func TestAllTermsMustMatch(t *testing.T) {
	got := texts(idx("fix the flaky test", "fix the build").Search("fix test", 10))
	if len(got) != 1 || got[0] != "fix the flaky test" {
		t.Errorf("got %q", got)
	}
}

func TestExactPrefixAndNegation(t *testing.T) {
	ix := idx("kubectl get pods", "get kubeconfig", "kubectl delete pod")
	if got := texts(ix.Search("'get", 10)); len(got) != 2 {
		t.Errorf("'get: %q", got)
	}
	if got := texts(ix.Search("^kubectl", 10)); len(got) != 2 {
		t.Errorf("^kubectl: %q", got)
	}
	if got := texts(ix.Search("kubectl !delete", 10)); len(got) != 1 || got[0] != "kubectl get pods" {
		t.Errorf("kubectl !delete: %q", got)
	}
}

func TestSmartCase(t *testing.T) {
	ix := idx("Deploy Now", "deploy later")
	if got := ix.Search("deploy", 10); len(got) != 2 {
		t.Errorf("lowercase query should ignore case: %d hits", len(got))
	}
	if got := texts(ix.Search("Deploy", 10)); len(got) != 1 || got[0] != "Deploy Now" {
		t.Errorf("uppercase query should match case: %q", got)
	}
}

func TestEmptyQueryIsRecent(t *testing.T) {
	got := texts(idx("newest", "older").Search("", 1))
	if len(got) != 1 || got[0] != "newest" {
		t.Errorf("got %q", got)
	}
}

func TestMatchesTitleAndProject(t *testing.T) {
	ix := New([]Item{{Agent: "codex", Session: "c", Text: "hello", Title: "Parser review", Project: "/home/u/hivemind", At: t0}})
	if len(ix.Search("parser", 10)) != 1 || len(ix.Search("hivemind", 10)) != 1 {
		t.Error("title and project should be searchable")
	}
}

func TestFuzzyMatchMustBeCompact(t *testing.T) {
	// In a paragraph, almost any short word's letters appear in order
	// somewhere; a match spread across the whole text is noise.
	long := "first we look at the logs, then after a while we kick off a new rollout and wait for every pod to become ready"
	if got := idx(long).Search("flaky", 10); len(got) != 0 {
		t.Errorf("scattered letters matched: %q", texts(got))
	}
	// A typo-ish abbreviation still matches.
	if got := idx("the flaky integration test").Search("flky", 10); len(got) != 1 {
		t.Error("compact fuzzy match rejected")
	}
}

func TestCompactMatchAfterAScatteredOne(t *testing.T) {
	if got := idx("fill all kinds of yaml, then fix the flaky one").Search("flaky", 10); len(got) != 1 {
		t.Error("a compact match later in the text was missed")
	}
}
