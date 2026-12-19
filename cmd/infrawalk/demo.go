package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/catchmeif404/infrawalk/examples"
	"github.com/catchmeif404/infrawalk/internal/serve"
	"github.com/spf13/cobra"
)

func newDemoCmd() *cobra.Command {
	var noOpen bool
	cmd := &cobra.Command{
		Use:   "demo",
		Short: "Explore the built-in store map without cloud credentials",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			dir, err := os.MkdirTemp("", "infrawalk-demo-*")
			if err != nil {
				return err
			}
			defer os.RemoveAll(dir)
			if err := examples.CopyDemo(dir); err != nil {
				return err
			}
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				return err
			}
			defer listener.Close()
			url := "http://" + listener.Addr().String() + "/"
			fmt.Fprintf(cmd.ErrOrStderr(), "infrawalk: demo at %s (Ctrl+C to stop)\n", url)
			if !noOpen {
				go func() {
					var open *exec.Cmd
					switch runtime.GOOS {
					case "darwin":
						open = exec.CommandContext(ctx, "open", url)
					case "windows":
						open = exec.CommandContext(ctx, "rundll32.exe", "url.dll,FileProtocolHandler", url)
					default:
						open = exec.CommandContext(ctx, "xdg-open", url)
					}
					if err := open.Run(); err != nil && ctx.Err() == nil {
						fmt.Fprintln(cmd.ErrOrStderr(), "Open the printed URL in your browser.")
					}
				}()
			}
			return serve.Serve(ctx, listener, dir, serve.Options{})
		},
	}
	cmd.Flags().BoolVar(&noOpen, "no-open", false, "print the local URL without launching a browser")
	return cmd
}
