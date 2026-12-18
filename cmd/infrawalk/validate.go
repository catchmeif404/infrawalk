package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/space"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

const defaultWidth = 80

func newValidateCmd() *cobra.Command {
	var format string
	var noColor bool
	cmd := &cobra.Command{
		Use:   "validate [dir]",
		Short: "Check syntax, schema, references and secret values",
		Long: "Checks every *.iw file in dir (default: current directory) and the observed\n" +
			"directory: HCL syntax, known blocks and attributes, value types, references,\n" +
			"parent boxes, targets, and values that look like credentials.\n\n" +
			"Exit code 0 when valid (warnings allowed), 1 when there are errors.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) == 1 {
				dir = args[0]
			}
			abs, err := filepath.Abs(dir)
			if err != nil {
				return err
			}
			res := validate.Run(abs)

			switch validate.Format(format) {
			case validate.FormatJSON:
				err = validate.WriteJSON(os.Stdout, res, abs)
			case validate.FormatText:
				out := os.Stdout
				if res.Diags.HasErrors() {
					out = os.Stderr
				}
				width, color := uint(defaultWidth), false
				if term.IsTerminal(int(out.Fd())) {
					color = !noColor && os.Getenv("NO_COLOR") == ""
					if w, _, e := term.GetSize(int(out.Fd())); e == nil && w > 0 {
						width = uint(w)
					}
				}
				err = validate.WriteText(out, res, width, color)
				// Work spaces are maps of their own; check them too.
				for _, s := range space.List(abs) {
					sdir, _ := space.Path(abs, s.Name)
					sres := validate.Run(sdir)
					if len(sres.Diags) == 0 {
						continue
					}
					fmt.Fprintf(out, "\nWork space %s/%s:\n", space.Dir, s.Name)
					if err = validate.WriteText(out, sres, width, color); err != nil {
						break
					}
					if sres.Diags.HasErrors() {
						res.Diags = append(res.Diags, sres.Diags...)
					}
				}
			default:
				return fmt.Errorf("unknown --format %q (use %s)", format, formatNames())
			}
			if err != nil {
				return err
			}
			if res.Diags.HasErrors() {
				return exitInvalid
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&format, "format", string(validate.FormatText), "output format: "+formatNames())
	cmd.Flags().BoolVar(&noColor, "no-color", false, "disable colored output")
	return cmd
}

func formatNames() string {
	names := make([]string, len(validate.Formats))
	for i, f := range validate.Formats {
		names[i] = string(f)
	}
	return strings.Join(names, ", ")
}
