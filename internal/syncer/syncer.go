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
	"github.com/catchmeif404/infrawalk/internal/pluginrun"
	"github.com/catchmeif404/infrawalk/internal/validate"
)

const textWidth = 80

// Options select sources and override how credentials are found.
type Options struct {
	WorkflowDirs []string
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
		if f.Source == "" || s.Name == f.Source {
			sources = append(sources, s)
		}
	}
	if len(sources) == 0 {
		if diags.HasErrors() {
			_ = validate.WriteText(log, validate.Result{Config: cfg, Diags: diags}, textWidth, false)
		}
		if f.Source != "" {
			return cfg, nil, fmt.Errorf("no source block named %q in %s", f.Source, dir)
		}
		return cfg, nil, fmt.Errorf("no source block in %s; add one, for example:\n\n  source \"aws\" \"prod\" {\n    profile = \"my-readonly\"\n    regions = [\"us-east-1\"]\n  }", dir)
	}

	if len(f.WorkflowDirs) > 0 && (len(sources) != 1 || sources[0].Type != lang.SourceTypeAWS) {
		return cfg, nil, fmt.Errorf("--workflows requires a single AWS source; select one with --source")
	}
	var files []observed.File
	for _, s := range sources {
		var (
			got []observed.File
			err error
		)
		if s.Type == lang.SourceTypeAWS {
			got, err = collectAWS(ctx, s, f, log)
		} else {
			got, err = collectPlugin(ctx, s, log)
		}
		if err != nil {
			return cfg, nil, fmt.Errorf("source %s %q: %w", s.Type, s.Name, err)
		}
		files = append(files, got...)
	}
	return cfg, files, nil
}

func collectAWS(ctx context.Context, s lang.Source, f Options, log io.Writer) ([]observed.File, error) {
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
	fmt.Fprintf(log, "Reading source aws %q (%s)...\n", s.Name, strings.Join(opts.Regions, ", "))
	clients, err := awscollect.NewClients(ctx, opts)
	if err != nil {
		return nil, err
	}
	clients.WorkflowDirs = f.WorkflowDirs
	res, err := awscollect.Collect(ctx, clients)
	if err != nil {
		return nil, err
	}
	for _, w := range res.Warnings {
		fmt.Fprintf(log, "  warning: %s\n", w)
	}
	fmt.Fprintf(log, "  account %s: %d files\n", res.Account, len(res.Files))
	return withStatus(res.Files, s, "", res.Account, res.Warnings), nil
}

// collectPlugin runs infrawalk-plugin-<type>. The token stays in the
// environment variable token_env names; infrawalk never reads it.
func collectPlugin(ctx context.Context, s lang.Source, log io.Writer) ([]observed.File, error) {
	fmt.Fprintf(log, "Reading source %s %q with %s%s...\n", s.Type, s.Name, pluginrun.Prefix, s.Type)
	res, err := pluginrun.Collect(ctx, pluginrun.Source{
		Type: s.Type, Name: s.Name,
		TokenEnv: s.Body.Attrs[lang.AttrToken].Str,
		Config:   s.Body.Attrs[lang.AttrConfig].Map,
	}, log)
	if err != nil {
		return nil, err
	}
	for _, w := range res.Warnings {
		fmt.Fprintf(log, "  warning: %s\n", w)
	}
	fmt.Fprintf(log, "  account %s: %d files\n", res.Account, len(res.Files))
	return withStatus(res.Files, s, s.Type, res.Account, res.Warnings), nil
}

// StatusScope names the observed file that records what a sync skipped:
// <account>.sync.iw for AWS, <type>.<account>.sync.iw for a plugin. A sync
// that reads everything writes none, so the stale file is removed with the
// account's other old files.
const StatusScope = "sync"

// withStatus adds a sync_status file when the source skipped parts, so the
// map (validate, the viewer, MCP) shows that it is incomplete instead of the
// gap living only in this run's log.
func withStatus(files []observed.File, s lang.Source, provider, account string, warnings []string) []observed.File {
	if len(warnings) == 0 {
		return files
	}
	accountID := account
	for _, f := range files {
		for _, b := range f.Blocks {
			if b.Kind == lang.KindAccount {
				accountID = b.Label
			}
		}
	}
	var attrs []observed.Attr
	attrs = observed.Str(attrs, lang.AttrSourceType, s.Type)
	attrs = observed.Str(attrs, lang.AttrAccount, accountID)
	attrs = observed.List(attrs, lang.AttrSkipped, warnings)
	status := observed.File{Provider: provider, Account: account, Scope: StatusScope,
		Blocks: []observed.Block{{Kind: lang.Kind(lang.BlockSyncStatus), Label: s.Name, Attrs: attrs}}}
	return append(files, status)
}
