package approvals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvaluatorPassesArgumentsWithoutExecutingThem(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "codex")
	marker := filepath.Join(dir, "sample-must-not-run")
	// A fake evaluator validates the invocation and isolation, not permission semantics.
	script := `#!/bin/sh
[ "$1" = execpolicy ] && [ "$2" = check ] && [ "$3" = --pretty ] && [ "$4" = --rules ] && [ "$6" = -- ] || exit 8
[ -z "$OPENAI_API_KEY" ] && [ -z "$SSH_AUTH_SOCK" ] && [ "$PWD" = "$HOME" ] || exit 9
[ -f "$5" ] || exit 10
printf '{"decision":"prompt","matchedRules":[]}'
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENAI_API_KEY", "fixture-secret")
	t.Setenv("SSH_AUTH_SOCK", "fixture-socket")
	r, err := evaluateCodex(`prefix_rule(pattern=["sh"], decision="prompt")`, []string{"sh", "-c", "touch " + marker}, bin)
	if err != nil || !strings.Contains(r.Output, `"prompt"`) {
		t.Fatal(r, err)
	}
	if _, err = os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("sample command executed", err)
	}
}
func TestEvaluatorFailureAndArgumentBounds(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "codex")
	os.WriteFile(bin, []byte("#!/bin/sh\nprintf not-json\n"), 0700)
	if _, err := evaluateCodex("", []string{"git", "status"}, bin); err == nil {
		t.Fatal("accepted unknown response")
	}
	for _, args := range [][]string{nil, {""}, {"git", strings.Repeat("x", 16385)}, {"git", "bad\x00arg"}} {
		if _, err := evaluateCodex("", args, bin); err == nil {
			t.Fatal("accepted invalid arguments")
		}
	}
}
func TestCodexPatternCannotInjectAnotherRule(t *testing.T) {
	for _, pattern := range []string{`["git"], decision="forbidden")` + "\nprefix_rule(pattern=[\"sh\"]", `["git"] # trailing`} {
		_, err := editText("codex", "", "", EditOperation{Kind: "add", Pattern: pattern, Decision: "ask"})
		if err == nil {
			t.Fatal("accepted injected pattern", pattern)
		}
	}
}
