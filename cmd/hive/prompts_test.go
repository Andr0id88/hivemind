package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPromptsFillAndList(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	dir := filepath.Join(cfg, "hivemind", "prompts")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "review.md"), []byte("---\nname: Review\ntarget: pane\n---\nReview {{area}} against {{base=main}}\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "typo.md"), []byte("---\nname Review\n---\nx"), 0o644)

	var out, errb bytes.Buffer
	if code := run([]string{"prompts", "fill", "review", "--set", "area=auth"}, &out, &errb); code != 0 {
		t.Fatalf("fill: %d %s", code, errb.String())
	}
	if out.String() != "Review auth against main\n" {
		t.Errorf("fill = %q", out.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"prompts", "fill", "review"}, &out, &errb); code == 0 || !strings.Contains(errb.String(), "area") {
		t.Errorf("a blank with no value: %d %q", code, errb.String())
	}
	out.Reset()
	if code := run([]string{"prompts", "list"}, &out, &errb); code != 0 || !strings.Contains(out.String(), "review") || !strings.Contains(out.String(), "broken") {
		t.Errorf("list: %d %q", code, out.String())
	}
}
