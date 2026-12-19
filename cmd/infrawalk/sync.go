package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/catchmeif404/infrawalk/internal/syncer"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/spf13/cobra"
)

func newSyncCmd() *cobra.Command {
	var f syncer.Options
	cmd := &cobra.Command{
		Use:   "sync [dir]",
		Short: "Read AWS (read-only) and rewrite the observed files",
		Long: "Reads every source \"aws\" block in dir (or only --source) and rewrites\n" +
			"<observed_dir>/<account>.<region>.iw. Hand-written files are never touched.\n\n" +
			"Credentials: the source's profile (AWS SSO) locally. In CI pass --env-credentials\n" +
			"so the SDK's default chain is used (GitHub Actions OIDC). Only Describe, List\n" +
			"and Get operations are called.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := dirArg(args)
			if err != nil {
				return err
			}
			res, err := syncer.Sync(ctxOf(cmd), dir, f, os.Stderr)
			if err != nil {
				return err
			}
			fmt.Fprintln(os.Stderr)
			if err := validate.WriteText(os.Stdout, res, defaultWidth, false); err != nil {
				return err
			}
			if res.Diags.HasErrors() {
				return exitInvalid
			}
			return nil
		},
	}
	addSyncFlags(cmd, &f)
	return cmd
}

func ctxOf(cmd *cobra.Command) context.Context {
	if ctx := cmd.Context(); ctx != nil {
		return ctx
	}
	return context.Background()
}

func dirArg(args []string) (string, error) {
	dir := "."
	if len(args) == 1 {
		dir = args[0]
	}
	return filepath.Abs(dir)
}

// addSyncFlags registers the flags sync, plan --refresh and mcp share.
func addSyncFlags(cmd *cobra.Command, f *syncer.Options) {
	cmd.Flags().StringArrayVar(&f.WorkflowDirs, "workflows", nil, "local .github/workflows directory for static ECS deployment links (repeatable)")
	cmd.Flags().StringVar(&f.Source, "source", "", "read only this source block (by name)")
	cmd.Flags().StringVar(&f.Profile, "profile", "", "AWS profile to use instead of the source's profile")
	cmd.Flags().BoolVar(&f.EnvCredentials, "env-credentials", false, "ignore profiles and use the SDK default chain (CI, OIDC)")
	cmd.Flags().StringSliceVar(&f.Regions, "region", nil, "regions to read instead of the source's regions")
}
