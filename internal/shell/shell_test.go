package shell

import "testing"

func TestQuote(t *testing.T) {
	for in, want := range map[string]string{
		"claude":     "claude",
		"--resume=x": "--resume=x",
		"":           "''",
		"my proj":    "'my proj'",
		"x'; rm -rf": `'x'\''; rm -rf'`,
	} {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %s, want %s", in, got, want)
		}
	}
	if got := QuoteAll("hive"); got != "'hive'" {
		t.Errorf("QuoteAll = %s", got)
	}
	if got := Join([]string{"cd", "a b", "&&"}); got != "cd 'a b' '&&'" {
		t.Errorf("Join = %s", got)
	}
}
