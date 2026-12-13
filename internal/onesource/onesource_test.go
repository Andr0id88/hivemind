package onesource

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

type env struct {
	e     *Engine
	sc    Scope
	homes agent.Homes
	cfg   string
}

// scratch homes only: nothing here reads or writes the real ones.
func setup(t *testing.T) env {
	t.Helper()
	d := t.TempDir()
	h := agent.Homes{Home: d, Claude: filepath.Join(d, ".claude"), Codex: filepath.Join(d, ".codex"), Copilot: filepath.Join(d, ".copilot")}
	for _, p := range []string{h.Claude, h.Codex, h.Copilot} {
		os.MkdirAll(p, 0o755)
	}
	cfg := filepath.Join(d, "cfg", "hivemind", "instructions")
	e := &Engine{State: filepath.Join(d, "data", "instructions-state.json")}
	return env{e, Global(cfg, h), h, cfg}
}

func state(t *testing.T, st Status, name string) string {
	t.Helper()
	for _, x := range st.Targets {
		if x.Name == name {
			return string(x.State)
		}
	}
	t.Fatalf("no target %s in %+v", name, st.Targets)
	return ""
}

func TestImportRenderAndStates(t *testing.T) {
	v := setup(t)
	claudeMD := filepath.Join(v.homes.Claude, "CLAUDE.md")
	os.WriteFile(claudeMD, []byte("# Rules\n\n- Be brief.\n"), 0o644)
	if st := v.e.Status(v.sc); st.SourceExists || state(t, st, "~/.claude/CLAUDE.md") != string(NoSource) {
		t.Fatalf("before import: %+v", st)
	}
	// The starting point: the source made from the current CLAUDE.md.
	ip, err := v.e.PreviewImport(v.sc, claudeMD)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.e.Import(v.sc, ip); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(v.sc.Source); string(b) != "# Rules\n\n- Be brief.\n" {
		t.Fatalf("source = %q", b)
	}
	if _, err := v.e.PreviewImport(v.sc, claudeMD); err == nil {
		t.Error("imported over an existing source")
	}
	st := v.e.Status(v.sc)
	if state(t, st, "~/.claude/CLAUDE.md") != string(Unmanaged) || state(t, st, "~/.codex/AGENTS.md") != string(Missing) {
		t.Fatalf("after import: %+v", st)
	}
	// The file it was made from only gains the header: nothing is lost.
	if p, _ := v.e.Preview(v.sc, claudeMD); p.Overwrites || p.Diff.Removed != 0 {
		t.Errorf("writing the imported file = %+v", p.Diff)
	}
	// Writing a missing file: no diff to confirm beyond the new text.
	p, err := v.e.Preview(v.sc, filepath.Join(v.homes.Codex, "AGENTS.md"))
	if err != nil || p.Overwrites || !strings.Contains(p.Text, "Rendered by Hivemind") || !strings.HasSuffix(p.Text, "- Be brief.\n") {
		t.Fatalf("preview = %+v %v", p, err)
	}
	if err := v.e.Write(v.sc, p); err != nil {
		t.Fatal(err)
	}
	if state(t, v.e.Status(v.sc), "~/.codex/AGENTS.md") != string(InSync) {
		t.Error("not in sync after writing")
	}
	// The source changes: out of date, and rewriting it needs no override.
	os.WriteFile(v.sc.Source, []byte("# Rules\n\n- Be brief.\n- Never push to main.\n"), 0o644)
	if s := state(t, v.e.Status(v.sc), "~/.codex/AGENTS.md"); s != string(OutOfDate) {
		t.Errorf("after a source edit: %s", s)
	}
	// Codex edits its file by hand: drifted.
	p, _ = v.e.Preview(v.sc, filepath.Join(v.homes.Codex, "AGENTS.md"))
	v.e.Write(v.sc, p)
	f := filepath.Join(v.homes.Codex, "AGENTS.md")
	b, _ := os.ReadFile(f)
	os.WriteFile(f, append(b, []byte("- Prefer rg over grep.\n")...), 0o644)
	if s := state(t, v.e.Status(v.sc), "~/.codex/AGENTS.md"); s != string(Drifted) {
		t.Errorf("after a hand edit: %s", s)
	}
	// Rendering over a drift shows the diff and says it overwrites.
	p, _ = v.e.Preview(v.sc, f)
	if !p.Overwrites || p.Diff.Removed != 1 {
		t.Errorf("overwrite preview = %+v", p.Diff)
	}
	// Pulling it back puts the edit into the source, without the header.
	pull, err := v.e.PreviewPull(v.sc, f)
	if err != nil || !strings.HasSuffix(pull.Text, "- Prefer rg over grep.\n") || strings.Contains(pull.Text, "Rendered by Hivemind") {
		t.Fatalf("pull = %+v %v", pull, err)
	}
	if err := v.e.Pull(v.sc, pull); err != nil {
		t.Fatal(err)
	}
	if s := state(t, v.e.Status(v.sc), "~/.codex/AGENTS.md"); s != string(InSync) {
		t.Errorf("after pulling the drift back: %s", s)
	}
}

func TestNothingIsWrittenOverAChangeSinceThePreview(t *testing.T) {
	v := setup(t)
	os.MkdirAll(filepath.Dir(v.sc.Source), 0o755)
	os.WriteFile(v.sc.Source, []byte("- a\n"), 0o644)
	f := filepath.Join(v.homes.Claude, "CLAUDE.md")
	os.WriteFile(f, []byte("mine\n"), 0o644)
	p, _ := v.e.Preview(v.sc, f)
	os.WriteFile(f, []byte("mine, edited after the preview\n"), 0o644)
	if err := v.e.Write(v.sc, p); err == nil {
		t.Error("overwrote a change made after the preview")
	}
	if b, _ := os.ReadFile(f); string(b) != "mine, edited after the preview\n" {
		t.Errorf("file = %q", b)
	}
	os.WriteFile(v.sc.Source, []byte("- b\n"), 0o644)
	p, _ = v.e.Preview(v.sc, f)
	os.WriteFile(v.sc.Source, []byte("- c\n"), 0o644)
	if err := v.e.Write(v.sc, p); err == nil {
		t.Error("wrote a render of a source that changed since")
	}
	if _, err := v.e.Preview(v.sc, filepath.Join(v.homes.Home, "notes.md")); err == nil {
		t.Error("rendered into a file that is not a target")
	}
}

func TestLinksStayLinksAndRepoScope(t *testing.T) {
	v := setup(t)
	os.MkdirAll(filepath.Dir(v.sc.Source), 0o755)
	os.WriteFile(v.sc.Source, []byte("- a\n"), 0o644)
	real := filepath.Join(v.homes.Home, "dotfiles", "CLAUDE.md")
	os.MkdirAll(filepath.Dir(real), 0o755)
	os.WriteFile(real, []byte("old\n"), 0o644)
	link := filepath.Join(v.homes.Claude, "CLAUDE.md")
	os.Symlink(real, link)
	p, _ := v.e.Preview(v.sc, link)
	if err := v.e.Write(v.sc, p); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the link became a file")
	}
	repo := filepath.Join(v.homes.Home, "repo", "x")
	os.MkdirAll(repo, 0o755)
	rs := Repo(v.cfg, repo)
	if len(rs.Targets) != 1 || rs.Targets[0].Path != filepath.Join(repo, "AGENTS.md") || !slices.Equal(rs.Targets[0].ReadBy, []string{"claude", "codex", "copilot", "gemini", "opencode"}) {
		t.Errorf("repo targets = %+v", rs.Targets)
	}
	if filepath.Dir(rs.Source) != filepath.Join(v.cfg, "repos") || strings.ContainsAny(filepath.Base(rs.Source), "/ ") {
		t.Errorf("repo source = %s", rs.Source)
	}
}

func TestCodexOverrideHidesAgentsMD(t *testing.T) {
	v := setup(t)
	os.WriteFile(filepath.Join(v.homes.Codex, "AGENTS.override.md"), []byte("x"), 0o644)
	for _, x := range v.e.Status(v.sc).Targets {
		if x.Name == "~/.codex/AGENTS.md" && !strings.Contains(x.Note, "AGENTS.override.md") {
			t.Errorf("no note about the override: %+v", x)
		}
	}
}

func TestReadOnlyAndHardLinks(t *testing.T) {
	v := setup(t)
	os.MkdirAll(filepath.Dir(v.sc.Source), 0o755)
	os.WriteFile(v.sc.Source, []byte("- a\n"), 0o644)
	f := filepath.Join(v.homes.Claude, "CLAUDE.md")
	os.WriteFile(f, []byte("old\n"), 0o644)
	twin := filepath.Join(v.homes.Home, "twin.md")
	os.Link(f, twin)
	p, _ := v.e.Preview(v.sc, f)
	if err := v.e.Write(v.sc, p); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(twin); string(b) != p.Text {
		t.Error("a hard link to the file did not see the write")
	}
	ro := filepath.Join(v.homes.Copilot, "copilot-instructions.md")
	os.WriteFile(ro, []byte("locked\n"), 0o444)
	p, _ = v.e.Preview(v.sc, ro)
	if os.Getuid() != 0 {
		if err := v.e.Write(v.sc, p); err == nil {
			t.Error("wrote a read-only file")
		}
	}
}

func TestRepoLinksOutsideTheRepoAreRefused(t *testing.T) {
	v := setup(t)
	repo := filepath.Join(v.homes.Home, "repo", "x")
	os.MkdirAll(repo, 0o755)
	bashrc := filepath.Join(v.homes.Home, ".bashrc")
	os.WriteFile(bashrc, []byte("export X=1\n"), 0o644)
	os.Symlink("../../.bashrc", filepath.Join(repo, "AGENTS.md"))
	rs := Repo(v.cfg, repo)
	os.MkdirAll(filepath.Dir(rs.Source), 0o755)
	os.WriteFile(rs.Source, []byte("- a\n"), 0o644)
	if _, err := v.e.Preview(rs, filepath.Join(repo, "AGENTS.md")); err == nil {
		t.Error("previewed a write through a link out of the repository")
	}
	if b, _ := os.ReadFile(bashrc); string(b) != "export X=1\n" {
		t.Errorf(".bashrc = %q", b)
	}
}

func TestRepoSlugsDoNotCollide(t *testing.T) {
	a, b := Repo("/c", "/home/u/repo/foo-bar"), Repo("/c", "/home/u/repo/foo/bar")
	c, d := Repo("/c", "/x/a b"), Repo("/c", "/x/a_b")
	if a.Source == b.Source || c.Source == d.Source {
		t.Errorf("%s / %s, %s / %s", a.Source, b.Source, c.Source, d.Source)
	}
}

func TestOneFileTwoScopes(t *testing.T) {
	v := setup(t)
	os.MkdirAll(filepath.Dir(v.sc.Source), 0o755)
	os.WriteFile(v.sc.Source, []byte("- global\n"), 0o644)
	codex := filepath.Join(v.homes.Codex, "AGENTS.md")
	p, _ := v.e.Preview(v.sc, codex)
	v.e.Write(v.sc, p)
	// A "repository" at ~/.codex would render into the global Codex file.
	rs := Repo(v.cfg, v.homes.Codex)
	if err := v.e.Check(rs, v.sc); err == nil {
		t.Error("a repository scope whose file is a global one")
	}
}

func TestHeadersAreOnlyTheFirstLine(t *testing.T) {
	text := "<!-- Rendered by Hivemind from x, damaged\n- rule 1\n<!-- keep -->\n- rule 3\n"
	if got := body(text); got != text {
		t.Errorf("a damaged header cut text: %q", got)
	}
	crlf := Render("/s", "- a\r\n")
	crlf = strings.Replace(crlf, "-->\n\n", "-->\r\n\r\n", 1)
	if got := body(crlf); got != "- a\r\n" {
		t.Errorf("crlf body = %q", got)
	}
}

func TestBothChangedIsAConflictAndPullWarns(t *testing.T) {
	v := setup(t)
	os.MkdirAll(filepath.Dir(v.sc.Source), 0o755)
	os.WriteFile(v.sc.Source, []byte("- a\n"), 0o644)
	f := filepath.Join(v.homes.Codex, "AGENTS.md")
	p, _ := v.e.Preview(v.sc, f)
	v.e.Write(v.sc, p)
	os.WriteFile(v.sc.Source, []byte("- a\n- new source rule\n"), 0o644)
	b, _ := os.ReadFile(f)
	os.WriteFile(f, append(b, []byte("- hand edit\n")...), 0o644)
	if s := state(t, v.e.Status(v.sc), "~/.codex/AGENTS.md"); s != string(Conflict) {
		t.Errorf("both changed = %s", s)
	}
	pull, _ := v.e.PreviewPull(v.sc, f)
	if !pull.Overwrites || pull.Diff.Removed != 1 {
		t.Errorf("a pull that drops the new source rule = %+v", pull.Diff)
	}
}

func TestATooLongOverwriteIsRefused(t *testing.T) {
	v := setup(t)
	os.MkdirAll(filepath.Dir(v.sc.Source), 0o755)
	os.WriteFile(v.sc.Source, []byte("- a\n"), 0o644)
	f := filepath.Join(v.homes.Claude, "CLAUDE.md")
	os.WriteFile(f, []byte(strings.Repeat("- mine\n", 4000)), 0o644)
	p, _ := v.e.Preview(v.sc, f)
	if err := v.e.Write(v.sc, p); err == nil {
		t.Error("overwrote a file too long to show its diff")
	}
}

func TestACorruptStateIsAnError(t *testing.T) {
	v := setup(t)
	os.MkdirAll(filepath.Dir(v.e.State), 0o700)
	os.WriteFile(v.e.State, []byte("{not json"), 0o600)
	os.MkdirAll(filepath.Dir(v.sc.Source), 0o755)
	os.WriteFile(v.sc.Source, []byte("- a\n"), 0o644)
	if st := v.e.Status(v.sc); st.Error == "" {
		t.Error("a corrupt state read as empty")
	}
	p, _ := v.e.Preview(v.sc, filepath.Join(v.homes.Codex, "AGENTS.md"))
	if err := v.e.Write(v.sc, p); err == nil {
		t.Error("wrote over a corrupt state")
	}
	if b, _ := os.ReadFile(v.e.State); string(b) != "{not json" {
		t.Error("the corrupt state was replaced")
	}
}

func TestAFailedWriteLeavesTheFileAsItWas(t *testing.T) {
	v := setup(t)
	f := filepath.Join(v.homes.Claude, "CLAUDE.md")
	os.WriteFile(f, []byte("precious\n"), 0o644)
	failWrite = func() error { return errors.New("disk full") }
	defer func() { failWrite = nil }()
	if err := replace(f, hash("precious\n"), "new text\n", v.e.backupDir()); err == nil {
		t.Fatal("no error")
	}
	if b, _ := os.ReadFile(f); string(b) != "precious\n" {
		t.Errorf("after a failed write: %q", b)
	}
	if es, _ := os.ReadDir(v.e.backupDir()); len(es) != 1 {
		t.Errorf("backups = %d", len(es))
	}
}

func TestImportIsPreviewedAndOverrideNoteInARepo(t *testing.T) {
	v := setup(t)
	md := filepath.Join(v.homes.Claude, "CLAUDE.md")
	os.WriteFile(md, []byte("- a\n"), 0o644)
	p, err := v.e.PreviewImport(v.sc, md)
	if err != nil || p.Text != "- a\n" {
		t.Fatalf("import preview %+v %v", p, err)
	}
	os.WriteFile(md, []byte("- a\n- changed\n"), 0o644)
	if err := v.e.Import(v.sc, p); err == nil {
		t.Error("imported a file that changed since the preview")
	}
	repo := filepath.Join(v.homes.Home, "r")
	os.MkdirAll(repo, 0o755)
	os.WriteFile(filepath.Join(repo, "AGENTS.override.md"), []byte("x"), 0o644)
	for _, x := range v.e.Status(Repo(v.cfg, repo)).Targets {
		if !strings.Contains(x.Note, "AGENTS.override.md") {
			t.Errorf("no override note in a repository: %+v", x)
		}
	}
}
