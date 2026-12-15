package paste

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A 1x1 PNG.
var png1 = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\x0f\x00\x00\x01\x01\x00\x05\x18\xd8N\x00\x00\x00\x00IEND\xaeB`\x82")

func TestSaveWritesPrivateFilesWithTheRightExtension(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "pasted")
	p, err := Save(dir, png1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(p) != dir || !strings.HasSuffix(p, ".png") || strings.ContainsAny(filepath.Base(p), " '\"") {
		t.Errorf("path %q", p)
	}
	if st, _ := os.Stat(dir); st.Mode().Perm() != 0o700 {
		t.Errorf("dir mode %v", st.Mode().Perm())
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o600 {
		t.Errorf("file mode %v", st.Mode().Perm())
	}
	if b, _ := os.ReadFile(p); !bytes.Equal(b, png1) {
		t.Error("content changed")
	}
	q, _ := Save(dir, png1, time.Now())
	if q == p {
		t.Error("two pastes got one name")
	}
}

func TestSaveRefusesWhatIsNotAnImage(t *testing.T) {
	dir := t.TempDir()
	for name, b := range map[string][]byte{"text": []byte("#!/bin/sh\nrm -rf ~\n"), "empty": nil, "svg": []byte("<svg onload=alert(1)>")} {
		if _, err := Save(dir, b, time.Now()); err == nil {
			t.Errorf("%s saved as an image", name)
		}
	}
	if _, err := Save(dir, append(append([]byte{}, png1...), make([]byte, MaxBytes)...), time.Now()); err == nil {
		t.Error("oversized image saved")
	}
}

func TestCleanRemovesOnlyOldPastes(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	old, _ := Save(dir, png1, now.Add(-30*time.Hour))
	os.Chtimes(old, now.Add(-30*time.Hour), now.Add(-30*time.Hour))
	fresh, _ := Save(dir, png1, now)
	other := filepath.Join(dir, "notes.txt") // not ours: left alone
	os.WriteFile(other, []byte("x"), 0o600)
	os.Chtimes(other, now.Add(-30*time.Hour), now.Add(-30*time.Hour))
	if n := Clean(dir, MaxAge, now); n != 1 {
		t.Errorf("removed %d, want 1", n)
	}
	for p, want := range map[string]bool{old: false, fresh: true, other: true} {
		if _, err := os.Stat(p); (err == nil) != want {
			t.Errorf("%s exists=%v, want %v", filepath.Base(p), err == nil, want)
		}
	}
	if n := Clean(dir, 0, now); n != 1 {
		t.Errorf("clear all removed %d, want the 1 paste", n)
	}
}

func TestFromClipboardWithXclip(t *testing.T) {
	bin := t.TempDir()
	// A fake xclip: TARGETS lists an image; -t image/png prints it.
	script := "#!/bin/sh\ncase \"$*\" in *TARGETS*) printf 'TARGETS\\nimage/png\\n';; *image/png*) /bin/cat " + filepath.Join(bin, "img") + ";; *) exit 1;; esac\n"
	os.WriteFile(filepath.Join(bin, "img"), png1, 0o600)
	os.WriteFile(filepath.Join(bin, "xclip"), []byte(script), 0o755)
	t.Setenv("PATH", bin)
	t.Setenv("WAYLAND_DISPLAY", "")
	dir := t.TempDir()
	p, b, err := FromClipboard(dir, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b, png1) || !strings.HasPrefix(p, dir) {
		t.Errorf("got %q (%d bytes)", p, len(b))
	}
	// Text on the clipboard is not an image, and says so.
	os.WriteFile(filepath.Join(bin, "xclip"), []byte("#!/bin/sh\ncase \"$*\" in *TARGETS*) printf 'TARGETS\\nUTF8_STRING\\n';; *) exit 1;; esac\n"), 0o755)
	if _, _, err := FromClipboard(dir, time.Now()); err != ErrNoImage {
		t.Errorf("text clipboard: %v, want ErrNoImage", err)
	}
}

func TestTextAlongsideAnImageIsText(t *testing.T) {
	bin := t.TempDir()
	// LibreOffice and browsers offer a picture of copied text too.
	os.WriteFile(filepath.Join(bin, "xclip"), []byte("#!/bin/sh\ncase \"$*\" in *TARGETS*) printf 'TARGETS\\nUTF8_STRING\\ntext/plain\\nimage/png\\n';; *) exit 1;; esac\n"), 0o755)
	t.Setenv("PATH", bin)
	t.Setenv("WAYLAND_DISPLAY", "")
	if _, _, err := FromClipboard(t.TempDir(), time.Now()); err != ErrNoImage {
		t.Errorf("copied cells: %v, want ErrNoImage so the text is pasted", err)
	}
}

func TestNoClipboardToolIsNoImage(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("WAYLAND_DISPLAY", "")
	if _, _, err := FromClipboard(t.TempDir(), time.Now()); err != ErrNoImage {
		t.Errorf("no xclip: %v, want ErrNoImage (a text paste must not fail)", err)
	}
}

// The desktop window's WebView may not read a clipboard another program
// owns (tmux's copy through xsel), so text is read here too.
func TestTextWithXclip(t *testing.T) {
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "xclip"), []byte("#!/bin/sh\ncase \"$*\" in *TARGETS*) echo UTF8_STRING;; *UTF8_STRING*-o*) printf 'line one\\n  block  \\n';; *) exit 1;; esac\n"), 0o755)
	t.Setenv("PATH", bin)
	t.Setenv("WAYLAND_DISPLAY", "")
	got, err := ReadClipboard(t.TempDir(), time.Now())
	if err != nil || got.Text != "line one\n  block  \n" {
		t.Errorf("ReadClipboard() = %q, %v", got.Text, err)
	}
}

func TestTextWithWlPaste(t *testing.T) {
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "wl-paste"), []byte("#!/bin/sh\ncase \"$*\" in *--list-types*) echo 'text/plain;charset=utf-8';; *--no-newline*text*) printf 'from wayland';; *) exit 1;; esac\n"), 0o755)
	t.Setenv("PATH", bin)
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	if got, err := ReadClipboard(t.TempDir(), time.Now()); err != nil || got.Text != "from wayland" {
		t.Errorf("ReadClipboard() = %q, %v", got.Text, err)
	}
}

func TestTextWithoutATool(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("WAYLAND_DISPLAY", "")
	if _, err := ReadClipboard(t.TempDir(), time.Now()); err != ErrNoTool {
		t.Errorf("no tool: %v, want ErrNoTool (the window then reads it itself)", err)
	}
}

// A fake clipboard writer: records its arguments and what it was given.
func fakeWriter(t *testing.T, bin, name string) (args, got string) {
	t.Helper()
	got = filepath.Join(bin, name+".got")
	args = got + ".args"
	os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\necho \"$*\" > "+args+"\n/bin/cat > "+got+"\n"), 0o755)
	return args, got
}

func TestSetTextWithXclip(t *testing.T) {
	bin := t.TempDir()
	args, got := fakeWriter(t, bin, "xclip")
	t.Setenv("PATH", bin)
	t.Setenv("WAYLAND_DISPLAY", "")
	if err := SetText("fra tmux\n  med innrykk\n"); err != nil {
		t.Fatalf("SetText: %v", err)
	}
	if b, _ := os.ReadFile(got); string(b) != "fra tmux\n  med innrykk\n" {
		t.Errorf("xclip was given %q", b)
	}
	if a, _ := os.ReadFile(args); !strings.Contains(string(a), "-selection clipboard") || !strings.Contains(string(a), "-i") {
		t.Errorf("xclip args %q: want the clipboard selection, input mode", a)
	}
}

func TestSetTextPrefersWlCopyOnWayland(t *testing.T) {
	bin := t.TempDir()
	_, got := fakeWriter(t, bin, "wl-copy")
	os.WriteFile(filepath.Join(bin, "xclip"), []byte("#!/bin/sh\nexit 1\n"), 0o755)
	t.Setenv("PATH", bin)
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	if err := SetText("wayland"); err != nil {
		t.Fatalf("SetText: %v", err)
	}
	if b, _ := os.ReadFile(got); string(b) != "wayland" {
		t.Errorf("wl-copy was given %q", b)
	}
}

func TestSetTextWithoutATool(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("WAYLAND_DISPLAY", "")
	if err := SetText("x"); err != ErrNoTool {
		t.Errorf("no tool: %v, want ErrNoTool", err)
	}
}

func TestSetTextRefusesMoreThanMaxText(t *testing.T) {
	bin := t.TempDir()
	_, got := fakeWriter(t, bin, "xclip")
	t.Setenv("PATH", bin)
	t.Setenv("WAYLAND_DISPLAY", "")
	if err := SetText(strings.Repeat("x", MaxText+1)); err == nil {
		t.Error("over MaxText: want an error")
	}
	if _, err := os.Stat(got); err == nil {
		t.Error("over MaxText: the tool must not be run")
	}
}

func TestClipboardImageReadFailureDoesNotPretendToBeText(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("WAYLAND_DISPLAY", "")
	for _, command := range []string{"exit 1", "exit 0"} {
		script := "#!/bin/sh\ncase \"$*\" in *TARGETS*) echo image/png;; *) " + command + ";; esac\n"
		if err := os.WriteFile(filepath.Join(bin, "xclip"), []byte(script), 0755); err != nil {
			t.Fatal(err)
		}
		if _, _, err := FromClipboard(t.TempDir(), time.Now()); err == nil || err == ErrNoImage {
			t.Errorf("advertised image was lost (%s): %v", command, err)
		}
	}
}
