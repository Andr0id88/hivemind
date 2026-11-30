package main

import (
	"fmt"
	"os"

	"github.com/Andr0id88/hivemind/internal/update"
	"github.com/Andr0id88/hivemind/internal/version"
)

// subcommand handles `hivemind update` and `hivemind version` before any
// window or server starts. ok is false when the app should start as usual.
func subcommand() (code int, ok bool) {
	if len(os.Args) < 2 {
		return 0, false
	}
	switch os.Args[1] {
	case "update":
		return update.Command(os.Args[2:], version.Version, os.Stdout), true
	case "version", "--version":
		fmt.Println("hivemind", version.Version)
		return 0, true
	}
	return 0, false
}
