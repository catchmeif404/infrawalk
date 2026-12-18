package serve

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/catchmeif404/infrawalk/internal/view"
)

func demoServer(t *testing.T) *httptest.Server {
	t.Helper()
	h, err := Handler(filepath.Join("..", "..", "examples", "demo"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestSceneAndAssets(t *testing.T) {
	srv := demoServer(t)
	res, err := http.Get(srv.URL + PathScene)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var doc view.Document
	if err := json.NewDecoder(res.Body).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Current.Nodes) == 0 || len(doc.Spaces) != 1 || len(doc.Errors) != 0 || len(doc.Spaces[0].Errors) != 0 {
		t.Fatalf("unexpected document: %d nodes, %d spaces, errors %v", len(doc.Current.Nodes), len(doc.Spaces), doc.Errors)
	}
	if res.Header.Get("Content-Security-Policy") == "" {
		t.Error("missing Content-Security-Policy")
	}

	page, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer page.Body.Close()
	if page.StatusCode != http.StatusOK {
		t.Fatalf("index: %s", page.Status)
	}
}

func TestReadOnly(t *testing.T) {
	srv := demoServer(t)
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		for _, path := range []string{PathScene, PathEdit} {
			req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader("{}"))
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != http.StatusMethodNotAllowed {
				t.Errorf("%s %s returned %s without --edit, want 405", method, path, res.Status)
			}
		}
	}
}

func TestSceneSaysReadOnly(t *testing.T) {
	srv := demoServer(t)
	for _, method := range []string{http.MethodGet} {
		req, _ := http.NewRequest(method, srv.URL+PathScene, nil)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var got struct {
			Editable bool   `json:"editable"`
			Version  string `json:"version"`
		}
		if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if got.Editable || got.Version == "" {
			t.Errorf("scene says editable=%v version=%q, want false and a version", got.Editable, got.Version)
		}
	}
}

func TestEventsOnChange(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.iw")
	if err := os.WriteFile(file, []byte("external \"a\" {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := Handler(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+PathEvents, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := bufio.NewScanner(res.Body)
	lines.Scan() // ": connected"

	time.Sleep(50 * time.Millisecond)
	if err := os.WriteFile(file, []byte("external \"a\" {}\nexternal \"b\" {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for lines.Scan() {
		if lines.Text() == "event: "+eventChange {
			return
		}
	}
	t.Fatal("no change event after the file changed")
}
