// Print the application's actual settings schema for the browser fixture.
package main

import (
	"encoding/json"
	"os"

	"github.com/Andr0id88/hivemind/internal/settings"
)

func main() {
	if err := json.NewEncoder(os.Stdout).Encode(settings.New(nil, "").Defs()); err != nil {
		panic(err)
	}
}
