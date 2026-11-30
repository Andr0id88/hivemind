package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeFzf picks the first line whose shown part (from the 4th tab field
// on, as --with-nth=4.. shows it) contains $FAKE_PICK, or exits 130 as fzf
// does on Esc when that is empty, 1 when nothing matches; it keeps its
// arguments.
func fakeFzf(t *testing.T, d string) string {
	t.Helper()
	bin := filepath.Join(d, "nobin")
	os.MkdirAll(bin, 0o755)
	args := filepath.Join(d, "fzf-args")
	os.WriteFile(filepath.Join(bin, "fzf"), []byte(`#!/bin/sh
printf '%s\n' "$@" > `+args+`
[ -z "$FAKE_PICK" ] && { /usr/bin/cat >/dev/null; exit 130; }
line=$(/usr/bin/awk -F'\t' -v q="$FAKE_PICK" '{ s=""; for (i=4;i<=NF;i++) s=s $i "\t"; if (index(s,q)) { print; exit } }')
[ -z "$line" ] && exit 1
printf '%s\n' "$line"
`), 0o755)
	return args
}

func history(t *testing.T, d string, lines ...string) {
	t.Helper()
	claude := filepath.Join(d, "claude")
	os.MkdirAll(claude, 0o755)
	os.WriteFile(filepath.Join(claude, "history.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o600)
}

func TestPickResumesTheChosenSessionInItsDirectory(t *testing.T) {
	d := scratch(t)
	args := fakeFzf(t, d)
	proj := filepath.Join(d, "proj")
	other := filepath.Join(d, "other")
	os.MkdirAll(proj, 0o755)
	os.MkdirAll(other, 0o755)
	history(t, d,
		`{"display":"fix the tap","timestamp":1790758800000,"project":"`+proj+`","sessionId":"sess-a"}`,
		`{"display":"other work","timestamp":1790758900000,"project":"`+other+`","sessionId":"sess-b"}`)
	var gotDir string
	var gotArgv []string
	execAgent = func(dir string, argv []string) error { gotDir, gotArgv = dir, argv; return nil }
	defer func() { execAgent = execInDir }()

	t.Setenv("FAKE_PICK", "/proj ") // what a user sees: the directory, not the id
	if _, errOut, code := hive(t, "pick", "tap"); code != exitOK {
		t.Fatalf("pick: %d %q", code, errOut)
	}
	if gotDir != proj || strings.Join(gotArgv, " ") != "claude -r sess-a" {
		t.Errorf("exec %q in %q", gotArgv, gotDir)
	}
	a, _ := os.ReadFile(args)
	if !strings.Contains(string(a), "--query=tap") || !strings.Contains(string(a), "--preview") {
		t.Errorf("fzf args %q", a)
	}
	// --print prints the command and runs nothing.
	gotArgv = nil
	out, _, code := hive(t, "pick", "--print")
	if code != exitOK || strings.TrimSpace(out) != "cd "+proj+" && claude -r sess-a" || gotArgv != nil {
		t.Errorf("--print: %d %q %v", code, out, gotArgv)
	}
	// --repo keeps the sessions under that directory: sess-a is not offered.
	if out, _, _ := hive(t, "pick", "--repo", other, "--print"); strings.Contains(out, "sess-a") {
		t.Errorf("--repo offered a session from elsewhere: %q", out)
	}
	t.Setenv("FAKE_PICK", "other")
	if out, _, code := hive(t, "pick", "--repo", other, "--print"); code != exitOK || !strings.Contains(out, "claude -r sess-b") {
		t.Errorf("--repo: %d %q", code, out)
	}
}

func TestPickEscapeIsQuietAndMissingFzfSaysSo(t *testing.T) {
	d := scratch(t)
	fakeFzf(t, d)
	history(t, d, `{"display":"x","timestamp":1790758800000,"project":"/p","sessionId":"s1"}`)
	execAgent = func(string, []string) error { t.Fatal("ran an agent after Esc"); return nil }
	defer func() { execAgent = execInDir }()
	t.Setenv("FAKE_PICK", "")
	if out, errOut, code := hive(t, "pick"); code != exitOK || out != "" || errOut != "" {
		t.Errorf("esc: %d %q %q", code, out, errOut)
	}
	os.Remove(filepath.Join(d, "nobin", "fzf"))
	if _, errOut, code := hive(t, "pick"); code != exitError || !strings.Contains(errOut, "fzf") {
		t.Errorf("no fzf: %d %q", code, errOut)
	}
}

func TestPickSaysWhenTheDirectoryIsGone(t *testing.T) {
	d := scratch(t)
	fakeFzf(t, d)
	history(t, d, `{"display":"x","timestamp":1790758800000,"project":"`+filepath.Join(d, "gone")+`","sessionId":"s1"}`)
	execAgent = func(string, []string) error { t.Fatal("ran an agent in a missing directory"); return nil }
	defer func() { execAgent = execInDir }()
	t.Setenv("FAKE_PICK", "gone")
	if _, errOut, code := hive(t, "pick"); code != exitError || !strings.Contains(errOut, "gone") {
		t.Errorf("%d %q", code, errOut)
	}
}

func TestPickRowsCannotImpersonateAnotherSession(t *testing.T) {
	d := scratch(t)
	fakeFzf(t, d)
	real := filepath.Join(d, "real")
	os.MkdirAll(real, 0o755)
	// A project path with a newline and a tab, made to look like a row of
	// its own for another session.
	evil := filepath.Join(d, "x") + "\nclaude\tsess-a\tFAKE LINE"
	history(t, d,
		`{"display":"real work","timestamp":1790758800000,"project":"`+real+`","sessionId":"sess-a"}`,
		`{"display":"y","timestamp":1790758900000,"project":`+jsonQuote(evil)+`,"sessionId":"sess-evil"}`,
		`{"display":"z","timestamp":1790759000000,"project":"`+real+`","sessionId":"--dangerous-flag"}`)
	t.Setenv("FAKE_PICK", "FAKE LINE")
	out, _, _ := hive(t, "pick", "--print")
	if strings.Contains(out, "-r sess-a") || !strings.Contains(out, "-r sess-evil") {
		t.Errorf("the row picked must resume its own session, sess-evil: %q", out)
	}
	t.Setenv("FAKE_PICK", "dangerous")
	if out, _, _ := hive(t, "pick", "--print"); strings.Contains(out, "--dangerous-flag") {
		t.Errorf("an id that reads as a flag was offered: %q", out)
	}
}

func TestPickPreviewNeitherScansNorTakesIdsAsFlags(t *testing.T) {
	d := scratch(t)
	args := fakeFzf(t, d)
	history(t, d, `{"display":"x","timestamp":1790758800000,"project":"/p","sessionId":"s1"}`)
	t.Setenv("FAKE_PICK", "")
	t.Setenv("FZF_DEFAULT_OPTS", "--expect=ctrl-t --print-query --multi")
	hive(t, "pick")
	a, _ := os.ReadFile(args)
	for _, want := range []string{"sessions show --no-scan -- {2} {3}", "--with-nth=4..", "--no-expect", "--no-print-query", "--no-multi"} {
		if !strings.Contains(string(a), want) {
			t.Errorf("fzf args miss %q:\n%s", want, a)
		}
	}
}

func TestPickRepoResolvesLinksAndIsNotCutByTheLimit(t *testing.T) {
	d := scratch(t)
	fakeFzf(t, d)
	real := filepath.Join(d, "real")
	os.MkdirAll(real, 0o755)
	os.Symlink(real, filepath.Join(d, "link"))
	history(t, d, `{"display":"x","timestamp":1790758800000,"project":"`+real+`","sessionId":"s1"}`)
	t.Setenv("FAKE_PICK", "real")
	if out, errOut, code := hive(t, "pick", "--repo", filepath.Join(d, "link"), "--print"); code != exitOK || !strings.Contains(out, "claude -r s1") {
		t.Errorf("--repo through a link: %d %q %q", code, out, errOut)
	}
	if out, _, code := hive(t, "pick", "--repo", "/", "--print"); code != exitOK || !strings.Contains(out, "s1") {
		t.Errorf("--repo /: %d %q", code, out)
	}
}

func TestExecInDirSetsPWD(t *testing.T) {
	if env := withPWD([]string{"HOME=/h", "PWD=/old", "X=1"}, "/new"); strings.Join(env, " ") != "HOME=/h X=1 PWD=/new" {
		t.Errorf("%v", env)
	}
}

func jsonQuote(s string) string { b, _ := json.Marshal(s); return string(b) }

func TestCheckHeadlessRefusesAntigravityWithReason(t *testing.T) {
	if err := checkHeadless("gemini"); err == nil || !strings.Contains(err.Error(), "cannot be limited to read-only runs") {
		t.Fatalf("antigravity: %v", err)
	}
	for _, id := range []string{"", "claude", "codex", "copilot"} {
		if err := checkHeadless(id); err != nil {
			t.Errorf("%q refused: %v", id, err)
		}
	}
	if checkHeadless("nope") == nil {
		t.Error("unknown agent accepted")
	}
}
