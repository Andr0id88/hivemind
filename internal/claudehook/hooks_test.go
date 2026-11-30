package claudehook

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEnableDisablePreserveOtherHooksAndUserEdits(t *testing.T) {
	root := t.TempDir()
	settings := filepath.Join(root, "settings.json")
	data := filepath.Join(root, "data")
	original := `{"env":{"KEEP":"yes"},"hooks":{"Notification":[{"matcher":"idle_prompt","hooks":[{"type":"command","command":"user-notify"}]}],"Stop":[{"hooks":[{"type":"command","command":"user-stop"}]}]}}`
	if err := os.WriteFile(settings, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Enable(settings, data, "/fixture/hive"); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(settings)
	if err := Enable(settings, data, "/fixture/hive"); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(settings)
	if string(first) != string(second) {
		t.Fatal("enable must be idempotent")
	}
	st, err := Status(settings, data)
	if err != nil || !st.Enabled {
		t.Fatalf("%+v %v", st, err)
	}
	var obj map[string]any
	if err = json.Unmarshal(second, &obj); err != nil {
		t.Fatal(err)
	}
	obj["model"] = "user-added-model"
	edited, _ := json.Marshal(obj)
	os.WriteFile(settings, edited, 0600)
	if err = Disable(settings, data); err != nil {
		t.Fatal(err)
	}
	final, _ := os.ReadFile(settings)
	for _, want := range []string{"user-notify", "user-stop", "KEEP", "user-added-model"} {
		if !strings.Contains(string(final), want) {
			t.Fatalf("lost %s: %s", want, final)
		}
	}
	if strings.Contains(string(final), "hook record") {
		t.Fatalf("owned hooks remain: %s", final)
	}
	st, err = Status(settings, data)
	if err != nil || st.Enabled {
		t.Fatalf("%+v %v", st, err)
	}
}

func TestChangedOwnedHookAndMalformedConfigAreNeverOverwritten(t *testing.T) {
	for _, initial := range []string{`{"hooks":false}`, `null`, `{"hooks":{"Notification":{}}}`} {
		root := t.TempDir()
		p := filepath.Join(root, "settings.json")
		os.WriteFile(p, []byte(initial), 0600)
		if err := Enable(p, filepath.Join(root, "data"), "/fixture/hive"); err == nil {
			t.Fatal("accepted malformed config")
		}
		got, _ := os.ReadFile(p)
		if string(got) != initial {
			t.Fatal("modified malformed config")
		}
	}
	root := t.TempDir()
	p := filepath.Join(root, "settings.json")
	d := filepath.Join(root, "data")
	if err := Enable(p, d, "/fixture/hive"); err != nil {
		t.Fatal(err)
	}
	text, _ := os.ReadFile(p)
	changed := strings.Replace(string(text), "hook record", "hook changed", 1)
	os.WriteFile(p, []byte(changed), 0600)
	if err := Disable(p, d); err == nil {
		t.Fatal("must report changed hook")
	}
	got, _ := os.ReadFile(p)
	if string(got) != changed {
		t.Fatal("changed hooks overwritten")
	}
}

func TestRecordKeepsOnlySessionStateAndClearsOnProgress(t *testing.T) {
	root := t.TempDir()
	now := time.Now().UTC()
	payload := `{"session_id":"session-1","hook_event_name":"Notification","notification_type":"permission_prompt","message":"private command","cwd":"/private/repo","transcript_path":"/private/history"}`
	if err := Record(root, strings.NewReader(payload), now); err != nil {
		t.Fatal(err)
	}
	n, err := Read(root, "session-1")
	if err != nil || n.Kind != "permission_prompt" || !n.At.Equal(now) {
		t.Fatalf("%+v %v", n, err)
	}
	entries, _ := os.ReadDir(filepath.Join(root, "claude-notifications"))
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(root, "claude-notifications", e.Name()))
		if strings.Contains(string(b), "private") {
			t.Fatal("stored private payload")
		}
	}
	if err = Record(root, strings.NewReader(`{"session_id":"session-1","hook_event_name":"PostToolUse","tool_input":{"command":"secret"}}`), now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	n, err = Read(root, "session-1")
	if err != nil || n.Kind != "clear" {
		t.Fatalf("%+v %v", n, err)
	}
	if err = Record(root, strings.NewReader(`{"session_id":"session-1","hook_event_name":"Notification","notification_type":"auth_success"}`), now.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	n, _ = Read(root, "session-1")
	if n.Kind != "clear" {
		t.Fatal("unrelated notification changed state")
	}
	if err = Record(root, strings.NewReader(payload), now); err != nil {
		t.Fatal(err)
	}
	n, _ = Read(root, "session-1")
	if n.Kind != "clear" {
		t.Fatal("delayed older notification replaced later progress")
	}
}
