package approvals

import (
	"strings"
	"testing"
)

func TestEditClaudePreservesUnknownContentAndRejectsAmbiguity(t *testing.T) {
	original := `{"future": {"spacing" : [1, 2]}, "permissions":{"allow":["Read(./docs/**)","Bash(npm test)"],"deny":["Bash(git push *)"],"future":{"exact" : true}}}`
	out, err := editText("claude", original, "", EditOperation{Kind: "edit", Locator: "permissions.allow[1]", Pattern: "Bash(npm run build)", Decision: "ask"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"future": {"spacing" : [1, 2]}`, `"future":{"exact" : true}`, `"Read(./docs/**)"`, `"Bash(git push *)"`, `"ask":["Bash(npm run build)"]`} {
		if !strings.Contains(out, want) {
			t.Fatal(want, out)
		}
	}
	for _, bad := range []string{`{"permissions":{"allow":[],"allow":[]}}`, `{// comment\n"permissions":{}}`, `{"permissions":{"allow":null}}`} {
		if _, err = editText("claude", bad, "", EditOperation{Kind: "add", Pattern: "Bash(npm test)", Decision: "ask"}); err == nil {
			t.Fatal("ambiguous source edited", bad)
		}
	}
}
func TestEditCodexPreservesCommentsAndExamples(t *testing.T) {
	original := "# Keep rationale\nprefix_rule(\n pattern = [\"git\", \"status\"], # prefix comment\n decision = \"allow\",\n justification = \"Review local state\",\n match = [\"git status --short\"],\n) # trailing\n"
	out, err := editText("codex", original, "", EditOperation{Kind: "edit", Locator: "line 2", Pattern: `["git", "status"]`, Decision: "ask"})
	if err != nil {
		t.Fatal(err)
	}
	if out != strings.Replace(original, `decision = "allow"`, `decision = "prompt"`, 1) {
		t.Fatal(out)
	}
	out, err = editText("codex", original, "", EditOperation{Kind: "remove", Locator: "line 2"})
	if err != nil {
		t.Fatal(err)
	}
	source := Source{Text: out}
	if err = parseCodex(&source); err != nil || len(source.Rules) != 0 || !strings.Contains(out, "# prefix comment") {
		t.Fatal(out, err)
	}
	if _, err = editText("codex", `value = ["git"]`+"\nprefix_rule(pattern=value)", "", EditOperation{Kind: "add", Pattern: `["npm","test"]`, Decision: "allow"}); err == nil {
		t.Fatal("expression source edited")
	}
}
func TestEditCopilotIsLiteralAllowOnlyAndPreservesOtherLocations(t *testing.T) {
	original := `{"locations":{"/fixture/project":{"tool_approvals":[{"kind":"write"},{"kind":"commands","commandIdentifiers":["git status"]}],"allowed_directories":["/fixture/data"]},"/fixture/other":{"unknown" : true}},"future":1}`
	out, err := editText("copilot", original, "/fixture/project", EditOperation{Kind: "add", Pattern: "npm test", Decision: "allow"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`{"kind":"write"}`, `"/fixture/other":{"unknown" : true}`, `"allowed_directories":["/fixture/data"]`, `"git status"`, `"npm test"`} {
		if !strings.Contains(out, want) {
			t.Fatal(out)
		}
	}
	if _, err = editText("copilot", original, "/fixture/project", EditOperation{Kind: "add", Pattern: "git:*", Decision: "deny"}); err == nil {
		t.Fatal("invented saved deny")
	}
}
func TestEditCodexImplicitDecisionWithTrailingComment(t *testing.T) {
	original := "prefix_rule(\n pattern = [\"git\", \"status\"], # keep rationale\n)\n"
	out, err := editText("codex", original, "", EditOperation{Kind: "edit", Locator: "line 1", Pattern: `["git", "status"]`, Decision: "ask"})
	if err != nil {
		t.Fatal(err)
	}
	parsed := Source{Text: out}
	if err = parseCodex(&parsed); err != nil || len(parsed.Rules) != 1 || parsed.Rules[0].Decision != "ask" {
		t.Fatal(out, err)
	}
	if !strings.Contains(out, "# keep rationale\n") {
		t.Fatal("lost comment", out)
	}
}
func TestEditCopilotLocationWithPercent(t *testing.T) {
	original := `{"locations":{"/fixture/project%one":{"tool_approvals":[{"kind":"commands","commandIdentifiers":["npm test"]}]}}}`
	op := EditOperation{Kind: "edit", Locator: `locations["/fixture/project%one"].tool_approvals[0].commandIdentifiers[0]`, Pattern: "git status", Decision: "allow"}
	out, err := editText("copilot", original, "/fixture/project%one", op)
	if err != nil || !strings.Contains(out, "git status") {
		t.Fatal(out, err)
	}
	op.Kind = "remove"
	out, err = editText("copilot", out, "/fixture/project%one", op)
	if err != nil || strings.Contains(out, "git status") {
		t.Fatal(out, err)
	}
}
