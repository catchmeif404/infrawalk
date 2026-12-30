// Package serve is the web viewer: it serves the built viewer, the current
// scene as JSON, and a server-sent event when files change. By default it is
// read-only (GET and HEAD only). Started with Options.Edit, it also accepts
// POST /api/edit, which changes hand-written *.iw files through package edit
// and POST /api/github for user-initiated private map storage. See SECURITY.md.
package serve

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/catchmeif404/infrawalk/internal/edit"
	"github.com/catchmeif404/infrawalk/internal/githubmap"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/live"
	"github.com/catchmeif404/infrawalk/internal/space"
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
	PathEdit   = "/api/edit"
	// PathLive exists only when the server was started with observations.
	PathLive = "/api/live"
)

// HeaderToken carries the edit token. A header of our own also means a page
// on another site cannot send the request without a CORS preflight, which
// this server never allows.
const HeaderToken = "X-Infrawalk-Token"

// QueryToken carries the edit token where a header cannot be set: the
// viewer's EventSource for /api/events.
const QueryToken = "token"

// OpUndo puts back the files the last edit of this run changed.
const OpUndo edit.OpKind = "undo"

// Work space edits (docs/SPACES.md), handled here rather than in package edit.
const (
	OpNewSpace    edit.OpKind = "new_space"
	OpSpaceTitle  edit.OpKind = "space_title"
	OpDeleteSpace edit.OpKind = "delete_space"
)

// maxUndo is how many edits of one run can be undone.
const maxUndo = 50

// maxEditBody is the largest edit request accepted.
const maxEditBody = 64 << 10

const pathGitHub = "/api/github"

// contentJSON is the only body type /api/edit accepts.
const contentJSON = "application/json"

// Options says how the server runs.
type Options struct {
	github githubmap.API
	mount  func(string) (string, error)
	root   string
	local  bool
	// Edit turns on POST /api/edit and /api/github. It needs Token and a loopback listener.
	Edit bool
	// Token must be sent in HeaderToken with every edit.
	Token string
	// Hosts are the Host header values the server answers to; empty allows
	// any. Serve fills it for a loopback listener, which stops another site
	// from reaching the map through DNS rebinding.
	Hosts []string
	// Live holds runtime observations to show over the map (docs/LIVE.md).
	Live *live.Store
}

// NewToken makes a random edit token for one run.
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ErrEditNotLocal is returned when edit mode is asked for on an address other
// machines can reach.
var ErrEditNotLocal = errors.New("--edit works only on a loopback address (127.0.0.1, ::1 or localhost)")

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

// Local setup details are never included for a non-loopback listener.
type mcpConfig struct {
	Command   string `json:"command"`
	Directory string `json:"directory"`
}

type sceneResponse struct {
	MCP *mcpConfig `json:"mcp,omitempty"`
	view.Document
	// Editable is true when the server was started with --edit.
	Editable bool `json:"editable"`
	// Live is true when GET /api/live returns observations for this map.
	Live bool `json:"live,omitempty"`
	// Version identifies the map files the scene was built from; edits send
	// it back so a file changed elsewhere in the meantime is not overwritten.
	Version string `json:"version"`
}

// Handler serves dir.
func Handler(dir string, opt Options) (http.Handler, error) {
	if opt.Edit && opt.Token == "" {
		return nil, errors.New("edit mode needs a token")
	}
	// Each imported revision has an independent editor, SSE stream and undo stack.
	if opt.Edit && opt.mount == nil {
		sites := http.NewServeMux()
		opt.root = dir
		opt.mount = func(folder string) (string, error) {
			// Observations belong to the map the server was started with.
			childOpt := opt
			childOpt.Live = nil
			child, err := Handler(folder, childOpt)
			if err != nil {
				return "", err
			}
			path := "/github/" + filepath.Base(folder)
			sites.Handle(path+"/", http.StripPrefix(path, child))
			return path + "/", nil
		}
		main, err := Handler(dir, opt)
		if err != nil {
			return nil, err
		}
		sites.Handle("/", main)
		return sites, nil
	}
	assets, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil, err
	}
	var config *mcpConfig
	if opt.local {
		executable, err := os.Executable()
		if err != nil {
			return nil, err
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		config = &mcpConfig{Command: executable, Directory: abs}
	}
	mux := http.NewServeMux()
	mux.HandleFunc(PathScene, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentJSON)
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(sceneResponse{MCP: config, Document: Scene(dir), Editable: opt.Edit, Live: opt.Live != nil, Version: Version(dir)})
	})
	if opt.Live != nil {
		mux.Handle(PathLive, newLiveHandler(dir, opt.Live))
	}
	mux.HandleFunc(PathEvents, func(w http.ResponseWriter, r *http.Request) { events(w, r, dir) })
	if opt.Edit {
		e := &editor{dir: dir, token: opt.Token}
		mux.Handle(PathEdit, e)
		if opt.github == nil {
			opt.github = githubmap.GitHub
		}
		mux.HandleFunc(pathGitHub, func(w http.ResponseWriter, r *http.Request) {
			if !e.authorized(w, r) {
				return
			}
			var req githubmap.Request
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxEditBody))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, errorResponse{Error: "bad_request"})
				return
			}
			if req.Action == "push" {
				e.mu.Lock()
				defer e.mu.Unlock()
			}
			result, err := opt.github.Run(r.Context(), dir, opt.root, req)
			if err == nil && result.Directory != "" {
				result.Open, err = opt.mount(result.Directory)
			}
			if err != nil {
				writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, result)
		})
	}
	mux.Handle("/", http.FileServer(http.FS(assets)))
	return guard(mux, opt), nil
}

// guard sets the security headers, checks the Host header and lets through
// only GET and HEAD, plus the two authenticated POST handlers in edit mode.
func guard(next http.Handler, opt Options) http.Handler {
	hosts := map[string]bool{}
	for _, h := range opt.Hosts {
		hosts[strings.ToLower(h)] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for k, v := range securityHeaders {
			w.Header().Set(k, v)
		}
		if len(hosts) > 0 && !hosts[strings.ToLower(r.Host)] {
			http.Error(w, "unexpected Host header", http.StatusForbidden)
			return
		}
		// In edit mode the map itself needs the token too, so another user
		// of the same machine cannot read it. The page and its assets do not:
		// they hold nothing about the map.
		if opt.Edit && (r.URL.Path == PathScene || r.URL.Path == PathEvents || r.URL.Path == PathLive) && !tokenOK(r, opt.Token) {
			writeJSON(w, http.StatusForbidden, errorResponse{Error: "missing or wrong edit token: open the address infrawalk serve --edit printed"})
			return
		}
		editing := opt.Edit && (r.URL.Path == PathEdit || r.URL.Path == pathGitHub)
		if editing && r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "send edits with POST", http.StatusMethodNotAllowed)
			return
		}
		if !editing && r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "read-only: edit the *.iw files, use the MCP server, or start infrawalk serve --edit", http.StatusMethodNotAllowed)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// tokenOK checks the edit token in the header, or in the query for EventSource.
func tokenOK(r *http.Request, token string) bool {
	got := r.Header.Get(HeaderToken)
	if got == "" {
		got = r.URL.Query().Get(QueryToken)
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1
}

// editor applies edits one at a time and remembers what each changed.
type editor struct {
	dir   string
	token string
	mu    sync.Mutex
	// undo holds the hand-written files each edit changed, newest last.
	undo []change
	// start is the hand-written files as they were before the first edit.
	start map[string][]byte
}

// change is one edit's files: their content before and after it. A nil
// before means the edit created the file.
type change struct {
	before, after map[string][]byte
}

// editRequest is the body of POST /api/edit: an edit.Op and the version of the
// map the page was showing.
type editRequest struct {
	Version string `json:"version"`
	// Space makes the edit in spaces/<Space>/ instead of the current map.
	Space string `json:"space"`
	// From is how new_space starts: current, empty or target:<name>.
	From string `json:"from"`
	edit.Op
}

type editResponse struct {
	edit.Result
	Message string `json:"message"`
	Version string `json:"version"`
	// Changed lists the hand-written files that differ from when the first
	// edit of this run started.
	Changed []string `json:"changed"`
	// Undo is how many edits can still be undone.
	Undo int `json:"undo"`
}

type errorResponse struct {
	Error   string `json:"error"`
	Version string `json:"version,omitempty"`
}

func (e *editor) authorized(w http.ResponseWriter, r *http.Request) bool {
	if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
		writeJSON(w, http.StatusForbidden, errorResponse{Error: "edits are accepted only from this page"})
		return false
	}
	if r.Header.Get(HeaderToken) == "" || !tokenOK(r, e.token) {
		writeJSON(w, http.StatusForbidden, errorResponse{Error: "missing or wrong edit token: open the address infrawalk serve --edit printed"})
		return false
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), contentJSON) {
		writeJSON(w, http.StatusUnsupportedMediaType, errorResponse{Error: "send the edit as " + contentJSON})
		return false
	}
	return true
}

func (e *editor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !e.authorized(w, r) {
		return
	}
	var req editRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxEditBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeJSON(w, http.StatusRequestEntityTooLarge, errorResponse{Error: "edit is larger than " + strconv.Itoa(maxEditBody) + " bytes"})
			return
		}
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "not a valid edit: " + err.Error()})
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if now := Version(e.dir); req.Version != now {
		writeJSON(w, http.StatusConflict, errorResponse{Error: "the map files changed since the page loaded; reload and try again", Version: now})
		return
	}
	before := handWritten(e.dir)
	if e.start == nil {
		e.start = before
	}
	if req.Op.Op == OpUndo {
		e.undoLast(w)
		return
	}
	res, u, err := e.do(req)
	if err != nil {
		status := http.StatusUnprocessableEntity
		switch {
		case errors.Is(err, edit.ErrUnknownOp):
			status = http.StatusBadRequest
		case errors.Is(err, edit.ErrChanged):
			status = http.StatusConflict
		}
		writeJSON(w, status, errorResponse{Error: err.Error(), Version: Version(e.dir)})
		return
	}
	if c := diff(before, handWritten(e.dir)); len(c.after) > 0 {
		e.undo = append(e.undo, c)
		if len(e.undo) > maxUndo {
			e.undo = e.undo[1:]
		}
	}
	message := edit.Describe(res, u)
	if req.Op.Op == OpNewSpace || req.Op.Op == OpSpaceTitle || req.Op.Op == OpDeleteSpace {
		message = res.File
		res.File = ""
	}
	e.reply(w, message, res)
}

// do runs one edit: a work space edit, or an edit in the current map or in a
// space's folder.
func (e *editor) do(req editRequest) (edit.Result, edit.Upsert, error) {
	switch req.Op.Op {
	case OpNewSpace:
		info, err := space.Create(e.dir, req.Op.Title, req.From)
		return edit.Result{File: "created space " + info.Name}, edit.Upsert{}, err
	case OpSpaceTitle:
		err := space.Rename(e.dir, req.Space, req.Op.Title)
		return edit.Result{File: "renamed space " + req.Space}, edit.Upsert{}, err
	case OpDeleteSpace:
		err := space.Delete(e.dir, req.Space)
		return edit.Result{File: "deleted space " + req.Space}, edit.Upsert{}, err
	}
	dir := e.dir
	if req.Space != "" {
		d, err := space.Existing(e.dir, req.Space)
		if err != nil {
			return edit.Result{}, edit.Upsert{}, err
		}
		dir = d
	}
	return edit.DoOp(dir, req.Op)
}

func (e *editor) reply(w http.ResponseWriter, message string, res edit.Result) {
	writeJSON(w, http.StatusOK, editResponse{Result: res, Message: message, Version: Version(e.dir), Changed: e.changed(), Undo: len(e.undo)})
}

// undoLast puts back the files of the newest edit, if nobody changed them since.
func (e *editor) undoLast(w http.ResponseWriter) {
	if len(e.undo) == 0 {
		writeJSON(w, http.StatusConflict, errorResponse{Error: "nothing to undo", Version: Version(e.dir)})
		return
	}
	last := e.undo[len(e.undo)-1]
	now := handWritten(e.dir)
	for name, after := range last.after {
		if string(now[name]) != string(after) {
			writeJSON(w, http.StatusConflict, errorResponse{Error: name + " changed after that edit; undo it in your editor or with git", Version: Version(e.dir)})
			return
		}
	}
	var names []string
	for name, before := range last.before {
		path := filepath.Join(e.dir, name)
		var err error
		if before == nil {
			err = os.Remove(path)
			// A space folder left empty by the undo goes too.
			if parent := filepath.Dir(path); err == nil && filepath.Dir(parent) == filepath.Join(e.dir, space.Dir) {
				if rest, _ := os.ReadDir(parent); len(rest) == 0 {
					_ = os.Remove(parent)
				}
			}
		} else {
			if err = os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
				err = os.WriteFile(path, before, 0o644)
			}
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errorResponse{Error: err.Error(), Version: Version(e.dir)})
			return
		}
		names = append(names, name)
	}
	sort.Strings(names)
	e.undo = e.undo[:len(e.undo)-1]
	e.reply(w, "undid the last edit in "+strings.Join(names, ", "), edit.Result{File: strings.Join(names, ", ")})
}

// changed lists hand-written files that differ from the start of this run.
func (e *editor) changed() []string {
	out := []string{}
	if e.start == nil {
		return out
	}
	c := diff(e.start, handWritten(e.dir))
	for name := range c.after {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// handWritten reads the hand-written map files: those directly in dir and
// those of every work space, keyed by their path relative to dir.
func handWritten(dir string) map[string][]byte {
	out := map[string][]byte{}
	read := func(rel string) {
		entries, err := os.ReadDir(filepath.Join(dir, rel))
		if err != nil {
			return
		}
		for _, en := range entries {
			if en.IsDir() || !lang.IsMapFile(en.Name()) {
				continue
			}
			if b, err := os.ReadFile(filepath.Join(dir, rel, en.Name())); err == nil {
				out[filepath.Join(rel, en.Name())] = b
			}
		}
	}
	read("")
	if spaces, err := os.ReadDir(filepath.Join(dir, space.Dir)); err == nil {
		for _, sp := range spaces {
			if sp.IsDir() {
				read(filepath.Join(space.Dir, sp.Name()))
			}
		}
	}
	return out
}

// diff keeps the files that differ between two reads; a file missing from
// after is recorded with a nil after.
func diff(before, after map[string][]byte) change {
	c := change{before: map[string][]byte{}, after: map[string][]byte{}}
	for name, a := range after {
		if b, ok := before[name]; !ok || string(b) != string(a) {
			c.before[name] = before[name]
			c.after[name] = a
		}
	}
	for name, b := range before {
		if _, ok := after[name]; !ok {
			c.before[name] = b
			c.after[name] = nil
		}
	}
	return c
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", contentJSON)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Scene validates dir and builds the document the viewer draws. Errors are
// listed in the document instead of failing, so the page can show them.
func Scene(dir string) view.Document {
	res := validate.Run(dir)
	title := filepath.Base(dir)
	if res.Config != nil && res.Config.Title != "" {
		title = res.Config.Title
	}
	doc := view.Build(title, res.Model)
	for _, info := range space.List(dir) {
		sdir, _ := space.Path(dir, info.Name)
		sres := validate.Run(sdir)
		meta := view.SpaceMeta{Name: info.Name, Title: info.Title, Description: info.Description, Compare: info.BasedOnCurrent}
		for _, d := range sres.Diags {
			if d.Severity == hcl.DiagError {
				meta.Errors = append(meta.Errors, diagLine(sdir, d))
			}
		}
		doc.Spaces = append(doc.Spaces, view.BuildSpace(meta, res.Model, sres.Model))
	}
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

// Version hashes the names and contents of the files the map reads.
func Version(dir string) string {
	h := sha256.New()
	for _, path := range mapFiles(dir) {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		fmt.Fprintf(h, "%s\x00%d\x00", path, len(b))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// mapFiles lists the map files in dir and its observed directory, sorted.
func mapFiles(dir string) []string {
	var out []string
	add := func(d string) {
		entries, err := os.ReadDir(d)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !e.IsDir() && lang.IsMapFile(e.Name()) {
				out = append(out, filepath.Join(d, e.Name()))
			}
		}
	}
	add(dir)
	cfg, _ := lang.Load(dir)
	add(filepath.Join(dir, cfg.ObservedDir))
	for _, s := range space.List(dir) {
		add(filepath.Join(dir, space.Dir, s.Name))
	}
	sort.Strings(out)
	return out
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
			if e.IsDir() || !lang.IsMapFile(e.Name()) {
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
	if spaces, err := os.ReadDir(filepath.Join(dir, space.Dir)); err == nil {
		for _, e := range spaces {
			if e.IsDir() {
				parts = append(parts, "space|"+e.Name())
				add(filepath.Join(dir, space.Dir, e.Name()))
			}
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, "\n")
}

// LoopbackHosts are the Host header values a browser sends for a server on a
// loopback address at port.
func LoopbackHosts(port int) []string {
	p := strconv.Itoa(port)
	return []string{"127.0.0.1:" + p, "localhost:" + p, "[::1]:" + p}
}

// isLoopback reports whether addr is a loopback TCP address.
func isLoopback(addr net.Addr) (int, bool) {
	tcp, ok := addr.(*net.TCPAddr)
	if !ok {
		return 0, false
	}
	return tcp.Port, tcp.IP.IsLoopback()
}

// Serve serves dir on listener until ctx ends. On a loopback listener only
// loopback Host headers are answered; edit mode needs a loopback listener.
func Serve(ctx context.Context, listener net.Listener, dir string, opt Options) error {
	port, local := isLoopback(listener.Addr())
	opt.local = local
	if opt.Edit && !local {
		return ErrEditNotLocal
	}
	if local && len(opt.Hosts) == 0 {
		opt.Hosts = LoopbackHosts(port)
	}
	h, err := Handler(dir, opt)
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
