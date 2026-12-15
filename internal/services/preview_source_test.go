package services

import (
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/preview"
)

func TestSourceReaderKeepsLiteralSnapshot(t *testing.T) {
	for name, content := range map[string]string{
		"notes.txt":   "# **plain** &amp; <img src=x>",
		"trace.log":   "ERROR: <img src=x>",
		"test.JSON":   "{\"count\": 42, \"body\": \"<img src=x>\"}",
		"config.yaml": "# Example\nname: <img src=x>\n",
		"config.yml":  "name: \"<img src=x>\"",
		"config.toml": "port = 42 # <img src=x>",
		"review.diff": "@@ -1 +1 @@\n-old\n+<img src=x>\n",
		"main.go":     "package main\nfunc main() { println(\"<img src=x>\") }",
		"script.py":   "def run():\n    print('<img src=x>')",
		"client.ts":   "const el = '<img src=x>'",
		"demo.rs":     "fn main() { /* <img src=x> */ }",
		"start.sh":    "#!/bin/sh\necho '<img src=x>'",
		"index.html":  "<img src=x>",
	} {
		t.Run(name, func(t *testing.T) {
			source := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(source, []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
			s := &PreviewService{dir: t.TempDir()}
			set, err := preview.PublishSet(s.dir, []string{source}, "", false, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(source); err != nil {
				t.Fatal(err)
			}
			it := set.Items[0]
			if it.Kind != preview.KindDoc || it.Title != name || it.MIME != "text/plain" {
				t.Fatalf("unexpected item: %+v", it)
			}
			got, err := s.Doc(set.ID, 0)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got, "<pre") || strings.Contains(got, "<img") || html.UnescapeString(regexp.MustCompile("<[^>]+>").ReplaceAllString(got, "")) != content {
				t.Fatalf("literal source changed or unsafe markup: %q", got)
			}
			if name != "notes.txt" && !strings.Contains(got, "<span") {
				t.Errorf("missing syntax highlighting: %q", got)
			}
			if excerpt, err := s.Excerpt(set.ID, 0); err != nil || excerpt != strings.Join(strings.Fields(content), " ") {
				t.Fatalf("excerpt %q, %v", excerpt, err)
			}
		})
	}
}

func TestSourceReaderBoundsHighlightingWithoutDroppingText(t *testing.T) {
	source := filepath.Join(t.TempDir(), "many.json")
	content := strings.Repeat("1,", preview.MaxDoc/2)
	if err := os.WriteFile(source, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	s := &PreviewService{dir: t.TempDir()}
	set, err := preview.PublishSet(s.dir, []string{source}, "", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Doc(set.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > 2*preview.MaxDoc || regexp.MustCompile("<[^>]+>").ReplaceAllString(got, "") != content {
		t.Errorf("unbounded markup or incomplete output, got %d bytes", len(got))
	}
}
