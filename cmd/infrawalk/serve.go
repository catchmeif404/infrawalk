package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/catchmeif404/infrawalk/internal/serve"
	"github.com/spf13/cobra"
)

const defaultAddr = "127.0.0.1:4310"

func newServeCmd() *cobra.Command {
	var addr string
	var editMode bool
	cmd := &cobra.Command{
		Use:   "serve [dir]",
		Short: "Open the 3D viewer in the browser (read-only unless --edit)",
		Long: "Serves a 3D map of dir: boxes inside boxes (account, VPC, subnet tier, cluster,\n" +
			"service), connections, panels for security groups, roles and notes, and every\n" +
			"target. The page reloads when files change. By default it is read-only: only GET\n" +
			"requests are accepted. By default it listens on 127.0.0.1 only.\n\n" +
			"--edit lets the page change hand-written *.iw files (names, boxes, notes,\n" +
			"connections, plans), never observed files and never the cloud. It works only on\n" +
			"a loopback address and needs the token in the printed address.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := dirArg(args)
			if err != nil {
				return err
			}
			// Refuse a public address before listening on it at all.
			if editMode && !loopbackAddr(addr) {
				return serve.ErrEditNotLocal
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			listener, err := net.Listen("tcp", addr)
			if err != nil && !cmd.Flags().Changed("addr") {
				var fallbackErr error
				listener, fallbackErr = net.Listen("tcp", "127.0.0.1:0")
				if fallbackErr != nil {
					return errors.Join(err, fallbackErr)
				}
				err = nil
			}
			if err != nil {
				return err
			}
			defer listener.Close()
			opt := serve.Options{Edit: editMode}
			if !editMode {
				fmt.Fprintf(os.Stderr, "infrawalk: serving %s at http://%s (Ctrl+C to stop)\n", dir, listener.Addr())
				return serve.Serve(ctx, listener, dir, opt)
			}
			if opt.Token, err = serve.NewToken(); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "infrawalk: serving %s at http://%s/#token=%s (Ctrl+C to stop)\n", dir, listener.Addr(), opt.Token)
			fmt.Fprintln(os.Stderr, "infrawalk: edit mode: the page can change hand-written *.iw files; review them with git diff")
			return serve.Serve(ctx, listener, dir, opt)
		},
	}
	cmd.Flags().StringVar(&addr, "addr", defaultAddr, "address to listen on")
	cmd.Flags().BoolVar(&editMode, "edit", false, "let the page edit hand-written *.iw files (loopback addresses only)")
	return cmd
}

// loopbackAddr reports whether host:port names a loopback address.
func loopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
