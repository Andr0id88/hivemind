package approvals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

func editFixture(t *testing.T) (*Editor, string) {
	t.Helper()
	home := t.TempDir()
	project := t.TempDir()
	return &Editor{Inspector: Inspector{Homes: agent.Homes{Home: home, Claude: filepath.Join(home, ".claude"), Codex: filepath.Join(home, ".codex"), Copilot: filepath.Join(home, ".copilot")}}, Data: t.TempDir()}, project
}
func TestEditorImmutableReviewStaleGlobalBackupAndRestore(t *testing.T) {
	e, project := editFixture(t)
	view, err := e.Open(project, "claude", "")
	if err != nil {
		t.Fatal(err)
	}
	op := EditOperation{Kind: "add", Pattern: "Bash(npm test)", Decision: "ask"}
	review, err := e.Review(project, "claude", view.Source.Path, view.Source.Revision, op)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(view.Source.Path); !os.IsNotExist(err) {
		t.Fatal("review created policy", err)
	}
	saved, err := e.Apply(review.ID, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(saved.Source.Text, "Bash(npm test)") {
		t.Fatal(saved)
	}
	if _, err = e.Apply(review.ID, false, false); err == nil {
		t.Fatal("replayed preview")
	}
	history, err := e.History(project, "claude", view.Source.Path)
	if err != nil || len(history) != 1 {
		t.Fatal(history, err)
	}
	restore, err := e.ReviewRestore(project, "claude", view.Source.Path, saved.Source.Revision, history[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.Apply(restore.ID, false, false); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(view.Source.Path); !os.IsNotExist(err) {
		t.Fatal("restore did not restore missing state", err)
	}
	global, err := e.Open("global", "claude", "")
	if err != nil {
		t.Fatal(err)
	}
	review, err = e.Review("global", "claude", global.Source.Path, "", op)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.Apply(review.ID, false, false); err == nil {
		t.Fatal("global acknowledgement bypassed")
	}
	if _, err = e.Apply(review.ID, true, false); err != nil {
		t.Fatal(err)
	}
	stale, err := e.Review("global", "claude", global.Source.Path, revision("stale"), op)
	_ = stale
	if err == nil {
		t.Fatal("incorrect revision accepted")
	}
	files, err := os.ReadDir(filepath.Join(e.Data, "approval-backups"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		st, _ := f.Info()
		if st.Mode().Perm()&0077 != 0 {
			t.Fatal("public backup")
		}
	}
}
func TestEditorRejectsStaleLinksUnknownAndUnrelatedTargets(t *testing.T) {
	e, project := editFixture(t)
	view, err := e.Open(project, "claude", "")
	if err != nil {
		t.Fatal(err)
	}
	op := EditOperation{Kind: "add", Pattern: "Bash(npm test)", Decision: "ask"}
	review, err := e.Review(project, "claude", view.Source.Path, "", op)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(view.Source.Path), 0700)
	os.WriteFile(view.Source.Path, []byte(`{"external":true}`), 0600)
	if _, err = e.Apply(review.ID, false, false); err == nil {
		t.Fatal("overwrote appeared source")
	}
	outside := filepath.Join(t.TempDir(), "outside.json")
	os.WriteFile(outside, []byte("{}"), 0600)
	os.Remove(view.Source.Path)
	os.Symlink(outside, view.Source.Path)
	if _, err = e.Open(project, "claude", view.Source.Path); err == nil {
		t.Fatal("editable symlink")
	}
	if _, err = e.Open(project, "claude", outside); err == nil {
		t.Fatal("unrelated target authorized")
	}
	os.Remove(view.Source.Path)
	os.WriteFile(view.Source.Path, []byte(`{"permissions":{"ask":null}}`), 0600)
	if _, err = e.Review(project, "claude", view.Source.Path, revision(`{"permissions":{"ask":null}}`), op); err == nil {
		t.Fatal("malformed list overwritten")
	}
}

func TestEditorRejectsChangedSourceAndDeniedBackupBeforeWriting(t *testing.T) {
	e, project := editFixture(t)
	v, err := e.Open(project, "claude", "")
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(v.Source.Path), 0700)
	os.WriteFile(v.Source.Path, []byte(`{"permissions":{"ask":["Bash(npm test)"]}}`), 0600)
	v, _ = e.Open(project, "claude", "")
	op := EditOperation{Kind: "edit", Locator: "permissions.ask[0]", Pattern: "Bash(npm run build)", Decision: "ask"}
	r, err := e.Review(project, "claude", v.Source.Path, v.Source.Revision, op)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(v.Source.Path, []byte(`{"external":true}`), 0600)
	if _, err = e.Apply(r.ID, false, false); err == nil {
		t.Fatal("overwrote stale existing file")
	}
	b, _ := os.ReadFile(v.Source.Path)
	if string(b) != `{"external":true}` {
		t.Fatal("changed source after stale rejection")
	}
	v, _ = e.Open(project, "claude", "")
	r, err = e.Review(project, "claude", v.Source.Path, v.Source.Revision, EditOperation{Kind: "add", Pattern: "Bash(npm test)", Decision: "ask"})
	if err != nil {
		t.Fatal(err)
	}
	// A non-directory backup target must fail before any policy write.
	e.Data = t.TempDir()
	os.WriteFile(filepath.Join(e.Data, "approval-backups"), []byte("blocked"), 0600)
	if _, err = e.Apply(r.ID, false, false); err == nil {
		t.Fatal("applied without recovery copy")
	}
	b, _ = os.ReadFile(v.Source.Path)
	if string(b) != `{"external":true}` {
		t.Fatal("source changed after backup failure")
	}
}
func TestEditorCopilotAcknowledgementAndObservedProcess(t *testing.T) {
	e, project := editFixture(t)
	v, err := e.Open(project, "copilot", "")
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.Review(project, "copilot", v.Source.Path, "", EditOperation{Kind: "add", Pattern: "npm test", Decision: "allow"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.Apply(r.ID, false, false); err == nil {
		t.Fatal("missing stopped-session acknowledgement")
	}
	e.CopilotRunning = func() bool { return true }
	if _, err = e.Apply(r.ID, false, true); err == nil {
		t.Fatal("applied with observed Copilot process")
	}
	e.CopilotRunning = func() bool { return false }
	if _, err = e.Apply(r.ID, false, true); err != nil {
		t.Fatal(err)
	}
}
func TestEditorManagedAndUnknownRemainReadOnly(t *testing.T) {
	e, project := editFixture(t)
	v, _ := e.Open(project, "claude", "")
	e.Inspector.Managed = []Source{{Path: v.Source.Path}}
	if _, err := e.Open(project, "claude", v.Source.Path); err == nil {
		t.Fatal("managed source editable")
	}
	e.Inspector.Managed = nil
	v, _ = e.Open(project, "codex", "")
	os.MkdirAll(filepath.Dir(v.Source.Path), 0700)
	os.WriteFile(v.Source.Path, []byte("future_rule(command='git')\n"), 0600)
	v, err := e.Open(project, "codex", v.Source.Path)
	if err != nil || v.Editable {
		t.Fatal(v, err)
	}
	if _, err = e.Review(project, "codex", v.Source.Path, v.Source.Revision, EditOperation{Kind: "add", Pattern: `["npm","test"]`, Decision: "allow"}); err == nil {
		t.Fatal("unknown source modified")
	}
}

func TestCopilotRecoveryIsScopedAndPreservesOtherLocations(t *testing.T) {
	e, first := editFixture(t)
	second := t.TempDir()
	v, _ := e.Open(first, "copilot", "")
	review, err := e.Review(first, "copilot", v.Source.Path, "", EditOperation{Kind: "add", Pattern: "npm test", Decision: "allow"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.Apply(review.ID, false, true); err != nil {
		t.Fatal(err)
	}
	firstBackups, err := e.History(first, "copilot", v.Source.Path)
	if err != nil || len(firstBackups) != 1 {
		t.Fatal(firstBackups, err)
	}
	other, err := e.Open(second, "copilot", v.Source.Path)
	if err != nil {
		t.Fatal(err)
	}
	review, err = e.Review(second, "copilot", v.Source.Path, other.Source.Revision, EditOperation{Kind: "add", Pattern: "git status", Decision: "allow"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.Apply(review.ID, false, true); err != nil {
		t.Fatal(err)
	}
	otherBackups, _ := e.History(second, "copilot", v.Source.Path)
	if len(otherBackups) != 1 {
		t.Fatal("mixed project histories", otherBackups)
	}
	other, _ = e.Open(second, "copilot", v.Source.Path)
	if _, err = e.ReviewRestore(second, "copilot", v.Source.Path, other.Source.Revision, firstBackups[0].ID); err == nil {
		t.Fatal("restored another project's backup")
	}
	current, _ := e.Open(first, "copilot", v.Source.Path)
	review, err = e.ReviewRestore(first, "copilot", v.Source.Path, current.Source.Revision, firstBackups[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if review.RemoveFile {
		t.Fatal("would delete shared permission source")
	}
	if _, err = e.Apply(review.ID, false, true); err != nil {
		t.Fatal(err)
	}
	other, _ = e.Open(second, "copilot", v.Source.Path)
	if len(other.Rules) != 1 || other.Rules[0].Pattern != "git status" {
		t.Fatal("changed another location", other)
	}
	current, _ = e.Open(first, "copilot", v.Source.Path)
	if len(current.Rules) != 0 {
		t.Fatal("did not restore missing location", current)
	}
}
func TestEditorRespectsReadOnlyFile(t *testing.T) {
	e, project := editFixture(t)
	v, _ := e.Open(project, "claude", "")
	os.MkdirAll(filepath.Dir(v.Source.Path), 0700)
	if err := os.WriteFile(v.Source.Path, []byte("{}"), 0400); err != nil {
		t.Fatal(err)
	}
	v, _ = e.Open(project, "claude", "")
	r, err := e.Review(project, "claude", v.Source.Path, v.Source.Revision, EditOperation{Kind: "add", Pattern: "Bash(npm test)", Decision: "ask"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.Apply(r.ID, false, false); err == nil {
		t.Fatal("replaced read-only source")
	}
	data, _ := os.ReadFile(v.Source.Path)
	if string(data) != "{}" {
		t.Fatal("read-only source changed")
	}
}
