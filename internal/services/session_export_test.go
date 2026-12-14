package services

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/store"
)

func TestSessionExportPreviewAndExclusiveSave(t *testing.T) {
	dir := t.TempDir()
	h, err := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "cache.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	transcript := filepath.Join(dir, "session.jsonl")
	raw := `{"type":"session_meta","payload":{"id":"s","cwd":"/repo/private.example.invalid"}}
{"timestamp":"2026-01-01T00:00:00Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Check 192.0.2.5"}]}}
{"timestamp":"2026-01-01T00:00:00Z","type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"c","arguments":"{\"cmd\":\"echo token=secret-command\"}"}}
{"timestamp":"2026-01-01T00:00:01Z","type":"response_item","payload":{"type":"function_call_output","call_id":"c","output":"Process exited with code 0\nFinal output:\nhost=internal-runner token=secret-output"}}
{"timestamp":"2026-01-01T00:00:02Z","type":"response_item","payload":{"type":"message","role":"assistant","channel":"final","content":[{"type":"output_text","text":"token=secret-answer"}]}}
`
	if err = os.WriteFile(transcript, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	events := []agent.Event{agent.Prompt{Agent: "codex", Key: "p", Session: "s", Project: "/repo/private.example.invalid", At: at, Text: "Check 192.0.2.5"}, agent.Answer{Agent: "codex", Key: "a", Session: "s", At: at.Add(time.Second), Text: "token=secret-answer"}, agent.Command{Agent: "codex", Key: "c", Session: "s", At: at, Text: "echo token=secret-command"}, agent.CommandResult{Agent: "codex", Key: "c", Exit: 0}}
	if err = h.Store.Apply(transcript, store.FileState{}, events); err != nil {
		t.Fatal(err)
	}
	svc := NewSessionsService(h)
	p, err := svc.PreviewExport("codex", "s")
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"private.example.invalid", "192.0.2.5", "secret-answer", "secret-command", "internal-runner", "secret-output"} {
		if strings.Contains(p.Markdown, raw) {
			t.Fatalf("leaked %s: %s", raw, p.Markdown)
		}
	}
	if !strings.Contains(p.Markdown, "<details>") || !strings.Contains(p.Markdown, "Exit code: 0") {
		t.Fatal(p.Markdown)
	}
	if _, err = svc.SaveExport("unknown", filepath.Join(dir, "bad.md")); err == nil {
		t.Fatal("unreviewed save")
	}
	if _, err = svc.SaveExport(p.Token, "relative.md"); err == nil {
		t.Fatal("relative path")
	}
	dest := filepath.Join(dir, "export.md")
	if err = os.WriteFile(dest, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.SaveExport(p.Token, dest); err == nil {
		t.Fatal("overwrote file")
	}
	original, _ := os.ReadFile(dest)
	if string(original) != "existing" {
		t.Fatal(string(original))
	}
	// Save remains the exact reviewed snapshot even after the transcript changes.
	if err = os.WriteFile(transcript, []byte("changed after preview"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = h.Store.Apply(transcript, store.FileState{}, []agent.Event{agent.Answer{Agent: "codex", Key: "a", Session: "s", At: at, Text: "changed after preview"}}); err != nil {
		t.Fatal(err)
	}
	dest = filepath.Join(dir, "reviewed.md")
	if _, err = svc.SaveExport(p.Token, dest); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(dest)
	if err != nil || string(saved) != p.Markdown {
		t.Fatal("not exact preview", err)
	}
	fi, _ := os.Stat(dest)
	if fi.Mode().Perm() != 0600 {
		t.Fatal(fi.Mode())
	}
	if _, err = svc.SaveExport(p.Token, filepath.Join(dir, "again.md")); err == nil {
		t.Fatal("consumed preview reused")
	}
	if err = os.Remove(transcript); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.PreviewExport("codex", "s"); err == nil {
		t.Fatal("unreadable source reported successful")
	}
	if _, err = svc.PreviewExport("codex", "missing"); err == nil {
		t.Fatal("unknown session exported")
	}
}

func TestSessionExportUsesFullSourceInsteadOfCache(t *testing.T) {
	dir := t.TempDir()
	h, err := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "cache.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	transcript := filepath.Join(dir, "session.jsonl")
	text := strings.Repeat("full source text ", 1000) + "UNTRUNCATED-END token=source-secret"
	row := map[string]any{"type": "user.message", "id": "p", "timestamp": "2026-01-01T00:00:00Z", "data": map[string]any{"content": text}}
	raw, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	if err = os.WriteFile(transcript, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err = h.Store.Apply(transcript, store.FileState{}, []agent.Event{agent.Prompt{Agent: "copilot", Key: "p", Session: "s", At: time.Now(), Text: "stale cached excerpt"}}); err != nil {
		t.Fatal(err)
	}
	svc := NewSessionsService(h)
	preview, err := svc.PreviewExport("copilot", "s")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(preview.Markdown, "UNTRUNCATED-END") || strings.Contains(preview.Markdown, "stale cached excerpt") || strings.Contains(preview.Markdown, "source-secret") {
		t.Fatal("did not use masked full raw source")
	}
	cached, err := h.Store.SessionPrompts("copilot", "s")
	if err != nil || len(cached) != 1 || cached[0].Text != "stale cached excerpt" {
		t.Fatal("export mutated cache", err)
	}
	previews := len(svc.exports)
	if err = os.WriteFile(transcript, []byte("broken JSON\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.PreviewExport("copilot", "s"); err == nil || len(svc.exports) != previews {
		t.Fatal("malformed source produced a saveable preview")
	}
}

func previewService(t *testing.T) *SessionsService {
	t.Helper()
	dir := t.TempDir()
	h, err := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "cache.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.Close() })
	transcript := filepath.Join(dir, "session.jsonl")
	raw := `{"type":"user.message","id":"p","timestamp":"2026-01-01T00:00:00Z","data":{"content":"Preview fixture"}}` + "\n"
	if err := os.WriteFile(transcript, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	if err := h.Store.Apply(transcript, store.FileState{}, []agent.Event{agent.Prompt{Agent: "copilot", Key: "p", Session: "s", At: time.Now(), Text: "Preview fixture"}}); err != nil {
		t.Fatal(err)
	}
	return NewSessionsService(h)
}

func TestExportKeepsFourNewestPreviews(t *testing.T) {
	svc := previewService(t)
	var previews [5]SessionExportPreview
	for i := range previews {
		p, err := svc.PreviewExport("copilot", "s")
		if err != nil {
			t.Fatal(err)
		}
		previews[i] = p
	}
	dir := t.TempDir()
	for i, p := range previews {
		_, err := svc.SaveExport(p.Token, filepath.Join(dir, p.Token+".md"))
		if (err == nil) != (i > 0) {
			t.Errorf("save preview %d: %v", i, err)
		}
	}
}

func TestConcurrentExportConsumesPreviewOnce(t *testing.T) {
	svc := previewService(t)
	p, err := svc.PreviewExport("copilot", "s")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	start := make(chan struct{})
	saved := make(chan bool, 8)
	for i := range cap(saved) {
		go func() {
			<-start
			_, err := svc.SaveExport(p.Token, filepath.Join(dir, string(rune('a'+i))+".md"))
			saved <- err == nil
		}()
	}
	close(start)
	successes := 0
	for range cap(saved) {
		if <-saved {
			successes++
		}
	}
	files, err := os.ReadDir(dir)
	if err != nil || successes != 1 || len(files) != 1 {
		t.Fatalf("one preview produced %d successes and %d files: %v", successes, len(files), err)
	}
}
