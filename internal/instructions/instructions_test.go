package instructions

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProjectMatrix(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "CLAUDE.md"), "# rules\nbe careful\n")
	m := Project(dir)
	byAgent := map[string][]string{}
	for _, a := range m.Agents {
		for _, f := range a.Reads {
			byAgent[a.Agent] = append(byAgent[a.Agent], f.Name)
		}
	}
	// Claude reads CLAUDE.md; Copilot reads CLAUDE.md too; Codex reads only
	// AGENTS.md, which does not exist.
	if strings.Join(byAgent["claude"], ",") != "CLAUDE.md" || strings.Join(byAgent["copilot"], ",") != "CLAUDE.md" || len(byAgent["codex"]) != 0 {
		t.Errorf("reads = %v", byAgent)
	}
	var agentsMD *File
	for i := range m.Files {
		if m.Files[i].Name == "AGENTS.md" {
			agentsMD = &m.Files[i]
		}
	}
	if agentsMD == nil || agentsMD.Exists || !contains(agentsMD.ReadBy, "codex") || !contains(agentsMD.ReadBy, "claude") {
		t.Errorf("AGENTS.md entry = %+v", agentsMD)
	}
}

func TestGlobalMatrix(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, ".claude", "CLAUDE.md"), "global rules\n")
	m := Global(agent.Homes{Home: home, Claude: filepath.Join(home, ".claude"), Codex: filepath.Join(home, ".codex"), Copilot: filepath.Join(home, ".copilot")})
	for _, a := range m.Agents {
		if a.Agent == "claude" && len(a.Reads) != 1 {
			t.Errorf("claude global reads %+v", a.Reads)
		}
		if a.Agent != "claude" && len(a.Reads) != 0 {
			t.Errorf("%s global reads %+v; want none", a.Agent, a.Reads)
		}
	}
}

func TestDiff(t *testing.T) {
	d := Diff("a\nb\nc\nd\n", "a\nB\nc\nd\ne\n")
	var got []string
	for _, l := range d.Lines {
		got = append(got, l.Op+l.Text)
	}
	want := "=a -b +B =c =d +e"
	if strings.Join(got, " ") != want {
		t.Errorf("diff = %q, want %q", strings.Join(got, " "), want)
	}
	if d.Added != 2 || d.Removed != 1 || d.Same {
		t.Errorf("diff counts = %+v", d)
	}
	if !Diff("x\n", "x\n").Same {
		t.Error("identical texts not Same")
	}
}

func TestCreateFromNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "CLAUDE.md")
	write(t, src, "the rules\n")
	dst := filepath.Join(dir, ".github", "copilot-instructions.md")
	prev, err := Preview(src, dst)
	if err != nil || !strings.Contains(prev, "the rules") || !strings.Contains(prev, "CLAUDE.md") {
		t.Fatalf("preview %q, %v", prev, err)
	}
	if err := CreateFrom(src, dst, prev); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dst)
	if string(got) != prev {
		t.Errorf("wrote %q, want the previewed %q", got, prev)
	}
	// A second create must fail and leave the file alone.
	write(t, dst, "hand edited\n")
	if err := CreateFrom(src, dst, prev); err == nil {
		t.Error("CreateFrom overwrote an existing file")
	}
	if got, _ := os.ReadFile(dst); string(got) != "hand edited\n" {
		t.Errorf("existing file changed to %q", got)
	}
}

func TestCreateFromRejectsStalePreview(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "CLAUDE.md")
	write(t, src, "v1\n")
	dst := filepath.Join(dir, "AGENTS.md")
	prev, _ := Preview(src, dst)
	write(t, src, "v2\n") // the source changed after the preview was shown
	if err := CreateFrom(src, dst, prev); err == nil {
		t.Error("created from a preview that no longer matches the source")
	}
	if _, err := os.Stat(dst); err == nil {
		t.Error("file written despite the stale preview")
	}
}

func TestCreateFromOnlyKnownTargets(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "CLAUDE.md")
	write(t, src, "x\n")
	prev, _ := Preview(src, filepath.Join(dir, "evil.sh"))
	if err := CreateFrom(src, filepath.Join(dir, "evil.sh"), prev); err == nil {
		t.Error("created a file that is not an instructions file")
	}
}

func contains(xs []string, s string) bool { return slices.Contains(xs, s) }

func TestInScope(t *testing.T) {
	home := t.TempDir()
	proj := filepath.Join(home, "repo", "p")
	os.MkdirAll(proj, 0o755)
	globals := []string{filepath.Join(home, ".claude"), filepath.Join(home, ".codex"), filepath.Join(home, ".copilot")}
	ok := []string{
		filepath.Join(proj, "AGENTS.md"),
		filepath.Join(proj, ".github", "copilot-instructions.md"),
		filepath.Join(home, ".codex", "AGENTS.md"),
		filepath.Join(home, ".claude", "CLAUDE.md"),
	}
	for _, p := range ok {
		if !InScope(p, globals) {
			t.Errorf("%s rejected", p)
		}
	}
	bad := []string{
		filepath.Join(home, ".ssh", "CLAUDE.md"),      // a file name, but not a place any agent reads it from
		filepath.Join(proj, "sub", ".github", "x.md"), // not an instructions file
		filepath.Join(home, ".codex", "config.toml"),  // an agent's config, not its instructions
		"relative/AGENTS.md",
	}
	for _, p := range bad[1:] {
		if InScope(p, globals) {
			t.Errorf("%s accepted", p)
		}
	}
}

func TestCodexOverrideHidesAgentsMD(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "AGENTS.md"), "shared\n")
	write(t, filepath.Join(dir, "AGENTS.override.md"), "codex only\n")
	m := Project(dir)
	for _, a := range m.Agents {
		var names []string
		for _, f := range a.Reads {
			names = append(names, f.Name)
		}
		if a.Agent == "codex" && strings.Join(names, ",") != "AGENTS.override.md" {
			t.Errorf("codex reads %v; the override replaces AGENTS.md", names)
		}
		if a.Agent == "claude" && strings.Join(names, ",") != "AGENTS.md" {
			t.Errorf("claude reads %v", names)
		}
	}
	for _, f := range m.Files {
		if f.Name == "AGENTS.md" && !contains(f.HiddenFor, "codex") {
			t.Errorf("AGENTS.md not marked hidden for codex: %+v", f)
		}
	}
}

func TestDiffTooLongSaysSo(t *testing.T) {
	big := strings.Repeat("x\n", maxDiffLines+1)
	if d := Diff(big, big+"y\n"); !d.TooLong || d.Same {
		t.Errorf("diff = %+v; want TooLong and not Same", d)
	}
}

func TestAppendRule(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "CLAUDE.md")
	if err := os.WriteFile(p, []byte("# Rules\n\n- Be brief."), 0o640); err != nil {
		t.Fatal(err)
	}
	// A restrictive umask can strip the group bit during creation.
	if err := os.Chmod(p, 0o640); err != nil {
		t.Fatal(err)
	}
	preview, err := AppendPreview(p, "- Never kubectl apply on mgmt clusters.")
	if err != nil {
		t.Fatal(err)
	}
	if preview != "# Rules\n\n- Be brief.\n- Never kubectl apply on mgmt clusters.\n" {
		t.Errorf("preview = %q", preview)
	}
	// The file changed after the preview: nothing is written.
	os.WriteFile(p, []byte("# Rules\n\n- Be brief.\n- Edited meanwhile.\n"), 0o640)
	if err := AppendTo(p, "- Never kubectl apply on mgmt clusters.", preview); err == nil {
		t.Error("wrote over a change made after the preview")
	}
	preview, _ = AppendPreview(p, "- Never kubectl apply on mgmt clusters.")
	if err := AppendTo(p, "- Never kubectl apply on mgmt clusters.", preview); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	fi, _ := os.Stat(p)
	if string(b) != preview || fi.Mode().Perm() != 0o640 {
		t.Errorf("file = %q mode %v", b, fi.Mode())
	}
	if _, err := AppendPreview(filepath.Join(dir, "missing", "CLAUDE.md"), "- x"); err == nil {
		t.Error("appended to a file that is not there")
	}
	if _, err := AppendPreview(filepath.Join(dir, "notes.md"), "- x"); err == nil {
		t.Error("not an instructions file")
	}
}

func TestAppendThroughALink(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "dotfiles", "CLAUDE.md")
	os.MkdirAll(filepath.Dir(real), 0o755)
	os.WriteFile(real, []byte("- a\n"), 0o644)
	link := filepath.Join(dir, "home", ".claude", "CLAUDE.md")
	os.MkdirAll(filepath.Dir(link), 0o755)
	os.Symlink(real, link)
	preview, _ := AppendPreview(link, "- b")
	if err := AppendTo(link, "- b", preview); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the link became a file")
	}
	if b, _ := os.ReadFile(real); string(b) != "- a\n- b\n" {
		t.Errorf("target = %q", b)
	}
}

func TestAppendKeepsTheFileAsItIs(t *testing.T) {
	dir := t.TempDir()
	// CRLF stays CRLF.
	crlf := filepath.Join(dir, "a", "CLAUDE.md")
	os.MkdirAll(filepath.Dir(crlf), 0o755)
	os.WriteFile(crlf, []byte("- a\r\n"), 0o644)
	p, _ := AppendPreview(crlf, "- b")
	if p != "- a\r\n- b\r\n" {
		t.Errorf("crlf preview = %q", p)
	}
	// A hard link sees the change: the file is the same file.
	other := filepath.Join(dir, "b", "CLAUDE.md")
	os.MkdirAll(filepath.Dir(other), 0o755)
	os.Link(crlf, other)
	if err := AppendTo(crlf, "- b", p); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(other); string(b) != p {
		t.Errorf("hard link = %q", b)
	}
	// A rule already there is not added twice.
	if _, err := AppendPreview(crlf, "- b"); err == nil {
		t.Error("the same rule twice")
	}
	// A read-only file stays as it is.
	ro := filepath.Join(dir, "c", "CLAUDE.md")
	os.MkdirAll(filepath.Dir(ro), 0o755)
	os.WriteFile(ro, []byte("- a\n"), 0o444)
	p, _ = AppendPreview(ro, "- z")
	if os.Getuid() != 0 {
		if err := AppendTo(ro, "- z", p); err == nil {
			t.Error("wrote a read-only file")
		}
	}
}
