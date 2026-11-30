package main

import (
	"flag"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/claudehook"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func setupHookStatus(fs *flag.FlagSet) func(*call) error {
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		st, err := claudehook.Status(c.paths.Settings, c.paths.Data)
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJSON(c.out, st)
		}
		if st.Enabled {
			fmt.Fprintln(c.out, "Claude notifications enabled. Start a new Claude session or review /hooks to load the hooks.")
		} else {
			fmt.Fprintln(c.out, "Claude notifications disabled. Timing-based guesses remain available.")
		}
		return nil
	}
}
func setupHook(verb string) func(*flag.FlagSet) func(*call) error {
	return func(fs *flag.FlagSet) func(*call) error {
		return func(c *call) error {
			if verb == "disable" {
				if err := claudehook.Disable(c.paths.Settings, c.paths.Data); err != nil {
					return err
				}
				fmt.Fprintln(c.out, "Hivemind notification hooks removed. Other hooks are preserved. Reload Claude hooks or start a new session.")
				return nil
			}
			self, err := os.Executable()
			if err != nil {
				return err
			}
			self, err = filepath.EvalSymlinks(self)
			if err != nil {
				return err
			}
			if strings.Contains(self, "go-build") {
				return fmt.Errorf("install hive before enabling hooks; a temporary go run executable cannot be used")
			}
			if err = claudehook.Enable(c.paths.Settings, c.paths.Data, self); err != nil {
				return err
			}
			fmt.Fprintln(c.out, "Claude notification hooks enabled. Other hooks are preserved. Start a new Claude session or review /hooks. Undo with: hive hook disable")
			return nil
		}
	}
}
func setupHookRecord(fs *flag.FlagSet) func(*call) error {
	data := fs.String("data", "", "Hivemind data directory recorded by hook enable")
	return func(c *call) error {
		dir := *data
		if dir == "" {
			dir = c.paths.Data
		}
		if !filepath.IsAbs(dir) {
			return fmt.Errorf("hook data directory must be absolute")
		}
		// Hook output cannot request or grant permission. Failure is silent so it
		// cannot block Claude; missing records retain the existing inferred status.
		_ = claudehook.Record(dir, os.Stdin, time.Now())
		return nil
	}
}
