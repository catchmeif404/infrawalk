package main

import (
	"fmt"
	"os"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
	"github.com/catchmeif404/infrawalk/internal/plan"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/spf13/cobra"
)

// exitChanges is returned when the plan has changes, like
// `terraform plan -detailed-exitcode`.
const exitChanges exitCode = 2

func newPlanCmd() *cobra.Command {
	var f syncFlags
	var refresh, showUnnamed bool
	var format string
	cmd := &cobra.Command{
		Use:   "plan [dir]",
		Short: "Show what changed: hand-written files vs the last sync, and AWS now (--refresh)",
		Long: "Compares hand-written files with the observed files: aws_ids that are gone, and\n" +
			"notes or connections that point at them. With --refresh it also reads AWS (read-only,\n" +
			"in memory; no file is written) and lists what was added, removed or changed since\n" +
			"the last sync.\n\n" +
			"Exit code 0 when nothing changed, 1 on errors, 2 when there are changes.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := dirArg(args)
			if err != nil {
				return err
			}
			res := validate.Run(dir)
			if res.Diags.HasErrors() {
				_ = validate.WriteText(os.Stderr, res, defaultWidth, false)
				return exitInvalid
			}
			p := plan.Written(res.Config, res.Model)

			if refresh {
				_, files, err := collectSources(cmd.Context(), dir, f)
				if err != nil {
					return err
				}
				tmp, err := os.MkdirTemp("", "infrawalk-plan-")
				if err != nil {
					return err
				}
				defer os.RemoveAll(tmp)
				if err := observed.Write(tmp, files); err != nil {
					return err
				}
				fresh, diags := lang.LoadObserved(tmp)
				if diags.HasErrors() {
					return fmt.Errorf("reading the fresh sync: %s", diags.Error())
				}
				p.Refreshed = true
				p.Drift = plan.Drift(res.Config, fresh, res.Model)
			}

			switch validate.Format(format) {
			case validate.FormatJSON:
				err = plan.WriteJSON(os.Stdout, p)
			case validate.FormatText:
				err = plan.WriteText(os.Stdout, p, showUnnamed)
			default:
				return fmt.Errorf("unknown --format %q (use %s)", format, formatNames())
			}
			if err != nil {
				return err
			}
			if p.HasChanges() {
				return exitChanges
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&refresh, "refresh", false, "also read AWS now and compare it with the last sync")
	cmd.Flags().BoolVar(&showUnnamed, "show-unnamed", false, "list observed resources that have no hand-written name")
	cmd.Flags().StringVar(&format, "format", string(validate.FormatText), "output format: "+formatNames())
	addSyncFlags(cmd, &f)
	return cmd
}
