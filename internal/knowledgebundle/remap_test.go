package knowledgebundle

import (
	"strings"
	"testing"
)

func TestStructuredPathMappingAcrossDifferentLayouts(t *testing.T) {
	old := Roots{Home: "/old/home", Project: "/old/home/repos/old", Vault: "/old/home/memory"}
	next := Roots{Home: "/different/home", Project: "/work/new-project", Vault: "/data/new-vault"}
	original := "Read `/old/home/memory/MEMORY.md` and [guide](/old/home/repos/old/docs/guide.md#start). See `/old/home/tools`. Keep hostname runner.example.invalid."
	portable, err := RemapMarkdown(original, old, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(portable, "/old/home") {
		t.Fatal("machine path leaked")
	}
	got, err := RemapMarkdown(portable, next, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"`/data/new-vault/MEMORY.md`", "(/work/new-project/docs/guide.md#start)", "`/different/home/tools`", "runner.example.invalid"} {
		if !strings.Contains(got, want) {
			t.Fatal("missing mapped reference", got)
		}
	}
	for _, unsafe := range []string{"Run `cd /old/home && make`", "Run `echo [example](/old/home/path)`", "```sh\necho /old/home\n```", "Unstructured /old/home/path", "`/old/home-other/path`"} {
		if _, err := RemapMarkdown(unsafe, old, false); err == nil {
			t.Fatal("rewrote or accepted ambiguous code reference", unsafe)
		}
	}
}
