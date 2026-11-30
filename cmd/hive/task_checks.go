package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

func setupTaskCheck(fs *flag.FlagSet) func(*call) error {
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		id, err := taskID(c)
		if err != nil {
			return err
		}
		s := taskStore(c)
		command, err := s.RequiredCommand(id)
		if err != nil {
			return err
		}
		fmt.Fprintf(c.err, "Running required check in task worktree: %s\n", command)
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		r, err := s.RunCheck(ctx, id, command)
		if err != nil {
			return err
		}
		if *asJSON {
			if err := writeJSON(c.out, r); err != nil {
				return err
			}
		} else {
			fmt.Fprint(c.out, r.Output)
			fmt.Fprintf(c.err, "\nCheck %s (exit %d); %s\n", r.Status, r.Exit, r.Error)
		}
		if r.Status != "passed" {
			return fmt.Errorf("required check %s", r.Status)
		}
		return nil
	}
}
func setupTaskChecks(fs *flag.FlagSet) func(*call) error {
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		id, err := taskID(c)
		if err != nil {
			return err
		}
		s := taskStore(c)
		command, err := s.RequiredCommand(id)
		if err != nil {
			return err
		}
		v, err := s.Checks(id, command)
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJSON(c.out, v)
		}
		fmt.Fprintf(c.out, "Required: %s\n%s\n", command, v.Reason)
		if v.Latest != nil {
			fmt.Fprintf(c.out, "%s at %s; exit %d\n", v.Latest.Status, v.Latest.Snapshot.Head, v.Latest.Exit)
		}
		return nil
	}
}
