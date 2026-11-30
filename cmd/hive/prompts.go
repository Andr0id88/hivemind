package main

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/prompts"
	"github.com/Andr0id88/hivemind/internal/settings"
	"github.com/Andr0id88/hivemind/internal/userconfig"
)

// promptsDir is the prompts.dir setting, as the app reads it.
func promptsDir(c *call) string {
	p := prefs.Open(filepath.Join(c.paths.Data, "prefs.json"))
	return prompts.ResolveDir(settings.New(p, userconfig.DefaultPath()).String("prompts.dir"))
}

func setupPromptsList(fs *flag.FlagSet) func(*call) error {
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		all, err := prompts.Folder{Dir: promptsDir(c)}.List()
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJSON(c.out, all)
		}
		w := tabwriter.NewWriter(c.out, 0, 2, 2, ' ', 0)
		for _, p := range all {
			if p.Broken != "" {
				fmt.Fprintf(w, "%s\tbroken: %s\n", p.ID, p.Broken)
				continue
			}
			var names []string
			for _, b := range p.Blanks {
				names = append(names, b.Name)
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", p.ID, p.Name, p.Target, strings.Join(names, ", "))
		}
		return w.Flush()
	}
}

func setupPromptsFill(fs *flag.FlagSet) func(*call) error {
	var sets stringsFlag
	fs.Var(&sets, "set", "a blank's value, name=value (repeatable)")
	return func(c *call) error {
		if len(c.args) != 1 {
			return usagef("name one prompt: hive prompts fill <id>")
		}
		p, err := prompts.Folder{Dir: promptsDir(c)}.Get(c.args[0])
		if err != nil {
			return err
		}
		if p.Broken != "" {
			return fmt.Errorf("%s is broken: %s", p.ID, p.Broken)
		}
		values := map[string]string{}
		for _, s := range sets {
			k, v, ok := strings.Cut(s, "=")
			if !ok {
				return usagef("--set takes name=value, not %q", s)
			}
			values[strings.TrimSpace(k)] = v
		}
		text, empty := prompts.Fill(p.Text, values)
		if len(empty) > 0 {
			return fmt.Errorf("no value for %s: add --set %s=…", strings.Join(empty, ", "), empty[0])
		}
		fmt.Fprintln(c.out, text)
		return nil
	}
}
