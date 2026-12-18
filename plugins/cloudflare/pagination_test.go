package cloudflare

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// A list without total_pages (as Pages projects answer) must still read past
// the first page, and stop at the first short page.
func TestListWithoutTotalPages(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		n := 10
		if r.URL.Query().Get("page") == "2" {
			n = 3
		}
		items := "["
		for i := range n {
			if i > 0 {
				items += ","
			}
			items += fmt.Sprintf(`{"id":"p%d"}`, i)
		}
		items += "]"
		fmt.Fprintf(w, `{"success":true,"errors":[],"result":%s,"result_info":{"page":%s,"per_page":10}}`, items, r.URL.Query().Get("page"))
	}))
	defer srv.Close()
	c := &client{base: srv.URL, token: "test", http: srv.Client()}
	got, err := list[struct{ ID string }](context.Background(), c, "/x", url.Values{"per_page": {"10"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 13 || calls != 2 {
		t.Fatalf("read %d items in %d calls, want 13 in 2", len(got), calls)
	}
}
