package settings

import (
	"os"
	"testing"
)

func TestHiveWordmarkChoicesPersistWithoutChangingBackgroundPreferences(t *testing.T) {
	text := "[terminal]\nbackground = \"none\"\nhive_logo = false\nmotion = \"off\"\nwallpaper_opacity = 0.2\n"
	s, p, config := store(t, text)
	if got := s.String("terminal.hive_wordmark"); got != "pulse" {
		t.Fatalf("new default = %q", got)
	}
	for _, style := range []string{"matrix", "current", "pulse"} {
		if err := s.Set("terminal.hive_wordmark", style); err != nil {
			t.Fatal(err)
		}
		fresh := New(p, config)
		if fresh.String("terminal.hive_wordmark") != style {
			t.Fatal("choice did not persist")
		}
		if fresh.String("terminal.background") != "none" || fresh.Bool("terminal.hive_logo") || fresh.String("terminal.motion") != "off" || fresh.Float("terminal.wallpaper_opacity") != 0.2 {
			t.Fatal("wordmark changed existing preferences")
		}
	}
	if err := s.Set("terminal.hive_wordmark", "unknown"); err == nil {
		t.Fatal("accepted unknown wordmark")
	}
	if body, err := os.ReadFile(config); err != nil || string(body) != text {
		t.Fatal("rewrote user config", err)
	}
	pinned, _, _ := store(t, "[terminal]\nhive_wordmark = \"current\"\n")
	if pinned.String("terminal.hive_wordmark") != "current" || pinned.State().Values["terminal.hive_wordmark"].Source != "toml" {
		t.Fatal("original placement config not respected")
	}
}
