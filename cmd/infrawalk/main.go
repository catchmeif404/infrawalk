// Command infrawalk reads *.iw infrastructure maps.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/catchmeif404/infrawalk/internal/buildversion"
	"github.com/spf13/cobra"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

// exitCode carries a process exit code through cobra's error return.
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit %d", int(e)) }

const (
	exitOK      exitCode = 0
	exitInvalid exitCode = 1
	exitUsage   exitCode = 64
)

func main() {
	version = buildversion.Resolve(version)
	root := &cobra.Command{
		Use:           "infrawalk",
		Short:         "Write your infrastructure in HCL, sync AWS read-only, walk it in 3D",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newDemoCmd(), newInitCmd(), newConnectCmd(), newValidateCmd(), newBenchmarkCmd(), newSyncCmd(), newPlanCmd(), newServeCmd(), newMCPCmd(), newPluginsCmd(), newSpaceCmd(), newInferCmd())

	err := root.Execute()
	var code exitCode
	switch {
	case err == nil:
		os.Exit(int(exitOK))
	case errors.As(err, &code):
		os.Exit(int(code))
	default:
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(int(exitUsage))
	}
}
