package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/catchmeif404/infrawalk/internal/serve"
	"github.com/spf13/cobra"
)

const defaultAddr = "127.0.0.1:4310"

func newServeCmd() *cobra.Command {
	var addr string
	cmd := &cobra.Command{
		Use:   "serve [dir]",
		Short: "Open the read-only 3D viewer in the browser",
		Long: "Serves a 3D map of dir: boxes inside boxes (account, VPC, subnet tier, cluster,\n" +
			"service), connections, panels for security groups, roles and notes, and every\n" +
			"target. The page reloads when files change. It is read-only: only GET requests\n" +
			"are accepted. By default it listens on 127.0.0.1 only.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := dirArg(args)
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			fmt.Fprintf(os.Stderr, "infrawalk: serving %s at http://%s (Ctrl+C to stop)\n", dir, addr)
			return serve.ListenAndServe(ctx, addr, dir)
		},
	}
	cmd.Flags().StringVar(&addr, "addr", defaultAddr, "address to listen on")
	return cmd
}
