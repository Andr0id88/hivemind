package team

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func historyFixture(t *testing.T) (Launcher, Team) {
	t.Helper()
	l := Launcher{Data: t.TempDir()}
	dir := filepath.Join(l.Data, "teams", "team-test")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	team := Team{ID: "team-test", Dir: l.Data, Goal: "Review a change", Created: time.Now(), Handoffs: dir, Members: request(l.Data).Members}
	if err := team.save(); err != nil {
		t.Fatal(err)
	}
	return l, team
}
func TestHistorySurvivesRestartAndUpdatedReportsReenterReview(t *testing.T) {
	l, team := historyFixture(t)
	path := filepath.Join(team.Handoffs, "quality.md")
	if err := os.WriteFile(path, []byte("First findings"), 0600); err != nil {
		t.Fatal(err)
	}
	_, hash, err := l.Report(team.ID, "quality.md")
	if err != nil {
		t.Fatal(err)
	}
	if err = l.MarkReviewed(team.ID, "quality.md", hash); err != nil {
		t.Fatal(err)
	}
	reopened := Launcher{Data: l.Data}
	h, err := reopened.History()
	if err != nil || len(h.Teams) != 1 {
		t.Fatalf("history: %+v %v", h, err)
	}
	find := func(h HistoryList) Report {
		for _, r := range h.Teams[0].Reports {
			if r.Name == "quality.md" {
				return r
			}
		}
		t.Fatal("report absent")
		return Report{}
	}
	if !find(h).Reviewed {
		t.Fatal("read state not durable")
	}
	if err = os.WriteFile(path, []byte("Updated findings"), 0600); err != nil {
		t.Fatal(err)
	}
	h, err = reopened.History()
	if err != nil || find(h).Reviewed {
		t.Fatal("changed report was still marked read", err)
	}
	if err = reopened.MarkReviewed(team.ID, "quality.md", hash); err == nil {
		t.Fatal("acknowledged unseen bytes")
	}
}
func TestReportsAreBoundedAndConfinedToTeamDirectory(t *testing.T) {
	l, team := historyFixture(t)
	outside := filepath.Join(l.Data, "outside.md")
	os.WriteFile(outside, []byte("private"), 0600)
	if err := os.Symlink(outside, filepath.Join(team.Handoffs, "quality.md")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.Report(team.ID, "quality.md"); err == nil {
		t.Fatal("followed report outside team")
	}
	if _, _, err := l.Report(team.ID, "../outside.md"); err == nil {
		t.Fatal("accepted arbitrary report path")
	}
	if _, err := l.Load("../team-test"); err == nil {
		t.Fatal("accepted traversal team id")
	}
	os.WriteFile(filepath.Join(team.Handoffs, "outcome.md"), []byte(strings.Repeat("x", reportLimit+1)), 0600)
	if _, _, err := l.Report(team.ID, "outcome.md"); err == nil {
		t.Fatal("unbounded report")
	}
	h, err := l.History()
	if err != nil || len(h.Teams) != 1 {
		t.Fatal("unreadable report hid the team", err)
	}
}
func TestPresetsPersistOnlyRolesAndRejectInvalidUpdates(t *testing.T) {
	l, _ := historyFixture(t)
	members := request(l.Data).Members
	members[0].Pane = "%1"
	p, err := l.SavePreset(Preset{Name: "Feature", Members: members})
	if err != nil {
		t.Fatal(err)
	}
	if p.Members[0].Pane != "" {
		t.Fatal("preset retained live pane")
	}
	all, err := (Launcher{Data: l.Data}).Presets()
	if err != nil || len(all) != 1 || all[0].Name != "Feature" {
		t.Fatal("preset missing after restart", err)
	}
	if _, err = l.SavePreset(Preset{Name: "Feature", Members: members}); err == nil {
		t.Fatal("silently replaced name")
	}
	bad := p
	bad.Members = append([]Member(nil), members...)
	bad.Members[1].Role = "lead"
	if _, err = l.SavePreset(bad); err == nil {
		t.Fatal("accepted duplicate lead")
	}
	all, _ = l.Presets()
	if all[0].Members[1].Role != "quality" {
		t.Fatal("failed update damaged preset")
	}
	if err = l.DeletePreset(p.ID); err != nil {
		t.Fatal(err)
	}
	all, _ = l.Presets()
	if len(all) != 0 {
		t.Fatal("delete not saved")
	}
}
