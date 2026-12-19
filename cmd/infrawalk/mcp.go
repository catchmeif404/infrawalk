package main

import (
	"os"

	"github.com/catchmeif404/infrawalk/internal/mcpserver"
	"github.com/spf13/cobra"
)

func newMCPCmd() *cobra.Command {
	var readOnly bool
	cmd := &cobra.Command{
		Use:   "mcp [dir]",
		Short: "Run the MCP server (stdio) so an AI can read the map, edit files and sync",
		Long: "Starts an MCP server on stdin/stdout for dir. Tools: overview, list_resources,\n" +
			"get_resource, validate, plan, sync, annotate, add_note, connect, upsert_block, remove_block,\n" +
			"add_move. Edits keep comments, refuse secret values and are undone when they would\n" +
			"break validation; observed files are written only by sync. Prompt complete_map asks the\n" +
			"AI to name, place and connect the resources sync only listed, from config, IaC and docs.\n\n" +
			"  claude mcp add infrawalk -- infrawalk mcp /path/to/your/map",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := dirArg(args)
			if err != nil {
				return err
			}
			if readOnly {
				return mcpserver.RunReadOnly(ctxOf(cmd), dir, version, os.Stderr)
			}
			return mcpserver.Run(ctxOf(cmd), dir, version, os.Stderr)
		},
	}
	cmd.Flags().BoolVar(&readOnly, "read-only", false, "expose only local inspection tools; disable edits, sync and cloud refresh")
	return cmd
}
