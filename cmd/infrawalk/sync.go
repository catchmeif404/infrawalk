package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	awscollect "github.com/catchmeif404/infrawalk/internal/collect/aws"
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/spf13/cobra"
)

const sourceTypeAWS = "aws"

type syncFlags struct {
	source         string
	profile        string
	envCredentials bool
	regions        []string
}

func newSyncCmd() *cobra.Command {
	var f syncFlags
	cmd := &cobra.Command{
		Use:   "sync [dir]",
		Short: "Read AWS (read-only) and rewrite the observed files",
		Long: "Reads every source \"aws\" block in dir (or only --source) and rewrites\n" +
			"<observed_dir>/<account>.<region>.iw.hcl. Hand-written files are never touched.\n\n" +
			"Credentials: the source's profile (AWS SSO) locally. In CI pass --env-credentials\n" +
			"so the SDK's default chain is used (GitHub Actions OIDC). Only Describe, List\n" +
			"and Get operations are called.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := dirArg(args)
			if err != nil {
				return err
			}
			return runSync(cmd.Context(), dir, f)
		},
	}
	addSyncFlags(cmd, &f)
	return cmd
}

func dirArg(args []string) (string, error) {
	dir := "."
	if len(args) == 1 {
		dir = args[0]
	}
	return filepath.Abs(dir)
}

func runSync(ctx context.Context, dir string, f syncFlags) error {
	cfg, files, err := collectSources(ctx, dir, f)
	if err != nil {
		return err
	}
	obsDir := filepath.Join(dir, cfg.ObservedDir)
	if err := observed.Write(obsDir, files); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Wrote %d observed files to %s\n\n", len(files), obsDir)

	res := validate.Run(dir)
	if err := validate.WriteText(os.Stdout, res, defaultWidth, false); err != nil {
		return err
	}
	if res.Diags.HasErrors() {
		return exitInvalid
	}
	return nil
}

// collectSources reads every selected source "aws" block of dir from AWS.
// Progress and warnings go to stderr.
func collectSources(ctx context.Context, dir string, f syncFlags) (*lang.Config, []observed.File, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cfg, diags := lang.Load(dir)
	var sources []lang.Source
	for _, s := range cfg.Sources {
		if s.Type == sourceTypeAWS && (f.source == "" || s.Name == f.source) {
			sources = append(sources, s)
		}
	}
	if len(sources) == 0 {
		if diags.HasErrors() {
			_ = validate.WriteText(os.Stderr, validate.Result{Config: cfg, Diags: diags}, defaultWidth, false)
		}
		if f.source != "" {
			return cfg, nil, fmt.Errorf("no source \"aws\" %q block in %s", f.source, dir)
		}
		return cfg, nil, fmt.Errorf("no source \"aws\" block in %s; add one, for example:\n\n  source \"aws\" \"prod\" {\n    profile = \"my-readonly\"\n    regions = [\"us-east-1\"]\n  }", dir)
	}

	var files []observed.File
	for _, s := range sources {
		opts := awscollect.Options{
			Profile: s.Body.Attrs[lang.AttrProfile].Str,
			RoleARN: s.Body.Attrs[lang.AttrRoleARN].Str,
			Regions: s.Body.Attrs[lang.AttrRegions].List,
		}
		if f.profile != "" {
			opts.Profile = f.profile
		}
		if f.envCredentials {
			opts.Profile = ""
		}
		if len(f.regions) > 0 {
			opts.Regions = f.regions
		}
		fmt.Fprintf(os.Stderr, "Reading source %q (%s)...\n", s.Name, strings.Join(opts.Regions, ", "))
		clients, err := awscollect.NewClients(ctx, opts)
		if err != nil {
			return cfg, nil, fmt.Errorf("source %q: %w", s.Name, err)
		}
		res, err := awscollect.Collect(ctx, clients)
		if err != nil {
			return cfg, nil, fmt.Errorf("source %q: %w", s.Name, err)
		}
		for _, w := range res.Warnings {
			fmt.Fprintf(os.Stderr, "  warning: could not read %s\n", w)
		}
		files = append(files, res.Files...)
		fmt.Fprintf(os.Stderr, "  account %s: %d files\n", res.Account, len(res.Files))
	}
	return cfg, files, nil
}

// addSyncFlags registers the flags sync and plan --refresh share.
func addSyncFlags(cmd *cobra.Command, f *syncFlags) {
	cmd.Flags().StringVar(&f.source, "source", "", "read only this source block (by name)")
	cmd.Flags().StringVar(&f.profile, "profile", "", "AWS profile to use instead of the source's profile")
	cmd.Flags().BoolVar(&f.envCredentials, "env-credentials", false, "ignore profiles and use the SDK default chain (CI, OIDC)")
	cmd.Flags().StringSliceVar(&f.regions, "region", nil, "regions to read instead of the source's regions")
}
