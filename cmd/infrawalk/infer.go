package main

import (
	"errors"
	"path/filepath"

	"github.com/catchmeif404/infrawalk/internal/configinfer"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/spf13/cobra"
)

// errInferMap is constant on purpose: it never echoes paths or diagnostics.
var errInferMap = errors.New("the map has errors; run infrawalk validate first")

// inferFormat is a value of infer --format.
type inferFormat string

const (
	inferText inferFormat = "text"
	inferJSON inferFormat = "json"
	inferHCL  inferFormat = "hcl"
)

func newInferCmd() *cobra.Command {
	var format string
	var configs []string
	cmd := &cobra.Command{
		Use:   "infer [dir]",
		Short: "Propose connections from explicitly named local config files (offline)",
		Long: "Reads only the config files you name with --config 'owner=file' (.yaml, .yml,\n" +
			".properties, .json) and proposes connections from a service or function to\n" +
			"databases and S3 buckets already on the map. owner is a key (service.api), a\n" +
			"stable ID, or an unambiguous title. Nothing is executed, no environment or\n" +
			"network is read, and no map file is written; --format hcl prints blocks for\n" +
			"you to inspect and redirect outside the map.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f := inferFormat(format)
			if f != inferText && f != inferJSON && f != inferHCL {
				return errors.New("unknown --format (use text, json or hcl)")
			}
			specs := make([]configinfer.Spec, 0, len(configs))
			for _, c := range configs {
				sp, err := configinfer.ParseSpec(c)
				if err != nil {
					return err
				}
				specs = append(specs, sp)
			}
			if len(specs) == 0 {
				return errors.New("give at least one --config 'owner=file'")
			}
			dir := "."
			if len(args) == 1 {
				dir = args[0]
			}
			abs, err := filepath.Abs(dir)
			if err != nil {
				return errInferMap
			}
			res := validate.Run(abs)
			if res.Diags.HasErrors() {
				return errInferMap
			}
			rep, err := configinfer.Run(res.Model, specs)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			switch f {
			case inferJSON:
				return configinfer.WriteJSON(out, rep)
			case inferHCL:
				return configinfer.WriteHCL(out, rep)
			}
			return configinfer.WriteText(out, rep)
		},
	}
	cmd.Flags().StringArrayVar(&configs, "config", nil, "owner=config file (repeatable)")
	cmd.Flags().StringVar(&format, "format", string(inferText), "output format: text, json or hcl")
	return cmd
}
