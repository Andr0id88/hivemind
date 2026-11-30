package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/knowledge"
	"github.com/Andr0id88/hivemind/internal/onesource"
	"github.com/Andr0id88/hivemind/internal/userconfig"
)

func setupSync(fs *flag.FlagSet) func(*call) error {
	watch := fs.Bool("watch", false, "keep enabled instruction scopes in sync every five seconds until stopped")
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		if len(c.args) > 0 {
			return usagef("sync takes no positional arguments")
		}
		l := &knowledge.Library{Homes: agent.ConfigHomes(), Data: c.paths.Data, Sources: filepath.Join(filepath.Dir(userconfig.DefaultPath()), "instructions"), Engine: &onesource.Engine{State: filepath.Join(c.paths.Data, "instructions-state.json")}}
		if *watch {
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			fmt.Fprintln(c.err, "Watching enabled instruction scopes. Configure them in Config → Library; Ctrl+C stops this worker.")
			l.Watch(ctx, "daemon")
			return nil
		}
		s := l.Tick("cli")
		if *asJSON {
			if err := writeJSON(c.out, s); err != nil {
				return err
			}
			if len(s.Errors) > 0 {
				return errSilent
			}
			return nil
		}
		fmt.Fprintf(c.out, "Checked %d enabled scopes; updated %d instruction files.\n", len(s.Scopes), s.Updated)
		for _, e := range s.Errors {
			fmt.Fprintln(c.err, e)
		}
		if len(s.Errors) > 0 {
			return errSilent
		}
		return nil
	}
}
