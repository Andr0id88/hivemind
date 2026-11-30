package diffscan

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitFixture(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.com"}, args...)...)
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git fixture: %v %s", err, b)
	}
	return strings.TrimSpace(string(b))
}
func history(t *testing.T) (string, string) {
	t.Helper()
	d := t.TempDir()
	gitFixture(t, d, "init", "-q")
	os.WriteFile(filepath.Join(d, "safe.txt"), []byte("ordinary content\n"), 0600)
	gitFixture(t, d, "add", ".")
	gitFixture(t, d, "commit", "-qm", "base")
	return d, gitFixture(t, d, "rev-parse", "HEAD")
}
func commitFile(t *testing.T, d, name, text string) string {
	t.Helper()
	os.WriteFile(filepath.Join(d, name), []byte(text), 0600)
	gitFixture(t, d, "add", "--", name)
	gitFixture(t, d, "commit", "-qm", "fixture change")
	return gitFixture(t, d, "rev-parse", "HEAD")
}
func TestScanFindsAddedSecretsWithoutLeakingThem(t *testing.T) {
	d, base := history(t)
	token := "ghp_" + strings.Repeat("A", 36)
	tip := commitFile(t, d, "new file.txt", "safe\n"+token+"\nserver=10.23.45.67\nworker.service.internal\n")
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Scan(d, base, tip, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 3 {
		t.Fatalf("%+v", r)
	}
	if r.Findings[0].Line != 2 || r.Findings[0].Path != "new file.txt" {
		t.Fatalf("%+v", r)
	}
	if strings.Contains(r.Message(), token) || strings.Contains(r.Message(), "10.23.45.67") {
		t.Fatal("finding text leaks matched values")
	}
	removed := commitFile(t, d, "new file.txt", "safe\n")
	r, err = Scan(d, tip, removed, cfg)
	if err != nil || len(r.Findings) != 0 {
		t.Fatalf("removing credentials must not be blocked: %+v %v", r, err)
	}
}
func TestScanCustomPatternsAndInvalidConfig(t *testing.T) {
	d, base := history(t)
	tip := commitFile(t, d, "notes.md", "node.ops.example\n")
	p := filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(p, []byte("[merge_scan.patterns]\ncorporate = '\\b[a-z]+\\.ops\\.example\\b'\n"), 0600)
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Scan(d, base, tip, cfg)
	if err != nil || len(r.Findings) != 1 || r.Findings[0].Rule != "corporate" {
		t.Fatalf("%+v %v", r, err)
	}
	os.WriteFile(p, []byte("[merge_scan.patterns]\nbroken = '['\n"), 0600)
	if _, err = Load(p); err == nil {
		t.Fatal("malformed pattern ignored")
	}
}
func TestScanRefusesBinarySpecialOrUnboundedDiff(t *testing.T) {
	d, base := history(t)
	tip := commitFile(t, d, "image.bin", "binary\x00payload")
	cfg, _ := Load(filepath.Join(t.TempDir(), "absent"))
	if _, err := Scan(d, base, tip, cfg); err == nil {
		t.Fatal("binary diff claimed verified")
	}
	if _, err := Scan(d, "--bad", tip, cfg); err == nil {
		t.Fatal("invalid revision accepted")
	}
	if _, err := Scan(d, strings.Repeat("f", 40), tip, cfg); err == nil {
		t.Fatal("missing revision claimed empty")
	}
}
