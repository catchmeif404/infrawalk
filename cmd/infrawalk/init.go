package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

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
		Use:   "init [dir]",
		Short: "Create a map folder and its initial infrawalk.iw file",
		Long:  "Create a blank map in dir (the current directory by default). Use init railway [dir] to include a Railway source.",
		Example: "  infrawalk init aws-map\n" +
			"  infrawalk init railway my-railway-map",
		Args: cobra.MaximumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			withRailway := len(args) > 0 && args[0] == railway.Name
			if withRailway {
				args = args[1:]
			} else if len(args) > 1 || cmd.Flags().Changed("workspace") {
				return fmt.Errorf("use infrawalk init [dir] or infrawalk init railway [dir] [--workspace id]")
			}
			dir, err := dirArg(args)
			if err != nil {
				return err
			}
			file, err := initMap(dir, withRailway, workspace)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Created %s\n", file)
			if !withRailway {
				fmt.Fprintln(cmd.OutOrStdout(), "From the map folder, edit infrawalk.iw, then run infrawalk validate or infrawalk serve.")
				return nil
			}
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

func initMap(dir string, withRailway bool, workspace string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if !entry.IsDir() && lang.IsMapFile(entry.Name()) {
			return "", fmt.Errorf("a map already exists in %s (%s)", dir, entry.Name())
		}
	}
	file := hclwrite.NewEmptyFile()
	if withRailway {
		source := file.Body().AppendNewBlock("source", []string{railway.Name, railway.Name})
		config := map[string]cty.Value{railway.ConfigAuth: cty.StringVal(railway.AuthCLI)}
		if workspace != "" {
			config[railway.ConfigWorkspace] = cty.StringVal(workspace)
		}
		source.Body().SetAttributeValue("config", cty.ObjectVal(config))
	} else {
		file.Body().AppendNewBlock("infrawalk", nil).Body().
			SetAttributeValue("observed_dir", cty.StringVal(lang.DefaultObservedDir))
	}

	path := filepath.Join(dir, "infrawalk"+lang.FileSuffix)
	return path, writeNewMapFile(path, file.Bytes())
}

func writeNewMapFile(path string, contents []byte) error {
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := out.Write(contents)
	if err := errors.Join(writeErr, out.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}
