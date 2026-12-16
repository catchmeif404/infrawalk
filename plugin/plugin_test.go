package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fake struct{}

func (fake) Describe() Description { return Description{Name: "fake", Version: "1.0.0"} }

func (fake) Collect(_ context.Context, src Source) (CollectResponse, error) {
	return CollectResponse{Account: "acct", Files: []File{{Scope: "global", Blocks: []Block{
		{Kind: "kv", Label: "b", Attrs: Str(nil, "title", src.Config["prefix"]+"b")},
		{Kind: "account", Label: "acct"},
	}}}}, nil
}

func TestRun(t *testing.T) {
	var out bytes.Buffer
	if err := Run(context.Background(), fake{}, []string{CommandDescribe}, nil, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"protocol":1`) {
		t.Errorf("describe: %s", out.String())
	}
	out.Reset()
	in := strings.NewReader(`{"protocol":1,"source":{"name":"x","config":{"prefix":"p-"}}}`)
	if err := Run(context.Background(), fake{}, []string{CommandCollect}, in, &out); err != nil {
		t.Fatal(err)
	}
	var res CollectResponse
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if b := res.Files[0].Blocks; b[0].Kind != "account" || b[1].Attrs[0].String != "p-b" {
		t.Errorf("collect output not sorted or config not passed: %+v", b)
	}
	if err := Run(context.Background(), fake{}, []string{CommandCollect}, strings.NewReader(`{"protocol":99}`), &out); err == nil {
		t.Error("wrong protocol accepted")
	}
	if err := Run(context.Background(), fake{}, []string{"delete"}, nil, &out); !errors.Is(err, ErrUsage) {
		t.Errorf("unknown command: %v", err)
	}
}

func TestReadOnlyClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer srv.Close()
	c := ReadOnlyClient(nil)
	if res, err := c.Get(srv.URL); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("GET: %v", err)
	}
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		req, _ := http.NewRequest(m, srv.URL, nil)
		if _, err := c.Do(req); !errors.Is(err, ErrWriteBlocked) {
			t.Errorf("%s was not blocked: %v", m, err)
		}
	}
}

func TestToken(t *testing.T) {
	t.Setenv("FAKE_TOKEN", "value")
	if v, err := Token(Source{}, "FAKE_TOKEN"); err != nil || v != "value" {
		t.Errorf("fallback token: %q %v", v, err)
	}
	if _, err := Token(Source{TokenEnv: "MISSING_TOKEN_X"}, "FAKE_TOKEN"); err == nil {
		t.Error("missing token accepted")
	}
}

func TestGraphQLQueryOnlyClient(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, string(b))
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	c := GraphQLQueryOnlyClient(srv.URL, nil)
	if res, err := c.Post(srv.URL, "application/json", strings.NewReader(`{"query":"query { me { id } }"}`)); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("query: %v", err)
	}
	if len(got) != 1 || !strings.Contains(got[0], "me { id }") {
		t.Fatalf("query body not forwarded intact: %v", got)
	}
	blocked := []struct{ method, url, body string }{
		{http.MethodPost, srv.URL, `{"query":"mutation { serviceDelete(id: \"x\") }"}`},
		{http.MethodPost, srv.URL, `{"query":"subscription { logs }"}`},
		{http.MethodPost, srv.URL, `{"query":"query A { a } mutation B { b }"}`},
		{http.MethodPost, srv.URL, `not json`},
		{http.MethodPost, srv.URL + "/other", `{"query":"{ a }"}`},
		{http.MethodGet, srv.URL, ``},
		{http.MethodDelete, srv.URL, ``},
	}
	for _, b := range blocked {
		req, _ := http.NewRequest(b.method, b.url, strings.NewReader(b.body))
		if _, err := c.Do(req); !errors.Is(err, ErrWriteBlocked) {
			t.Errorf("%s %s %q was not blocked: %v", b.method, b.url, b.body, err)
		}
	}
	if len(got) != 1 {
		t.Errorf("blocked requests reached the server: %v", got)
	}
}
