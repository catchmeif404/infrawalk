package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/pluginrun"
	"github.com/catchmeif404/infrawalk/plugins/railway"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/spf13/cobra"
	"github.com/zclconf/go-cty/cty"
)

func newInitCmd() *cobra.Command {
	var workspace string
	cmd := &cobra.Command{
		Use:   "init railway [dir]",
		Short: "Create a map using your Railway CLI login",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if args[0] != railway.Name {
				return fmt.Errorf("unsupported starter %q; use infrawalk init railway [dir]", args[0])
			}
			dir, err := dirArg(args[1:])
			if err != nil {
				return err
			}
			if err := initRailwayMap(dir, workspace); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Created %s\n", filepath.Join(dir, "infrawalk"+lang.FileSuffix))
			if _, err := pluginrun.Find(railway.Name); err != nil {
				fmt.Fprintln(cmd.ErrOrStderr(), "Railway collector missing. Keep infrawalk-plugin-railway next to infrawalk or install it on PATH.")
			}
			if err := railway.CheckCLILogin(); err != nil {
				fmt.Fprintln(cmd.ErrOrStderr(), err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "From the map folder, run infrawalk sync, then infrawalk serve.")
			fmt.Fprintln(cmd.OutOrStdout(), "For MCP, configure your client to start infrawalk mcp with this map folder.")
			return nil
		},
	}
	cmd.Flags().StringVar(&workspace, "workspace", "", "Railway workspace ID, if your login can access several")
	return cmd
}

func initRailwayMap(dir, workspace string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), lang.FileSuffix) {
			return fmt.Errorf("a map already exists in %s (%s); run infrawalk sync from that folder", dir, entry.Name())
		}
	}
	file := hclwrite.NewEmptyFile()
	source := file.Body().AppendNewBlock("source", []string{railway.Name, railway.Name})
	config := map[string]cty.Value{railway.ConfigAuth: cty.StringVal(railway.AuthCLI)}
	if workspace != "" {
		config[railway.ConfigWorkspace] = cty.StringVal(workspace)
	}
	source.Body().SetAttributeValue("config", cty.ObjectVal(config))

	path := filepath.Join(dir, "infrawalk"+lang.FileSuffix)
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := out.Write(file.Bytes())
	if err := errors.Join(writeErr, out.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}
