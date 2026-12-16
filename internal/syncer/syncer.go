// Package syncer runs `sync`: it reads the source "aws" blocks of a
// directory, collects each account read-only, and replaces the observed files.
// The CLI and the MCP server share it.
package syncer

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	awscollect "github.com/catchmeif404/infrawalk/internal/collect/aws"
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
	"github.com/catchmeif404/infrawalk/internal/validate"
)

// SourceTypeAWS is the only source type sync reads today.
const SourceTypeAWS = "aws"

const textWidth = 80

// Options select sources and override how credentials are found.
type Options struct {
	// Source limits the run to one source block by name.
	Source string
	// Profile replaces the source's profile.
	Profile string
	// EnvCredentials ignores profiles and uses the SDK default chain (CI, OIDC).
	EnvCredentials bool
	// Regions replace the source's regions.
	Regions []string
}

// Sync collects and writes the observed files, then validates dir.
func Sync(ctx context.Context, dir string, o Options, log io.Writer) (validate.Result, error) {
	cfg, files, err := Collect(ctx, dir, o, log)
	if err != nil {
		return validate.Result{}, err
	}
	obsDir := filepath.Join(dir, cfg.ObservedDir)
	if err := observed.Write(obsDir, files); err != nil {
		return validate.Result{}, err
	}
	fmt.Fprintf(log, "Wrote %d observed files to %s\n", len(files), obsDir)
	return validate.Run(dir), nil
}

// Collect reads every selected source "aws" block of dir from AWS, read-only.
// Progress and warnings go to log.
func Collect(ctx context.Context, dir string, f Options, log io.Writer) (*lang.Config, []observed.File, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cfg, diags := lang.Load(dir)
	var sources []lang.Source
	for _, s := range cfg.Sources {
		if s.Type == SourceTypeAWS && (f.Source == "" || s.Name == f.Source) {
			sources = append(sources, s)
		}
	}
	if len(sources) == 0 {
		if diags.HasErrors() {
			_ = validate.WriteText(log, validate.Result{Config: cfg, Diags: diags}, textWidth, false)
		}
		if f.Source != "" {
			return cfg, nil, fmt.Errorf("no source \"aws\" %q block in %s", f.Source, dir)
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
		if f.Profile != "" {
			opts.Profile = f.Profile
		}
		if f.EnvCredentials {
			opts.Profile = ""
		}
		if len(f.Regions) > 0 {
			opts.Regions = f.Regions
		}
		fmt.Fprintf(log, "Reading source %q (%s)...\n", s.Name, strings.Join(opts.Regions, ", "))
		clients, err := awscollect.NewClients(ctx, opts)
		if err != nil {
			return cfg, nil, fmt.Errorf("source %q: %w", s.Name, err)
		}
		res, err := awscollect.Collect(ctx, clients)
		if err != nil {
			return cfg, nil, fmt.Errorf("source %q: %w", s.Name, err)
		}
		for _, w := range res.Warnings {
			fmt.Fprintf(log, "  warning: could not read %s\n", w)
		}
		files = append(files, res.Files...)
		fmt.Fprintf(log, "  account %s: %d files\n", res.Account, len(res.Files))
	}
	return cfg, files, nil
}
