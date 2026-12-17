// Package serve is the read-only web viewer: it serves the built viewer, the
// current scene as JSON, and a server-sent event when files change. It
// accepts only GET and HEAD; nothing on the page can change a file.
package serve

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/catchmeif404/infrawalk/internal/view"
	"github.com/hashicorp/hcl/v2"
)

// dist is the built viewer (viewer/ → npm run build).
//
//go:embed all:dist
var dist embed.FS

// API paths.
const (
	PathScene  = "/api/scene"
	PathEvents = "/api/events"
)

// pollEvery is how often the server checks the files for changes.
const pollEvery = time.Second

// eventChange is the SSE event name sent when a file changed.
const eventChange = "change"

// securityHeaders apply to every response.
var securityHeaders = map[string]string{
	"Content-Security-Policy": "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'",
	"X-Content-Type-Options":  "nosniff",
	"Referrer-Policy":         "no-referrer",
}

// Handler serves dir.
func Handler(dir string) (http.Handler, error) {
	assets, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc(PathScene, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(Scene(dir))
	})
	mux.HandleFunc(PathEvents, func(w http.ResponseWriter, r *http.Request) { events(w, r, dir) })
	mux.Handle("/", http.FileServer(http.FS(assets)))
	return readOnly(mux), nil
}

func readOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for k, v := range securityHeaders {
			w.Header().Set(k, v)
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "read-only: edit the *.iw.hcl files or use the MCP server", http.StatusMethodNotAllowed)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Scene validates dir and builds the document the viewer draws. Errors are
// listed in the document instead of failing, so the page can show them.
func Scene(dir string) view.Document {
	res := validate.Run(dir)
	doc := view.Build(filepath.Base(dir), res.Model)
	for _, d := range res.Diags {
		switch d.Severity {
		case hcl.DiagError:
			doc.Errors = append(doc.Errors, diagLine(dir, d))
		case hcl.DiagWarning:
			doc.Warnings++
		}
	}
	return doc
}

func diagLine(dir string, d *hcl.Diagnostic) string {
	if d.Subject == nil {
		return d.Summary + ": " + d.Detail
	}
	name := d.Subject.Filename
	if rel, err := filepath.Rel(dir, name); err == nil {
		name = rel
	}
	return fmt.Sprintf("%s:%d: %s: %s", name, d.Subject.Start.Line, d.Summary, d.Detail)
}

// events sends a "change" event whenever a file in dir or its observed
// directory changes. Polling keeps the server free of OS-specific watchers.
func events(w http.ResponseWriter, r *http.Request, dir string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	last := Fingerprint(dir)
	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()
	tick := time.NewTicker(pollEvery)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			now := Fingerprint(dir)
			if now != last {
				last = now
				fmt.Fprintf(w, "event: %s\ndata: {}\n\n", eventChange)
				flusher.Flush()
			}
		}
	}
}

// Fingerprint summarizes names, sizes and times of the files the map reads.
func Fingerprint(dir string) string {
	var parts []string
	add := func(d string) {
		entries, err := os.ReadDir(d)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), lang.FileSuffix) {
				continue
			}
			if info, err := e.Info(); err == nil {
				parts = append(parts, fmt.Sprintf("%s|%d|%d", filepath.Join(d, e.Name()), info.Size(), info.ModTime().UnixNano()))
			}
		}
	}
	add(dir)
	cfg, _ := lang.Load(dir)
	add(filepath.Join(dir, cfg.ObservedDir))
	sort.Strings(parts)
	return strings.Join(parts, "\n")
}

// Serve serves dir on listener until ctx ends.
func Serve(ctx context.Context, listener net.Listener, dir string) error {
	h, err := Handler(dir)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}
