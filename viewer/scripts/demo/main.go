// Command demo emits only the built-in store for the static browser demo.
// It intentionally accepts no user-supplied map, server URL or credentials.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/catchmeif404/infrawalk/examples"
	"github.com/catchmeif404/infrawalk/internal/serve"
)

func main() {
	if err := generate(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func generate() error {
	dir, err := os.MkdirTemp("", "infrawalk-web-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := examples.CopyDemo(dir); err != nil {
		return err
	}
	doc := serve.Scene(dir)
	if len(doc.Errors) > 0 || len(doc.Spaces) == 0 || !doc.Spaces[0].Compared {
		return fmt.Errorf("invalid demo or missing comparison")
	}
	// The packaged CLI includes a simulated access warning for troubleshooting.
	// The web tour has no sync function or user accounts.
	doc.Title = "Demo store"
	doc.Warnings = 0
	doc.Gaps = nil
	doc.Placement = nil
	return json.NewEncoder(os.Stdout).Encode(doc)
}
