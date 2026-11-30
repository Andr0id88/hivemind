package claudehook

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestEnableFailureCanBeRetriedWithoutChangingUserSettings(t *testing.T) {
	root := t.TempDir()
	settings := filepath.Join(root, "settings.json")
	data := filepath.Join(root, "data")
	original := []byte(`{"env":{"KEEP":"yes"}}`)
	os.WriteFile(settings, original, 0600)
	os.Mkdir(data, 0700)
	blocker := filepath.Join(data, "instructions-backups")
	os.WriteFile(blocker, []byte("fixture backup obstruction"), 0600)
	if err := Enable(settings, data, "/fixture/hive"); err == nil {
		t.Fatal("expected backup failure")
	}
	got, _ := os.ReadFile(settings)
	if string(got) != string(original) {
		t.Fatal("failed install changed settings")
	}
	os.Remove(blocker)
	if err := Enable(settings, data, "/fixture/hive"); err != nil {
		t.Fatalf("could not retry unchanged failed installation: %v", err)
	}
	if st, err := Status(settings, data); err != nil || !st.Enabled {
		t.Fatalf("%+v %v", st, err)
	}
	if err := Disable(settings, data); err != nil {
		t.Fatal(err)
	}
}
func TestDuplicateAndMissingOwnedEventsAreNotACompleteInstallation(t *testing.T) {
	root := t.TempDir()
	settings := filepath.Join(root, "settings.json")
	data := filepath.Join(root, "data")
	if err := Enable(settings, data, "/fixture/hive"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(settings)
	var obj map[string]any
	json.Unmarshal(b, &obj)
	hooks := obj["hooks"].(map[string]any)
	list := hooks["Notification"].([]any)
	hooks["Notification"] = append(list, list[0])
	delete(hooks, "PostToolUse")
	b, _ = json.Marshal(obj)
	os.WriteFile(settings, b, 0600)
	if st, err := Status(settings, data); err != nil || st.Enabled {
		t.Fatalf("duplicate masks missing event: %+v %v", st, err)
	}
	if err := Disable(settings, data); err == nil {
		t.Fatal("removed altered owned event set")
	}
}

func TestInterruptedOperationsReconcileOnlyExactBeforeOrAfterRevision(t *testing.T) {
	root := t.TempDir()
	settings := filepath.Join(root, "settings.json")
	data := filepath.Join(root, "data")
	os.WriteFile(settings, []byte(`{"env":{"KEEP":"yes"}}`), 0600)
	before, _, _, _ := config(settings)
	if err := Enable(settings, data, "/fixture/hive"); err != nil {
		t.Fatal(err)
	}
	installed, _, _, _ := config(settings)
	active, _ := loadState(data)
	// Simulate process exit after settings were written but before final state.
	pending := active
	pending.Pending = "enable"
	pending.Before = before.Revision
	pending.After = installed.Revision
	if err := saveState(data, pending); err != nil {
		t.Fatal(err)
	}
	if err := Enable(settings, data, "/fixture/hive"); err != nil {
		t.Fatal("could not finish journaled install", err)
	}
	if st, _ := loadState(data); st.Pending != "" || !st.Enabled {
		t.Fatalf("journal not finalized: %+v", st)
	}
	if err := Disable(settings, data); err != nil {
		t.Fatal(err)
	}
	removed, _, _, _ := config(settings)
	pending = active
	pending.Pending = "disable"
	pending.Before = installed.Revision
	pending.After = removed.Revision
	saveState(data, pending)
	if err := Disable(settings, data); err != nil {
		t.Fatal("could not finish journaled removal", err)
	}
	if st, _ := loadState(data); st.Enabled || st.Pending != "" {
		t.Fatalf("removal journal not finalized: %+v", st)
	}
	// A later user edit is not either transaction endpoint and must stay untouched.
	saveState(data, pending)
	edited := removed.Text + " \n"
	os.WriteFile(settings, []byte(edited), 0600)
	if err := Disable(settings, data); err == nil {
		t.Fatal("accepted changed interrupted state")
	}
	got, _ := os.ReadFile(settings)
	if string(got) != edited {
		t.Fatal("overwrote later edit")
	}
}

func TestDisableFailureCanBeRetriedAndRetargetedLinksAreRejected(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "settings-target.json")
	settings := filepath.Join(root, "settings.json")
	data := filepath.Join(root, "data")
	os.WriteFile(target, []byte(`{}`), 0600)
	os.Symlink(target, settings)
	if err := Enable(settings, data, "/fixture/hive"); err != nil {
		t.Fatal(err)
	}
	installed, _ := os.ReadFile(target)
	backups := filepath.Join(data, "instructions-backups")
	os.RemoveAll(backups)
	os.WriteFile(backups, []byte("fixture obstruction"), 0600)
	if err := Disable(settings, data); err == nil {
		t.Fatal("expected backup failure")
	}
	got, _ := os.ReadFile(target)
	if string(got) != string(installed) {
		t.Fatal("failed removal changed settings")
	}
	os.Remove(backups)
	other := filepath.Join(root, "other-settings.json")
	os.WriteFile(other, installed, 0600)
	os.Remove(settings)
	os.Symlink(other, settings)
	if err := Disable(settings, data); err == nil {
		t.Fatal("followed retargeted settings link")
	}
	os.Remove(settings)
	os.Symlink(target, settings)
	if err := Disable(settings, data); err != nil {
		t.Fatal("could not retry original unchanged target", err)
	}
	otherData, _ := os.ReadFile(other)
	if string(otherData) != string(installed) {
		t.Fatal("retargeted file was modified")
	}
}

func TestNewClaudeSettingsArePrivateWhileExistingModesArePreserved(t *testing.T) {
	root := t.TempDir()
	settings := filepath.Join(root, "claude", "settings.json")
	data := filepath.Join(root, "data")
	if err := Enable(settings, data, "/fixture/hive"); err != nil {
		t.Fatal(err)
	}
	file, _ := os.Stat(settings)
	dir, _ := os.Stat(filepath.Dir(settings))
	if file.Mode().Perm() != 0600 || dir.Mode().Perm() != 0700 {
		t.Fatalf("new settings modes %o/%o", file.Mode().Perm(), dir.Mode().Perm())
	}
	os.Chmod(settings, 0640)
	if err := Disable(settings, data); err != nil {
		t.Fatal(err)
	}
	file, _ = os.Stat(settings)
	if file.Mode().Perm() != 0640 {
		t.Fatal("changed existing mode")
	}
}
