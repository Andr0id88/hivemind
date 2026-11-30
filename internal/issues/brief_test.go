package issues

import (
	"strings"
	"testing"
)

func TestIssueBriefRequiresScopeAcceptanceAndChecks(t *testing.T) {
	issue := Issue{Number: 7, Title: "Fixture change", URL: "https://github.com/fixture/repo/issues/7", Body: "External issue context"}
	complete := Brief{Scope: "Change the fixture parser only", Acceptance: "Empty input returns a clear error", Checks: "Run make test and exercise empty input"}
	for _, b := range []Brief{{}, {Scope: complete.Scope}, {Scope: complete.Scope, Acceptance: complete.Acceptance}, {Scope: complete.Scope, Acceptance: complete.Acceptance, Checks: "  "}} {
		if _, err := ReviewedPrompt(issue, b); err == nil {
			t.Fatal("incomplete brief accepted")
		}
	}
	prompt, err := ReviewedPrompt(issue, complete)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{issue.URL, complete.Scope, complete.Acceptance, complete.Checks, "external task context", "independently run", "Do not merge"} {
		if !strings.Contains(prompt, text) {
			t.Fatalf("brief missing %q", text)
		}
	}
	if _, err := ReviewedPrompt(issue, Brief{Scope: strings.Repeat("a", 16001), Acceptance: "x", Checks: "x"}); err == nil {
		t.Fatal("unbounded brief accepted")
	}
}
