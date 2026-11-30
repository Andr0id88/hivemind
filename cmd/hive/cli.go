package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Andr0id88/hivemind/internal/overview"
)

// A command in the one table that dispatch, --help, docs/cli.md and
// the shell completions are all generated from.
type command struct {
	Name     string
	Aliases  []string
	Args     string // what follows the name and flags: "<query>", "enable|disable|status"
	Summary  string
	Examples []string
	Hidden   bool
	Sub      []*command
	// Setup declares the command's flags and returns what runs it.
	Setup func(fs *flag.FlagSet) func(c *call) error
}

// call is one run of a command.
type call struct {
	cmd   *command
	path  string // "hive sessions search"
	args  []string
	out   io.Writer
	err   io.Writer
	color painter
	paths overview.Paths
}

// Exit codes, documented in `hive help`.
const (
	exitOK      = 0
	exitError   = 1
	exitUsage   = 2
	exitNoAgent = 3 // hive route: no agent installed to run anything
)

type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

var errNoAgent = errors.New("no agent is installed")

func usagef(format string, a ...any) error { return usageError{fmt.Sprintf(format, a...)} }

func (c *command) names() []string { return append([]string{c.Name}, c.Aliases...) }

func find(cs []*command, name string) *command {
	for _, c := range cs {
		for _, n := range c.names() {
			if n == name {
				return c
			}
		}
	}
	return nil
}

// stripNoColor takes the global --no-color out of args, wherever it is,
// but not after "--": from there on every word is the command's own text.
func stripNoColor(args []string) (bool, []string) {
	noColor := false
	rest := make([]string, 0, len(args))
	for i, a := range args {
		if a == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		if a == "--no-color" {
			noColor = true
		} else {
			rest = append(rest, a)
		}
	}
	return noColor, rest
}

// run is main without the process: what tests drive.
func run(args []string, stdout, stderr io.Writer) int {
	noColor, args := stripNoColor(args)
	if len(args) == 0 {
		writeOverview(stderr)
		return exitUsage
	}
	switch args[0] {
	case "-h", "--help":
		writeOverview(stdout)
		return exitOK
	case "--version":
		args = []string{"version"}
	}
	cmd := find(commands, args[0])
	if cmd == nil {
		fmt.Fprintf(stderr, "hive: no command %q\n\n", args[0])
		writeOverview(stderr)
		return exitUsage
	}
	path := "hive " + cmd.Name
	args = args[1:]
	// A command with verbs: the verb, or the first verb when none is given.
	for len(cmd.Sub) > 0 {
		if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
			writeHelp(stdout, cmd, path)
			return exitOK
		}
		var sub *command
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			if sub = find(cmd.Sub, args[0]); sub == nil {
				fmt.Fprintf(stderr, "hive: %s has no %q\n\n", path, args[0])
				writeHelp(stderr, cmd, path)
				return exitUsage
			}
			args = args[1:]
		} else {
			sub = cmd.Sub[0]
		}
		cmd, path = sub, path+" "+sub.Name
	}
	fs := flag.NewFlagSet(path, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	runner := cmd.Setup(fs)
	if err := fs.Parse(interspersed(fs, args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			writeHelp(stdout, cmd, path)
			return exitOK
		}
		fmt.Fprintf(stderr, "hive: %v\n\n", err)
		writeHelp(stderr, cmd, path)
		return exitUsage
	}
	c := &call{cmd: cmd, path: path, args: fs.Args(), out: stdout, err: stderr,
		color: newPainter(stdout, noColor), paths: overview.DefaultPaths()}
	err := runner(c)
	var ue usageError
	var blocked checkpointBlocked
	switch {
	case err == nil:
		return exitOK
	case errors.As(err, &blocked):
		fmt.Fprintln(stderr, "hive:", err)
		return 2
	case errors.As(err, &ue):
		fmt.Fprintf(stderr, "hive: %s\n\n", ue.msg)
		writeHelp(stderr, cmd, path)
		return exitUsage
	case errors.Is(err, errNoAgent):
		fmt.Fprintln(stderr, "hive:", err)
		return exitNoAgent
	case errors.Is(err, errSilent):
		return exitError
	default:
		fmt.Fprintln(stderr, "hive:", err)
		return exitError
	}
}

// errSilent is a failure the command already explained.
var errSilent = errors.New("")

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// interspersed moves flags in front of the arguments, so `hive s f tap
// --json` means what it says; Go's flag package stops at the first argument.
// After "--" everything is an argument.
func interspersed(fs *flag.FlagSet, args []string) []string {
	var flags, rest []string
	missing := false // a value flag came last, with no value
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			rest = append(rest, args[i+1:]...)
			break
		}
		if len(a) < 2 || a[0] != '-' {
			rest = append(rest, a)
			continue
		}
		flags = append(flags, a)
		name := strings.TrimLeft(a, "-")
		if strings.Contains(name, "=") {
			continue
		}
		f := fs.Lookup(name)
		if f == nil {
			continue // the parse names it
		}
		if b, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && b.IsBoolFlag() {
			continue
		}
		if i+1 < len(args) && args[i+1] != "--" {
			i++
			flags = append(flags, args[i])
		} else {
			missing = true
		}
	}
	if missing {
		// No "--" for the flag to take as its value: the parse says
		// "flag needs an argument".
		return flags
	}
	return append(append(flags, "--"), rest...)
}
