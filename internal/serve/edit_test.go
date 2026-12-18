package serve

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/catchmeif404/infrawalk/internal/testutil"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/catchmeif404/infrawalk/internal/edit"
	"github.com/catchmeif404/infrawalk/internal/view"
)

const testToken = "test-token-0123456789"

// fakeAccessKey looks like an AWS access key ID; it is put together at run
// time so secret scanners do not flag the test source.
var fakeAccessKey = "AKIA" + "ABCDEFGHIJKLMNOP"

// copyDemo copies examples/demo to a temporary directory.
func copyDemo(t *testing.T) string {
	t.Helper()
	return testutil.Demo(t)
}

// editServer serves a copy of the demo in edit mode on a loopback port, with
// the Host check Serve would set up.
func editServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	dir := copyDemo(t)
	srv := httptest.NewUnstartedServer(nil)
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	h, err := Handler(dir, Options{Edit: true, Token: testToken, Hosts: LoopbackHosts(port)})
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = h
	srv.Start()
	t.Cleanup(srv.Close)
	return srv, dir
}

type sceneDoc struct {
	view.Document
	Editable bool   `json:"editable"`
	Version  string `json:"version"`
}

func getScene(t *testing.T, srv *httptest.Server) sceneDoc {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, srv.URL+PathScene, nil)
	req.Header.Set(HeaderToken, testToken)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("scene: %s", res.Status)
	}
	var doc sceneDoc
	if err := json.NewDecoder(res.Body).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// post sends an edit; mutate may change the request before it goes out.
func post(t *testing.T, srv *httptest.Server, body any, mutate func(*http.Request)) (int, map[string]any) {
	t.Helper()
	var raw []byte
	switch b := body.(type) {
	case []byte:
		raw = b
	default:
		raw, _ = json.Marshal(b)
	}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+PathEdit, bytes.NewReader(raw))
	req.Header.Set("Content-Type", contentJSON)
	req.Header.Set(HeaderToken, testToken)
	if mutate != nil {
		mutate(req)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	b, _ := io.ReadAll(res.Body)
	_ = json.Unmarshal(b, &out)
	return res.StatusCode, out
}

type editBody struct {
	Version string `json:"version"`
	edit.Op
}

// snapshot reads every file under dir, to show what an edit changed.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(path)
			rel, _ := filepath.Rel(dir, path)
			out[rel] = string(b)
		}
		return nil
	})
	return out
}

func changed(before, after map[string]string) []string {
	var out []string
	for k, v := range after {
		if before[k] != v {
			out = append(out, k)
		}
	}
	for k := range before {
		if _, ok := after[k]; !ok {
			out = append(out, k)
		}
	}
	return out
}

func TestEditRefusesUnsafeRequests(t *testing.T) {
	srv, dir := editServer(t)
	doc := getScene(t, srv)
	if !doc.Editable || doc.Version == "" {
		t.Fatalf("scene editable=%v version=%q", doc.Editable, doc.Version)
	}
	ok := editBody{Version: doc.Version, Op: edit.Op{Op: edit.OpTitle, Key: "service.api", Title: "Store API v2"}}
	before := snapshot(t, dir)
	cases := []struct {
		name   string
		body   any
		mutate func(*http.Request)
		want   int
	}{
		{"no token", ok, func(r *http.Request) { r.Header.Del(HeaderToken) }, http.StatusForbidden},
		{"wrong token", ok, func(r *http.Request) { r.Header.Set(HeaderToken, "nope") }, http.StatusForbidden},
		{"other host (DNS rebinding)", ok, func(r *http.Request) { r.Host = "evil.example" }, http.StatusForbidden},
		{"other origin", ok, func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }, http.StatusForbidden},
		{"form post", ok, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }, http.StatusUnsupportedMediaType},
		{"too big", []byte(`{"version":"` + strings.Repeat("x", maxEditBody) + `"}`), nil, http.StatusRequestEntityTooLarge},
		{"unknown field", []byte(`{"version":"` + doc.Version + `","op":"title","key":"service.api","path":"../x"}`), nil, http.StatusBadRequest},
		{"unknown op", editBody{Version: doc.Version, Op: edit.Op{Op: "upsert_block"}}, nil, http.StatusBadRequest},
		{"stale version", editBody{Version: "0000", Op: ok.Op}, nil, http.StatusConflict},
		{"secret value", editBody{Version: doc.Version, Op: edit.Op{Op: edit.OpNote, Key: "service.api", Text: "key " + fakeAccessKey}}, nil, http.StatusUnprocessableEntity},
		{"breaks validation", editBody{Version: doc.Version, Op: edit.Op{Op: edit.OpPlace, Key: "service.api", In: "vpc.main"}}, nil, http.StatusUnprocessableEntity},
	}
	for _, c := range cases {
		if got, body := post(t, srv, c.body, c.mutate); got != c.want {
			t.Errorf("%s: status %d, want %d (%v)", c.name, got, c.want, body)
		}
	}
	if diff := changed(before, snapshot(t, dir)); len(diff) > 0 {
		t.Errorf("refused edits changed files: %v", diff)
	}
	// Reads need a loopback Host, and in edit mode the token too, so neither
	// another site nor another user of the machine can read the map.
	for _, c := range []struct {
		name, path string
		mutate     func(*http.Request)
		want       int
	}{
		{"other host", PathScene, func(r *http.Request) { r.Host = "evil.example"; r.Header.Set(HeaderToken, testToken) }, http.StatusForbidden},
		{"scene without token", PathScene, func(*http.Request) {}, http.StatusForbidden},
		{"events without token", PathEvents, func(*http.Request) {}, http.StatusForbidden},
		{"page without token", "/", func(*http.Request) {}, http.StatusOK},
	} {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+c.path, nil)
		c.mutate(req)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != c.want {
			t.Errorf("%s: %s, want %d", c.name, res.Status, c.want)
		}
	}
}

func TestEditUndo(t *testing.T) {
	srv, dir := editServer(t)
	before := snapshot(t, dir)
	version := getScene(t, srv).Version
	send := func(op edit.Op, want int) map[string]any {
		t.Helper()
		status, body := post(t, srv, editBody{Version: version, Op: op}, nil)
		if status != want {
			t.Fatalf("%s: status %d, want %d: %v", op.Op, status, want, body)
		}
		if v, _ := body["version"].(string); v != "" {
			version = v
		}
		return body
	}
	send(edit.Op{Op: OpUndo}, http.StatusConflict) // nothing yet
	send(edit.Op{Op: edit.OpTitle, Key: "service.api", Title: "Renamed"}, http.StatusOK)
	body := send(edit.Op{Op: edit.OpNote, Key: "service.api", Text: "new note"}, http.StatusOK)
	if got := body["changed"].([]any); len(got) != 2 || body["undo"].(float64) != 2 {
		t.Fatalf("after two edits: changed=%v undo=%v", got, body["undo"])
	}
	send(edit.Op{Op: OpUndo}, http.StatusOK)
	body = send(edit.Op{Op: OpUndo}, http.StatusOK)
	if got := body["changed"].([]any); len(got) != 0 {
		t.Errorf("after undoing both: changed=%v", got)
	}
	if diff := changed(before, snapshot(t, dir)); len(diff) > 0 {
		t.Errorf("undo left files changed: %v", diff)
	}
	// An edit undone after someone else changed the file is refused.
	send(edit.Op{Op: edit.OpTitle, Key: "service.api", Title: "Again"}, http.StatusOK)
	store := filepath.Join(dir, "store.iw")
	b, _ := os.ReadFile(store)
	if err := os.WriteFile(store, append(b, []byte("\n# edited by hand\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	version = getScene(t, srv).Version
	send(edit.Op{Op: OpUndo}, http.StatusConflict)
}

func TestEditWritesHandWrittenFilesOnly(t *testing.T) {
	srv, dir := editServer(t)
	doc := getScene(t, srv)
	version := doc.Version
	send := func(op edit.Op) map[string]any {
		t.Helper()
		status, body := post(t, srv, editBody{Version: version, Op: op}, nil)
		if status != http.StatusOK {
			t.Fatalf("%s: status %d: %v", op.Op, status, body)
		}
		next, _ := body["version"].(string)
		if next == "" || next == version {
			t.Fatalf("%s: version did not change", op.Op)
		}
		version = next
		return body
	}
	observedBefore := snapshot(t, filepath.Join(dir, "observed"))

	// A named resource: the title changes in its own file, comments stay.
	send(edit.Op{Op: edit.OpTitle, Key: "service.api", Title: "Store API v2"})
	store, _ := os.ReadFile(filepath.Join(dir, "store.iw"))
	if !strings.Contains(string(store), `"Store API v2"`) || !strings.Contains(string(store), "# Names, groups and notes") {
		t.Errorf("store.iw after title edit:\n%s", store)
	}

	// A resource only sync knows gets a new block with its id.
	var observedKey, observedID string
	for _, n := range doc.Current.Nodes {
		if n.Origin == "observed" && n.ID != "" && observedKey == "" {
			observedKey, observedID = n.Key, n.ID
		}
	}
	if observedKey == "" {
		t.Fatal("demo has no resource only sync knows")
	}
	body := send(edit.Op{Op: edit.OpTitle, Key: observedKey, Title: "Named from the page"})
	file, _ := body["file"].(string)
	written, _ := os.ReadFile(filepath.Join(dir, file))
	if !strings.Contains(string(written), observedID) || !strings.Contains(string(written), "Named from the page") {
		t.Errorf("%s after naming %s:\n%s", file, observedKey, written)
	}

	// A note, then a connection there and back.
	send(edit.Op{Op: edit.OpNote, Key: "service.api", Text: "Edited from the page."})
	body = send(edit.Op{Op: edit.OpConnect, Key: "service.api", To: "service.web", Kind: "http", Note: "web calls the API"})
	if !strings.Contains(body["message"].(string), "created connection") {
		t.Errorf("connect message: %v", body["message"])
	}
	name := strings.Fields(body["message"].(string))[2]
	send(edit.Op{Op: edit.OpRemoveConnection, Name: name})

	// A move inside the target, to a box that exists only there.
	send(edit.Op{Op: edit.OpMove, Target: "split-batch", Key: "service.web", In: "cluster.batch"})

	if diff := changed(observedBefore, snapshot(t, filepath.Join(dir, "observed"))); len(diff) > 0 {
		t.Errorf("edits changed observed files: %v", diff)
	}
	if doc := getScene(t, srv); len(doc.Errors) > 0 {
		t.Errorf("map no longer validates: %v", doc.Errors)
	}
}

// fakeListener has an address other machines can reach.
type fakeListener struct{ net.Listener }

func (fakeListener) Addr() net.Addr { return &net.TCPAddr{IP: net.ParseIP("192.0.2.10"), Port: 4310} }

func TestEditNeedsLoopback(t *testing.T) {
	err := Serve(t.Context(), fakeListener{}, copyDemo(t), Options{Edit: true, Token: testToken})
	if !errors.Is(err, ErrEditNotLocal) {
		t.Fatalf("Serve on a public address with --edit: %v, want ErrEditNotLocal", err)
	}
	if _, err := Handler(t.TempDir(), Options{Edit: true}); err == nil {
		t.Error("edit mode without a token was accepted")
	}
}

type spaceBody struct {
	Version string `json:"version"`
	Space   string `json:"space,omitempty"`
	From    string `json:"from,omitempty"`
	edit.Op
}

func TestSpacesOverTheAPI(t *testing.T) {
	srv, dir := editServer(t)
	version := getScene(t, srv).Version
	send := func(b spaceBody, want int) map[string]any {
		t.Helper()
		b.Version = version
		status, body := post(t, srv, b, nil)
		if status != want {
			t.Fatalf("%s: status %d, want %d: %v", b.Op.Op, status, want, body)
		}
		if v, _ := body["version"].(string); v != "" {
			version = v
		}
		return body
	}
	body := send(spaceBody{From: "current", Op: edit.Op{Op: OpNewSpace, Title: "Cost cut"}}, http.StatusOK)
	if body["message"] != "created space cost-cut" {
		t.Fatalf("new space: %v", body)
	}
	doc := getScene(t, srv)
	if len(doc.Spaces) != 1 || doc.Spaces[0].Name != "cost-cut" || !doc.Spaces[0].Compared || len(doc.Spaces[0].Nodes) == 0 {
		t.Fatalf("scene spaces: %+v", doc.Spaces)
	}
	// An edit in the space changes the space's files, not the map's.
	storeBefore, _ := os.ReadFile(filepath.Join(dir, "store.iw"))
	send(spaceBody{Space: "cost-cut", Op: edit.Op{Op: edit.OpRemoveResource, Key: "service.web"}}, http.StatusOK)
	if after, _ := os.ReadFile(filepath.Join(dir, "store.iw")); string(after) != string(storeBefore) {
		t.Error("an edit in a space changed the current map")
	}
	removed := 0
	for _, n := range getScene(t, srv).Spaces[0].Nodes {
		if n.Change == view.ChangeRemoved {
			removed++
		}
	}
	if removed != 1 {
		t.Errorf("the space shows %d removed resources, want 1", removed)
	}
	send(spaceBody{Space: "cost-cut", Op: edit.Op{Op: OpSpaceTitle, Title: "Cheaper"}}, http.StatusOK)
	if got := getScene(t, srv).Spaces[0].Title; got != "Cheaper" {
		t.Errorf("space title %q", got)
	}
	// Deleting a space can be undone.
	send(spaceBody{Space: "cost-cut", Op: edit.Op{Op: OpDeleteSpace}}, http.StatusOK)
	if n := len(getScene(t, srv).Spaces); n != 0 {
		t.Fatalf("%d spaces after delete", n)
	}
	send(spaceBody{Op: edit.Op{Op: OpUndo}}, http.StatusOK)
	if got := getScene(t, srv).Spaces; len(got) != 1 || got[0].Title != "Cheaper" {
		t.Errorf("after undoing the delete: %+v", got)
	}
	// Names cannot leave the spaces folder.
	send(spaceBody{Space: "../x", Op: edit.Op{Op: edit.OpTitle, Key: "service.api", Title: "x"}}, http.StatusUnprocessableEntity)
}
