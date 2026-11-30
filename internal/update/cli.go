package update

import (
	"context"
	"fmt"
	"io"
	"strings"
)

// Command runs `update [--check] [--force]` for any of the binaries and
// returns the process exit code.
func Command(args []string, current string, out io.Writer) int {
	check, force := false, false
	for _, a := range args {
		switch a {
		case "--check":
			check = true
		case "--force":
			force = true
		default:
			fmt.Fprintf(out, "usage: update [--check] [--force]\n")
			return 2
		}
	}
	u, err := Default()
	if err != nil {
		fmt.Fprintln(out, "update:", err)
		return 1
	}
	ctx := context.Background()
	if check {
		rel, err := u.Latest(ctx)
		if err != nil {
			fmt.Fprintln(out, "update:", err)
			return 1
		}
		switch {
		case current == "dev":
			fmt.Fprintf(out, "development build; latest release is %s\n", rel.Tag)
		case Newer(rel.Tag, current):
			fmt.Fprintf(out, "%s is available (you have %s): %s\n", rel.Tag, current, rel.URL)
		default:
			fmt.Fprintf(out, "up to date (%s)\n", current)
		}
		return 0
	}
	res, err := u.Run(ctx, current, force)
	if err != nil {
		fmt.Fprintln(out, "update:", err)
		return 1
	}
	if res.Current {
		fmt.Fprintf(out, "up to date (%s)\n", current)
		return 0
	}
	if len(res.Replaced) == 0 {
		fmt.Fprintf(out, "%s has none of the binaries installed in %s\n", res.To, u.Dir)
		return 1
	}
	fmt.Fprintf(out, "updated %s → %s: %s (in %s)\n", res.From, res.To, strings.Join(res.Replaced, ", "), u.Dir)
	return 0
}
