package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/Andr0id88/hivemind/internal/checkpointhook"
)

// A failed checkpoint gate must use Claude's blocking exit code, not the CLI's
// ordinary non-blocking exit 1. Never send successful capture metadata to model context.
type checkpointBlocked struct{ error }

func setupCheckpointProtocol(fs *flag.FlagSet) func(*call) error {
	return func(c *call) error {
		if len(c.args) != 0 {
			return usagef("checkpoint protocol takes no arguments")
		}
		_, err := fmt.Fprintln(c.out, checkpointhook.Protocol)
		return err
	}
}
func setupCheckpointHook(fs *flag.FlagSet) func(*call) error {
	data := fs.String("data", "", "Private Hivemind data directory")
	task := fs.String("task", "", "Task identity from the reviewed launch")
	token := fs.String("token", "", "Private session capability from the reviewed launch")
	return func(c *call) error {
		if len(c.args) != 0 {
			return checkpointBlocked{fmt.Errorf("checkpoint hook takes no positional arguments")}
		}
		if err := checkpointhook.Capture(*data, *task, *token, os.Stdin); err != nil {
			return checkpointBlocked{fmt.Errorf("checkpoint was not saved; prompt blocked: %w", err)}
		}
		return nil
	}
}
