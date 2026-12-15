package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/Andr0id88/hivemind/internal/paste"
	"github.com/Andr0id88/hivemind/internal/preview"
)

func setupPreview(fs *flag.FlagSet) func(*call) error {
	title := fs.String("title", "", "title shown in the viewer")
	pick := fs.Bool("pick", false, "let me pick images; --wait prints the picked paths")
	wait := fs.Bool("wait", false, "with --pick: wait for Finish review")
	timeout := fs.Duration("timeout", 30*time.Minute, "how long --wait waits")
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		switch {
		case len(c.args) == 0:
			return usagef("preview what? hive preview <file>...")
		case *wait && !*pick:
			return usagef("--wait waits for a pick: add --pick")
		case *timeout <= 0:
			return usagef("--timeout must be positive")
		}
		dir := filepath.Join(c.paths.Data, "previews")
		set, err := preview.PublishSet(dir, c.args, *title, *pick, time.Now())
		if err != nil {
			return err
		}
		// Single-image snapshots from before sets existed are never rewritten.
		paste.Clean(dir, paste.MaxAge, time.Now())
		if !*wait {
			if *asJSON {
				return writeJSON(c.out, set)
			}
			fmt.Fprintf(c.out, "Preview published: %s\nFind it under Previews or Browse previews in the command palette; q closes, f toggles fullscreen.\n", set.Title)
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), *timeout)
		defer cancel()
		ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
		defer stop()
		if !*asJSON {
			fmt.Fprintln(c.err, "Waiting for the viewer: p picks an image, q finishes the review…")
		}
		picked, closed, err := preview.WaitPicks(ctx, dir, set, 500*time.Millisecond)
		if err != nil {
			return err
		}
		status := "closed"
		if !closed {
			status = "timeout"
		}
		if *asJSON {
			if err := writeJSON(c.out, map[string]any{"set": set.ID, "picked": picked, "status": status}); err != nil {
				return err
			}
		} else {
			for _, p := range picked {
				fmt.Fprintln(c.out, p)
			}
		}
		if !closed {
			return errSilent
		}
		return nil
	}
}
