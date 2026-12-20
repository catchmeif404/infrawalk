package main

import (
	"errors"
	"fmt"

	"github.com/catchmeif404/infrawalk/internal/benchmark"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/spf13/cobra"
)

func newBenchmarkCmd() *cobra.Command {
	var reference, baseline, format string
	cmd := &cobra.Command{
		Use:   "benchmark [dir]",
		Short: "Measure how much of a map sync found, and how right it was",
		Long: "Reads dir (default: current directory) and reports how much was found automatically:\n" +
			"resources, connections (network_allow is reported separately as permissions) and source gaps.\n\n" +
			"With --reference DIR, grades only the automatically discovered part against that map:\n" +
			"resources, connections, placement and failure impact. Nothing is graded without a reference.\n" +
			"With --baseline FILE (needs --reference), FILE is the output of a previous graded --format json run against the same\n" +
			"reference; changes of coverage, connection precision/recall/F1, placement and impact F1 are shown in percentage points.\n" +
			"Output has counts and percentages only (JSON: fractions from 0 to 1, null when not defined). Reads local files only.\n\n" +
			"Exit code 0 on success, 1 when a map is invalid or cannot be graded, 64 on bad usage.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f := validate.Format(format)
			if f != validate.FormatText && f != validate.FormatJSON {
				return fmt.Errorf("unknown --format (use %s)", formatNames())
			}
			dir := "."
			if len(args) == 1 {
				dir = args[0]
			}
			if cmd.Flags().Changed("reference") && reference == "" {
				return errors.New("--reference needs a directory")
			}
			if cmd.Flags().Changed("baseline") && (baseline == "" || reference == "") {
				return errors.New("--baseline needs a file and --reference")
			}
			opt := benchmark.Options{BaselinePath: baseline}
			if version != "" && version != "dev" {
				opt.Version = version
			}
			rep, err := benchmark.RunWith(dir, reference, opt)
			if err != nil {
				var inv *benchmark.InvalidError
				var ungradable *benchmark.UngradableError
				var bad *benchmark.BaselineError
				if errors.As(err, &inv) || errors.As(err, &ungradable) || errors.As(err, &bad) {
					fmt.Fprintln(cmd.ErrOrStderr(), "Error:", err)
					return exitInvalid
				}
				return err
			}
			if f == validate.FormatJSON {
				return benchmark.WriteJSON(cmd.OutOrStdout(), rep)
			}
			return benchmark.WriteText(cmd.OutOrStdout(), rep)
		},
	}
	cmd.Flags().StringVar(&reference, "reference", "", "reference map directory to grade against")
	cmd.Flags().StringVar(&baseline, "baseline", "", "previous graded --format json output to compare with (same reference)")
	cmd.Flags().StringVar(&format, "format", string(validate.FormatText), "output format: "+formatNames())
	return cmd
}
