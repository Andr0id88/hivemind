package knowledgebundle

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io/fs"
	"testing"
)

func TestVersionedBundleRoundTripAndSafeRelativeLink(t *testing.T) {
	b, err := Build("project", []File{{Path: "instructions/source.md", Data: []byte("Rules")}, {Path: "skills/check/SKILL.md", Data: []byte("# Check")}, {Path: "skills/check/scripts/check.sh", Data: []byte("#!/bin/sh\necho ok\n"), Executable: true}, {Path: "skills/check/guide.md", Link: "SKILL.md"}, {Path: "vault/MEMORY.md", Data: []byte("[Guide](guide.md)")}}, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := Encode(b)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.Manifest.Version != 1 || len(got.Files) != 5 || !got.Manifest.SyncRequested {
		t.Fatal(got.Manifest)
	}
	if got.Files[3].Link != "SKILL.md" {
		t.Fatal("relative link lost")
	}
}
func malicious(t *testing.T, m any, name string, data []byte, symlink bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, _ := w.Create("manifest.json")
	body, _ := json.Marshal(m)
	f.Write(body)
	if name != "" {
		h := &zip.FileHeader{Name: name, Method: zip.Store}
		if symlink {
			h.SetMode(fs.ModeSymlink | 0777)
		}
		f, _ = w.CreateHeader(h)
		f.Write(data)
	}
	w.Close()
	return buf.Bytes()
}
func TestBundleRejectsTraversalLinksHashesAndManifestAmbiguity(t *testing.T) {
	b, err := Build("global", []File{{Path: "vault/MEMORY.md", Data: []byte("safe")}}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../escape", "/absolute", "vault/../../escape", "vault\\evil", "vault/C:evil"} {
		m := b.Manifest
		m.Entries = append([]Entry(nil), m.Entries...)
		m.Entries[0].Path = name
		if _, err := Decode(malicious(t, m, name, []byte("safe"), false)); err == nil {
			t.Fatal("accepted unsafe path", name)
		}
	}
	if _, err := Decode(malicious(t, b.Manifest, "vault/MEMORY.md", []byte("changed"), false)); err == nil {
		t.Fatal("accepted wrong hash")
	}
	if _, err := Decode(malicious(t, b.Manifest, "vault/MEMORY.md", []byte("safe"), true)); err == nil {
		t.Fatal("accepted ZIP symlink")
	}
	m := b.Manifest
	m.Version = 99
	if _, err := Decode(malicious(t, m, "vault/MEMORY.md", []byte("safe"), false)); err == nil {
		t.Fatal("accepted future format")
	}
	for _, link := range []string{"../../escape", "/outside", "missing.md"} {
		if _, err := Build("global", []File{{Path: "vault/link.md", Link: link}}, nil, false); err == nil {
			t.Fatal("accepted unsafe/unresolved link", link)
		}
	}
	if _, err := Build("global", []File{{Path: "vault/a.md", Link: "b.md"}, {Path: "vault/b.md", Link: "a.md"}}, nil, false); err == nil {
		t.Fatal("accepted link cycle")
	}
}

func TestBundleRejectsBoundsMalformedAndUnmanifestedData(t *testing.T) {
	b, e := Build("global", []File{{Path: "vault/MEMORY.md", Data: []byte("safe")}}, nil, false)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Build("global", []File{{Path: "vault/large.md", Data: make([]byte, MaxFile+1)}}, nil, false); e == nil {
		t.Fatal("large entry accepted")
	}
	if _, e = Decode(malicious(t, b.Manifest, "vault/MEMORY.md", make([]byte, MaxFile+1), false)); e == nil {
		t.Fatal("oversized ZIP entry accepted")
	}
	if _, e = Build("global", []File{{Path: "vault/auth.json", Data: []byte("private")}}, nil, false); e == nil {
		t.Fatal("credential store accepted")
	}
	if _, e = Build("global", []File{{Path: "vault/note.md", Data: []byte("token=fixture-private")}}, nil, false); e == nil {
		t.Fatal("recognized secret accepted")
	}
	for _, body := range []string{`{"version":1,"version":1}`, `{"version":1,"unknown":true}`, `null`, `{"version":1} trailing`} {
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		f, _ := w.Create("manifest.json")
		f.Write([]byte(body))
		w.Close()
		if _, e = Decode(buf.Bytes()); e == nil {
			t.Fatal("malformed/ambiguous manifest accepted", body)
		}
	}
	raw, _ := json.Marshal(b.Manifest)
	for _, names := range [][]string{{"vault/MEMORY.md", "vault/extra.md"}, {"vault/MEMORY.md", "vault/MEMORY.md"}} {
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		f, _ := w.Create("manifest.json")
		f.Write(raw)
		for _, name := range names {
			f, _ = w.Create(name)
			f.Write([]byte("safe"))
		}
		w.Close()
		if _, e = Decode(buf.Bytes()); e == nil {
			t.Fatal("unmanifested/duplicate ZIP accepted", names)
		}
	}
	m := b.Manifest
	m.Entries = append(m.Entries, Entry{Path: "vault/MEMORY.md/child.md", SHA256: Hash(nil)})
	if _, e = Decode(malicious(t, m, "vault/MEMORY.md", []byte("safe"), false)); e == nil {
		t.Fatal("shadowed parent accepted")
	}
}

func TestBundleRejectsNativeConfigurationDisguisedAsVault(t *testing.T) {
	for _, file := range []File{{Path: "vault/config.toml", Data: []byte("settings")}, {Path: "vault/note.md", Data: []byte{0xff}}, {Path: "instructions/source.md", Data: []byte("text"), Executable: true}} {
		if _, err := Build("global", []File{file}, nil, false); err == nil {
			t.Fatal("accepted invalid canonical content", file.Path)
		}
	}
}
