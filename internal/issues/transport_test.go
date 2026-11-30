package issues

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestTransportSubprocessHelper(t *testing.T) {
	mode := os.Getenv("HIVE_TRANSPORT_FIXTURE")
	if mode == "" {
		return
	}
	switch mode {
	case "stdout":
		fmt.Print(strings.Repeat("x", 9<<20))
	case "stderr":
		fmt.Fprint(os.Stderr, strings.Repeat("x", 1<<20))
		os.Exit(1)
	case "environment":
		fmt.Print(os.Getenv("GIT_SSH_COMMAND"), os.Getenv("GIT_CONFIG_COUNT"), os.Getenv("GIT_DIR"))
	}
	os.Exit(0)
}
func TestTransportBoundsActualSubprocessAndRemovesGitOverrides(t *testing.T) {
	for _, mode := range []string{"stdout", "stderr", "environment"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("HIVE_TRANSPORT_FIXTURE", mode)
			t.Setenv("GIT_SSH_COMMAND", "untrusted")
			t.Setenv("GIT_CONFIG_COUNT", "42")
			t.Setenv("GIT_DIR", "/untrusted")
			out, err := (Client{}).run(t.TempDir(), "", os.Args[0], "-test.run=^TestTransportSubprocessHelper$")
			switch mode {
			case "stdout":
				if err == nil || !strings.Contains(err.Error(), "too large") {
					t.Fatal(len(out), err)
				}
			case "stderr":
				if err == nil || len(err.Error()) > 9000 {
					t.Fatal("stderr bound bypassed", err)
				}
			case "environment":
				if err != nil || len(out) != 0 {
					t.Fatal(string(out), err)
				}
			}
		})
	}
}
