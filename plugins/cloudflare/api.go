package cloudflare

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// DefaultBaseURL is the Cloudflare API.
const DefaultBaseURL = "https://api.cloudflare.com/client/v4"

const perPage = 50

// apiError is a non-success answer; Status 403 usually means the token lacks
// the permission for that product.
type apiError struct {
	Status int
	Msg    string
}

func (e *apiError) Error() string { return fmt.Sprintf("HTTP %d: %s", e.Status, e.Msg) }

func forbidden(err error) bool {
	var ae *apiError
	return errors.As(err, &ae) && (ae.Status == http.StatusForbidden || ae.Status == http.StatusUnauthorized)
}

type envelope struct {
	Success bool                       `json:"success"`
	Errors  []struct{ Message string } `json:"errors"`
	Result  json.RawMessage            `json:"result"`
	Info    struct {
		Page       int    `json:"page"`
		TotalPages int    `json:"total_pages"`
		Cursor     string `json:"cursor"`
	} `json:"result_info"`
}

type client struct {
	base  string
	token string
	http  *http.Client
}

func (c *client) get(ctx context.Context, path string, q url.Values) (envelope, error) {
	u := c.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return envelope{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return envelope{}, err
	}
	defer res.Body.Close()
	var env envelope
	if err := json.NewDecoder(res.Body).Decode(&env); err != nil {
		return envelope{}, &apiError{Status: res.StatusCode, Msg: "unreadable response"}
	}
	if res.StatusCode >= 300 || !env.Success {
		msg := http.StatusText(res.StatusCode)
		if len(env.Errors) > 0 {
			msg = env.Errors[0].Message
		}
		return envelope{}, &apiError{Status: res.StatusCode, Msg: msg}
	}
	return env, nil
}

// decode reads the result of one response into out.
func decode(env envelope, out any) error {
	if err := json.Unmarshal(env.Result, out); err != nil {
		return fmt.Errorf("unexpected response: %w", err)
	}
	return nil
}

// list reads every page of a page-numbered list into out (a pointer to a slice).
func list[T any](ctx context.Context, c *client, path string, q url.Values) ([]T, error) {
	var all []T
	for page := 1; ; page++ {
		qq := url.Values{}
		for k, v := range q {
			qq[k] = v
		}
		qq.Set("page", strconv.Itoa(page))
		if !qq.Has("per_page") {
			qq.Set("per_page", strconv.Itoa(perPage))
		}
		env, err := c.get(ctx, path, qq)
		if err != nil {
			return nil, err
		}
		var items []T
		if err := json.Unmarshal(env.Result, &items); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		all = append(all, items...)
		// Stop at the last page. Some lists (Pages projects) leave out
		// total_pages; then a page shorter than the page size is the last.
		size, _ := strconv.Atoi(qq.Get("per_page"))
		last := env.Info.TotalPages > 0 && env.Info.TotalPages <= page
		if env.Info.TotalPages == 0 {
			last = len(items) < size
		}
		if last || len(items) == 0 {
			return all, nil
		}
	}
}

// Shapes of the parts of API responses the plugin reads.

type account struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type zone struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type dnsRecord struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Proxied bool   `json:"proxied"`
}

type script struct {
	ID string `json:"id"`
}

type binding struct {
	Type        string `json:"type"`
	Name        string `json:"name"`
	DatabaseID  string `json:"database_id"`
	ID          string `json:"id"` // deprecated name of database_id
	BucketName  string `json:"bucket_name"`
	NamespaceID string `json:"namespace_id"`
	QueueName   string `json:"queue_name"`
	Service     string `json:"service"`
}

type scriptSettings struct {
	Bindings []binding `json:"bindings"`
}

type route struct {
	Pattern string `json:"pattern"`
	Script  string `json:"script"`
}

type customDomain struct {
	Hostname string `json:"hostname"`
	Service  string `json:"service"`
}

type d1Database struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

type r2Bucket struct {
	Name     string `json:"name"`
	Location string `json:"location"`
}

type r2List struct {
	Buckets []r2Bucket `json:"buckets"`
}

type kvNamespace struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type queue struct {
	ID   string `json:"queue_id"`
	Name string `json:"queue_name"`
}

type pagesVariable struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type pagesProject struct {
	Deployments struct {
		Production struct {
			Variables map[string]pagesVariable `json:"env_vars"`
			D1        map[string]struct {
				ID string `json:"id"`
			} `json:"d1_databases"`
			KV map[string]struct {
				ID string `json:"namespace_id"`
			} `json:"kv_namespaces"`
			R2 map[string]struct {
				Bucket string `json:"name"`
			} `json:"r2_buckets"`
			Services map[string]struct {
				Service string `json:"service"`
			} `json:"services"`
		} `json:"production"`
	} `json:"deployment_configs"`
	Name      string   `json:"name"`
	Subdomain string   `json:"subdomain"`
	Domains   []string `json:"domains"`
}
