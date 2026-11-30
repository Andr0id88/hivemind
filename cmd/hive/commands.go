package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	cmdindex "github.com/Andr0id88/hivemind/internal/commands"
	"github.com/Andr0id88/hivemind/internal/userconfig"
)

func setupCommands(fs *flag.FlagSet) func(*call) error {
	who := agentFlag(fs)
	risky := fs.Bool("risky", false, "only commands a risky pattern matches (rm -rf, kubectl writes, git push --force, sudo…)")
	limit := fs.Int("limit", 50, "at most this many, 1-2000")
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		if err := checkAgent(*who); err != nil {
			return err
		}
		if *limit < 1 || *limit > 2000 {
			return usagef("--limit is 1 to 2000")
		}
		cfg := userconfig.Load(userconfig.DefaultPath())
		if cfg.Error != "" {
			// A broken config would quietly fall back to the built-in
			// patterns: say so.
			fmt.Fprintf(c.err, "hive: %s: %s\n", cfg.Path, cfg.Error)
			return errSilent
		}
		m, err := cmdindex.NewMatcher(cfg.Commands.Risky)
		if err != nil {
			return err
		}
		h, err := openScanned(c)
		if err != nil {
			return err
		}
		defer h.Close()
		// Each argument is one term: the shell already took its quotes, so
		// hive commands "git push" means the phrase.
		rows, err := cmdindex.Search(h.Store, cmdindex.Query{Terms: c.args, Agent: *who, Risky: *risky, Limit: *limit}, m)
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJSON(c.out, rows)
		}
		for _, r := range rows {
			mark := " "
			switch {
			case r.Failed != nil && *r.Failed:
				mark = c.color.warn("✗")
			case r.Blocked:
				mark = c.color.dim("⊘")
			case r.Failed != nil:
				mark = c.color.dim("✓")
			}
			text := printable(r.Text)
			if r.Risky != "" {
				text = c.color.warn(text)
			}
			fmt.Fprintf(c.out, "%s  %-7s  %-28s %s %s\n", r.At.Local().Format("2006-01-02 15:04"), r.Agent, shortDir(r.Dir, 28), mark, text)
		}
		if len(rows) == 0 {
			fmt.Fprintln(c.err, "no commands match")
		}
		return nil
	}
}

// shortDir is a directory's end, to fit a column, cut by characters.
func shortDir(d string, n int) string {
	if home, _ := os.UserHomeDir(); home != "" && strings.HasPrefix(d, home) {
		d = "~" + d[len(home):]
	}
	r := []rune(d)
	if len(r) <= n {
		return d
	}
	return "…" + string(r[len(r)-n+1:])
}

// printable is a command on one line, with no control characters: a heredoc's
// newlines show as ⏎, and a command's text can never move the cursor or set
// the terminal's title.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return '⏎'
		case r == '\t':
			return ' '
		case r < 0x20 || r == 0x7f || r >= 0x80 && r < 0xa0:
			return -1
		}
		return r
	}, s)
}
