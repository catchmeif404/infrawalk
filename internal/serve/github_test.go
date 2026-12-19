package serve

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/catchmeif404/infrawalk/internal/githubmap"
)

func TestGitHubAuthorization(t *testing.T) {
	calls := 0
	api := githubmap.API(func(_ context.Context, endpoint string, input, output any) error {
		calls++
		if endpoint == "user" {
			return json.Unmarshal([]byte(`{"login":"demo"}`), output)
		}
		return json.Unmarshal([]byte("[]"), output)
	})
	for _, tc := range []struct {
		edit          bool
		token, origin string
		code          int
	}{
		{false, "", "", 405},
		{true, "", "", 403},
		{true, "test", "https://other.example", 403},
		{true, "test", "http://localhost:4310", 200},
	} {
		handler, err := Handler(t.TempDir(), Options{Edit: tc.edit, Token: "test", github: api, Hosts: []string{"localhost:4310"}})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "http://localhost:4310/api/github", strings.NewReader(`{"action":"list"}`))
		req.Header.Set(HeaderToken, tc.token)
		req.Header.Set("Content-Type", contentJSON)
		req.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Errorf("got %d want %d", w.Code, tc.code)
		}
	}
	if calls != 2 {
		t.Fatalf("unexpected API calls: %d", calls)
	}
}
