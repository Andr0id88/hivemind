package pairs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPairsAreKeptAndFoundByThePartnersPane(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pairs.json")
	b := Open(path)
	p := Pair{Action: "opinion", From: "claude", Session: "s1", Dir: "/r", Origin: Place{Kind: "pane", ID: "%3"},
		Partner: "codex", PartnerPane: "%7", Started: time.Date(2026, 10, 3, 16, 0, 0, 0, time.UTC)}
	if err := b.Add(p); err != nil {
		t.Fatal(err)
	}
	if got, ok := Open(path).ByPartner("%7"); !ok || got.Session != "s1" || got.Origin.ID != "%3" || !got.Started.Equal(p.Started) {
		t.Errorf("after a restart: %+v, %v", got, ok)
	}
	if _, ok := b.ByPartner("%3"); ok {
		t.Error("the original pane is not a partner")
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("pairs file: %v %v", fi, err)
	}
}

func TestANewPartnerInAReusedPaneReplacesTheOld(t *testing.T) {
	b := Open(filepath.Join(t.TempDir(), "pairs.json"))
	b.Add(Pair{Session: "old", PartnerPane: "%7"})
	b.Add(Pair{Session: "new", PartnerPane: "%7"})
	if got, _ := b.ByPartner("%7"); got.Session != "new" {
		t.Errorf("got %+v", got)
	}
}

func TestPruneDropsPairsWhosePanesAreGone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pairs.json")
	b := Open(path)
	b.Add(Pair{Session: "a", PartnerPane: "%1"})
	b.Add(Pair{Session: "b", PartnerPane: "%2"})
	if err := b.Prune(func(p Pair) bool { return p.PartnerPane == "%2" }); err != nil {
		t.Fatal(err)
	}
	if _, ok := Open(path).ByPartner("%1"); ok {
		t.Error("a gone pair is still there after a restart")
	}
	if _, ok := b.ByPartner("%2"); !ok {
		t.Error("a live pair was dropped")
	}
}

func TestABrokenOrMissingFileIsNoPairs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pairs.json")
	os.WriteFile(path, []byte("{not json"), 0o600)
	if _, ok := Open(path).ByPartner("%1"); ok {
		t.Error("found a pair in a broken file")
	}
	if _, ok := Open(filepath.Join(t.TempDir(), "none.json")).ByPartner("%1"); ok {
		t.Error("found a pair in no file")
	}
}

// The app and the hive handover CLI each open their own Book on one file.
func TestTwoBooksOnOneFileSeeEachOthersPairs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pairs.json")
	a, b := Open(path), Open(path)
	if err := b.Add(Pair{Session: "cli", PartnerPane: "%9"}); err != nil {
		t.Fatal(err)
	}
	if got, ok := a.ByPartner("%9"); !ok || got.Session != "cli" {
		t.Errorf("the app does not see the CLI's pair: %+v %v", got, ok)
	}
	if err := a.Add(Pair{Session: "app", PartnerPane: "%4"}); err != nil {
		t.Fatal(err)
	}
	for pane, want := range map[string]string{"%9": "cli", "%4": "app"} {
		if got, ok := Open(path).ByPartner(pane); !ok || got.Session != want {
			t.Errorf("%s: %+v %v", pane, got, ok)
		}
	}
	if err := b.Add(Pair{Session: "cli2", PartnerPane: "%5"}); err != nil {
		t.Fatal(err)
	}
	if err := a.Prune(func(p Pair) bool { return p.PartnerPane != "%4" }); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.ByPartner("%5"); !ok {
		t.Error("prune dropped a live pair the other book added")
	}
	if _, ok := b.ByPartner("%9"); !ok {
		t.Error("prune dropped a live pair")
	}
	if _, ok := b.ByPartner("%4"); ok {
		t.Error("prune kept a gone pair")
	}
}

func TestAddOnAMissingFileCreatesIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "pairs.json")
	b := Open(path)
	if _, ok := b.ByPartner("%1"); ok {
		t.Error("found a pair in no file")
	}
	if err := b.Add(Pair{Session: "s", PartnerPane: "%1"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := Open(path).ByPartner("%1"); !ok {
		t.Error("pair not written")
	}
	if fi, err := os.Stat(path + ".lock"); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("lock file: %v %v", fi, err)
	}
}

func TestBriefHeadRoundTripsThroughPairFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pairs.json")
	for _, test := range []struct{ prefix, tail string }{
		{strings.Repeat("a", 199), "ø"},
		{strings.Repeat("a", 198), "🐝"},
		{strings.Repeat("ø", 100), "more"},
	} {
		brief := test.prefix + test.tail
		if err := Open(path).Add(Pair{PartnerPane: "%7", Brief: BriefHead(brief)}); err != nil {
			t.Fatal(err)
		}
		got, ok := Open(path).ByPartner("%7")
		if !ok || got.Brief != test.prefix || !got.MatchesBrief(brief) || got.MatchesBrief("different") {
			t.Errorf("saved %d bytes, want %d matching the original prompt", len(got.Brief), len(test.prefix))
		}
	}
}
