package serve

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/catchmeif404/infrawalk/internal/live"
)

func liveServer(t *testing.T, opt Options) *httptest.Server {
	t.Helper()
	store, err := live.New(time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	opt.Live = store
	h, err := Handler(filepath.Join("..", "..", "examples", "demo"), opt)
	if err != nil {
		t.Fatal(err)
	}
	store.Add(live.Observation{At: time.Now(), From: "service.api", To: "queue.orders", Kind: "queue"})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestLive(t *testing.T) {
	srv := liveServer(t, Options{})
	res, err := http.Get(srv.URL + PathLive)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var got live.Snapshot
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(got.Links) != 1 || got.Links[0].From != "service.api" || got.Links[0].To != "queue.orders" || got.TTLSeconds != 60 {
		t.Fatalf("unexpected snapshot: %+v", got)
	}
	if !sceneOf(t, srv).Live {
		t.Error("the scene must say that observations are available")
	}
	post, err := http.Post(srv.URL+PathLive, contentJSON, nil)
	if err != nil {
		t.Fatal(err)
	}
	post.Body.Close()
	if post.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST returned %s, want 405", post.Status)
	}
}

func TestLiveIsOffByDefault(t *testing.T) {
	srv := demoServer(t)
	res, err := http.Get(srv.URL + PathLive)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Errorf("GET returned %s without --live, want 404", res.Status)
	}
	if sceneOf(t, srv).Live {
		t.Error("the scene says live without --live")
	}
}

func TestLiveNeedsTheEditToken(t *testing.T) {
	const token = "test-token"
	srv := liveServer(t, Options{Edit: true, Token: token})
	for value, want := range map[string]int{"": http.StatusForbidden, token: http.StatusOK} {
		req, err := http.NewRequest(http.MethodGet, srv.URL+PathLive, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set(HeaderToken, value)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("token %q returned %s, want %d", value, res.Status, want)
		}
	}
}

func sceneOf(t *testing.T, srv *httptest.Server) sceneResponse {
	t.Helper()
	res, err := http.Get(srv.URL + PathScene)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var doc sceneResponse
	if err := json.NewDecoder(res.Body).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	return doc
}
