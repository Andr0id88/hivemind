package issues

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestDraftHandoffsSurviveConcurrentWritersAndRestart(t *testing.T) {
	data := t.TempDir()
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := OpenDrafts(data).Save(Draft{Repository: Repository{Dir: "/repo", Name: "owner/repo"}, Title: fmt.Sprintf("Draft %d", i), Body: "literal `code`\n$(not a command)"})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	s := OpenDrafts(data)
	all, err := s.List()
	if err != nil || len(all) != 16 {
		t.Fatal(len(all), err)
	}
	for _, d := range all {
		if d.Body != "literal `code`\n$(not a command)" || d.Repository.Name != "owner/repo" {
			t.Fatal(d)
		}
	}
	if _, err := s.Get("../../outside"); err == nil {
		t.Fatal("accepted traversal")
	}
	if err := s.Remove("../outside"); err == nil {
		t.Fatal("removed traversal")
	}
	if err := s.Remove(all[0].ID); err != nil {
		t.Fatal(err)
	}
	all, err = s.List()
	if err != nil || len(all) != 15 {
		t.Fatal(len(all), err)
	}
	if _, err := s.Save(Draft{Title: "", Body: "body"}); err == nil {
		t.Fatal("empty title accepted")
	}
	if _, err := s.Save(Draft{Title: "Title", Body: strings.Repeat("x", 64001)}); err == nil {
		t.Fatal("oversized body accepted")
	}
}
func TestAgentDraftParsing(t *testing.T) {
	for _, output := range []string{`{"title":"A useful issue","body":"## Checks\n- Works"}`, "```json\n{\"title\":\"A useful issue\",\"body\":\"## Checks\\n- Works\"}\n```"} {
		title, body, err := ParseDraft(output)
		if err != nil || title != "A useful issue" || body != "## Checks\n- Works" {
			t.Fatal(title, body, err)
		}
	}
	for _, output := range []string{"Here is your issue", `{"title":"","body":"x"}`, `{"title":"a","body":"b"} {"title":"c"}`, `{"title":3,"body":"x"}`, `null`} {
		if _, _, err := ParseDraft(output); err == nil {
			t.Fatalf("accepted %q", output)
		}
	}
}
