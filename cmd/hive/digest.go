package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/analytics"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/tasks"
	"io"
	"time"
)

func setupDigest(fs *flag.FlagSet) func(*call) error {
	day := fs.String("day", "", "local calendar day YYYY-MM-DD (default yesterday)")
	week := fs.Bool("week", false, "seven calendar days ending on --day (default yesterday)")
	return func(c *call) error {
		if len(c.args) > 0 {
			return usagef("digest accepts --day and --week, no positional arguments")
		}
		period, err := analytics.DigestPeriod(*day, *week, time.Now())
		if err != nil {
			return usagef("%v", err)
		}
		h, err := overview.Open(c.paths)
		if err != nil {
			return err
		}
		defer h.Close()
		scan := h.Scanner.Scan(context.Background())
		for _, a := range scan.Agents {
			if a.Err != "" {
				return fmt.Errorf("could not refresh %s activity: %s", a.ID, a.Err)
			}
			if a.Skipped > 0 {
				fmt.Fprintf(c.err, "%s: %d malformed records excluded from indexed activity\n", a.ID, a.Skipped)
			}
		}
		ts, err := tasks.Open(c.paths.Data).List()
		if err != nil {
			return fmt.Errorf("read task records: %w", err)
		}
		report, err := analytics.BuildDigest(h.Store, ts, period, "")
		if err != nil {
			return err
		}
		_, err = io.WriteString(c.out, analytics.DigestMarkdown(report))
		return err
	}
}
