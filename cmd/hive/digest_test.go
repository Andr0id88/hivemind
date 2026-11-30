package main

import (
	"strings"
	"testing"
)

func TestDigestCLI(t *testing.T) {
	scratch(t)
	out, errOut, code := hive(t, "digest", "--day", "2026-01-01", "--week")
	if code != exitOK || !strings.Contains(out, "2025-12-26 through 2026-01-01") || !strings.Contains(out, "# Hivemind weekly digest") {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
	for _, args := range [][]string{{"digest", "--day", "bad"}, {"digest", "unexpected"}} {
		if _, _, code := hive(t, args...); code != exitUsage {
			t.Fatalf("%v = %d", args, code)
		}
	}
}
