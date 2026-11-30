package main

import (
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/overview"
)

const exitCodes = `Exit codes: 0 done, 1 failed, 2 wrong usage, 3 no agent installed (hive route).`

func visible(cs []*command) []*command {
	var out []*command
	for _, c := range cs {
		if !c.Hidden {
			out = append(out, c)
		}
	}
	return out
}

func writeOverview(w io.Writer) {
	fmt.Fprint(w, "hive: Hivemind from the command line. Every command takes --help, with examples.\n\n")
	tw := tabwriter.NewWriter(w, 0, 2, 3, ' ', 0)
	for _, c := range visible(commands) {
		if len(c.Sub) == 0 {
			fmt.Fprintf(tw, "  hive %s\t%s\n", strings.TrimSpace(c.Name+" "+c.Args), c.Summary)
			continue
		}
		for _, s := range c.Sub {
			fmt.Fprintf(tw, "  hive %s %s\t%s\n", c.Name, strings.TrimSpace(s.Name+" "+s.Args), s.Summary)
		}
	}
	tw.Flush()
	fmt.Fprintf(w, "\n--json on every command that prints data; colour only at a terminal (NO_COLOR, --no-color).\n%s\n", exitCodes)
}

// flagsOf is the flags a command declares, from its own Setup.
func flagsOf(c *command, path string) []*flag.Flag {
	if c.Setup == nil {
		return nil
	}
	fs := flag.NewFlagSet(path, flag.ContinueOnError)
	c.Setup(fs)
	var out []*flag.Flag
	fs.VisitAll(func(f *flag.Flag) { out = append(out, f) })
	return out
}

func flagUsage(f *flag.Flag) string {
	name, usage := flag.UnquoteUsage(f)
	s := "--" + f.Name
	if name != "" {
		s += " " + name
	}
	if f.DefValue != "" && f.DefValue != "false" && f.DefValue != "0" {
		usage += " (default " + f.DefValue + ")"
	}
	return s + "\t" + usage
}

func writeHelp(w io.Writer, c *command, path string) {
	fmt.Fprintf(w, "%s: %s\n\n", path, c.Summary)
	if len(c.Sub) > 0 {
		fmt.Fprintf(w, "Usage:\n  %s <%s> [flags]   (no verb: %s)\n\nVerbs:\n", path, strings.Join(names(c.Sub), "|"), c.Sub[0].Name)
		tw := tabwriter.NewWriter(w, 0, 2, 3, ' ', 0)
		for _, s := range c.Sub {
			fmt.Fprintf(tw, "  %s\t%s\n", strings.TrimSpace(strings.Join(s.names(), ", ")+" "+s.Args), s.Summary)
		}
		tw.Flush()
		fmt.Fprintf(w, "\n%s <verb> --help shows each.\n", path)
		return
	}
	fmt.Fprintf(w, "Usage:\n  %s [flags] %s\n", path, c.Args)
	if len(c.Aliases) > 0 {
		fmt.Fprintf(w, "\nAliases: %s\n", strings.Join(c.Aliases, ", "))
	}
	if fl := flagsOf(c, path); len(fl) > 0 {
		fmt.Fprint(w, "\nFlags:\n")
		tw := tabwriter.NewWriter(w, 0, 2, 3, ' ', 0)
		for _, f := range fl {
			fmt.Fprintf(tw, "  %s\n", flagUsage(f))
		}
		tw.Flush()
	}
	if len(c.Examples) > 0 {
		fmt.Fprint(w, "\nExamples:\n")
		for _, e := range c.Examples {
			fmt.Fprintf(w, "  %s\n", e)
		}
	}
	fmt.Fprintf(w, "\n%s\n", exitCodes)
}

func names(cs []*command) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Name)
	}
	return out
}

// markdown is the command section of docs/cli.md, generated from the table:
// `hive help --markdown`. A test fails when docs/cli.md has drifted.
func markdown() string {
	var b strings.Builder
	b.WriteString("Every command takes `--help`, and `--json` where it prints data. Colour only at a terminal (`NO_COLOR`, `--no-color`).\n")
	b.WriteString(exitCodes + "\n\n")
	one := func(c *command, path string) {
		fmt.Fprintf(&b, "### `%s`\n\n%s.", strings.TrimSpace(path+" "+c.Args), c.Summary)
		if len(c.Aliases) > 0 {
			fmt.Fprintf(&b, " Aliases: %s.", "`"+strings.Join(c.Aliases, "`, `")+"`")
		}
		b.WriteString("\n\n")
		if fl := flagsOf(c, path); len(fl) > 0 {
			for _, f := range fl {
				parts := strings.SplitN(flagUsage(f), "\t", 2)
				fmt.Fprintf(&b, "- `%s` %s\n", parts[0], parts[1])
			}
			b.WriteString("\n")
		}
		if len(c.Examples) > 0 {
			b.WriteString("```sh\n" + strings.Join(c.Examples, "\n") + "\n```\n\n")
		}
	}
	for _, c := range visible(commands) {
		if len(c.Sub) == 0 {
			one(c, "hive "+c.Name)
			continue
		}
		for _, s := range c.Sub {
			one(s, "hive "+c.Name+" "+s.Name)
		}
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

func setupHelp(fs *flag.FlagSet) func(*call) error {
	md := fs.Bool("markdown", false, "the command section of docs/cli.md")
	return func(c *call) error {
		if *md {
			_, err := io.WriteString(c.out, markdown())
			return err
		}
		if len(c.args) == 0 {
			writeOverview(c.out)
			return nil
		}
		cmd := find(commands, c.args[0])
		path := "hive " + c.args[0]
		if cmd != nil {
			path = "hive " + cmd.Name
		}
		if cmd != nil && len(c.args) > 1 && len(cmd.Sub) > 0 {
			if sub := find(cmd.Sub, c.args[1]); sub != nil {
				cmd, path = sub, path+" "+sub.Name
			}
		}
		if cmd == nil {
			return usagef("no command %q", c.args[0])
		}
		writeHelp(c.out, cmd, path)
		return nil
	}
}

const bashCompletion = `# hive completion for bash: source <(hive completion bash)
_hive() {
  local cur=${COMP_WORDS[COMP_CWORD]} IFS=$'\n'
  COMPREPLY=( $(compgen -W "$(hive __complete -- "${COMP_WORDS[@]:1:COMP_CWORD-1}" 2>/dev/null)" -- "$cur") )
}
complete -F _hive hive
`

const zshCompletion = `#compdef hive
# hive completion for zsh: source <(hive completion zsh), or put it on $fpath as _hive
_hive() {
  local -a c
  c=( ${(f)"$(hive __complete -- ${words[2,CURRENT-1]} 2>/dev/null)"} )
  compadd -a c
}
if [[ "${funcstack[1]}" == "_hive" ]]; then _hive "$@"; else compdef _hive hive; fi
`

func setupCompletion(fs *flag.FlagSet) func(*call) error {
	return func(c *call) error {
		if len(c.args) != 1 {
			return usagef("completion for which shell? bash or zsh")
		}
		switch c.args[0] {
		case "bash":
			_, err := io.WriteString(c.out, bashCompletion)
			return err
		case "zsh":
			_, err := io.WriteString(c.out, zshCompletion)
			return err
		}
		return usagef("completion for %q: bash or zsh", c.args[0])
	}
}

// candidates is what may come next after the words typed so far.
func candidates(words []string, recent func(agent string) []string) []string {
	if len(words) == 0 {
		var out []string
		for _, c := range visible(commands) {
			out = append(out, c.names()...)
		}
		return out
	}
	cmd := find(commands, words[0])
	if cmd == nil {
		return nil
	}
	rest := words[1:]
	path := "hive " + cmd.Name
	if len(cmd.Sub) > 0 {
		if len(rest) == 0 {
			var out []string
			for _, s := range cmd.Sub {
				out = append(out, s.names()...)
			}
			return out
		}
		sub := find(cmd.Sub, rest[0])
		if sub == nil {
			return nil
		}
		cmd, path, rest = sub, path+" "+sub.Name, rest[1:]
	}
	var out []string
	for _, f := range flagsOf(cmd, path) {
		out = append(out, "--"+f.Name)
	}
	// Positional arguments: what the command takes.
	pos := []string{}
	for _, w := range rest {
		if !strings.HasPrefix(w, "-") {
			pos = append(pos, w)
		}
	}
	if len(rest) > 0 && rest[len(rest)-1] == "--agent" {
		return agent.IDs
	}
	switch cmd.Name {
	case "completion":
		if len(pos) == 0 {
			out = append(out, "bash", "zsh")
		}
	case "show", "resume":
		if len(pos) == 0 {
			out = append(out, agent.IDs...)
		} else if len(pos) == 1 && recent != nil {
			out = append(out, recent(pos[0])...)
		}
	case "help":
		if len(pos) == 0 {
			out = append(out, names(visible(commands))...)
		}
	}
	return out
}

// setupComplete answers the completion scripts. It reads the cache as it is,
// without scanning: completion must be instant.
func setupComplete(fs *flag.FlagSet) func(*call) error {
	return func(c *call) error {
		words := c.args
		recent := func(a string) []string {
			h, err := overview.Open(c.paths)
			if err != nil {
				return nil
			}
			defer h.Close()
			rows, err := h.Store.Sessions(a, 50)
			if err != nil {
				return nil
			}
			var ids []string
			for _, r := range rows {
				ids = append(ids, r.ID)
			}
			return ids
		}
		for _, s := range candidates(words, recent) {
			fmt.Fprintln(c.out, s)
		}
		return nil
	}
}
