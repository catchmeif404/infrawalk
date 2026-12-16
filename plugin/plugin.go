// Package plugin is the SDK for infrawalk collector plugins.
//
// A plugin is an executable named infrawalk-plugin-<type> on PATH (or in
// INFRAWALK_PLUGIN_PATH). infrawalk runs it for every source "<type>" block:
//
//	infrawalk-plugin-<type> describe   → Description as JSON on stdout
//	infrawalk-plugin-<type> collect    ← CollectRequest as JSON on stdin
//	                                    → CollectResponse as JSON on stdout
//
// Progress and warnings go to stderr. A plugin must only read: use
// ReadOnlyClient for HTTP so a write cannot be sent by mistake. Tokens come
// from the environment variable the source names in token_env; never put a
// token, a secret value or a pre-signed URL in the response (infrawalk checks
// and refuses to write it).
//
// Blocks use infrawalk's shared kinds (account, project, function, database,
// cache, kv, queue, bucket, dns_record, external, connection, ...), so maps
// work without the plugin installed. See docs/PLUGINS.md.
package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
)

// ProtocolVersion is the version of the JSON protocol described here.
const ProtocolVersion = 1

// Commands a plugin answers.
const (
	CommandDescribe = "describe"
	CommandCollect  = "collect"
)

// ConfigField is one key a source's config map may set.
type ConfigField struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    bool   `json:"required,omitempty"`
}

// Description says what a plugin is and how to configure it.
type Description struct {
	Protocol    int    `json:"protocol"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	// TokenEnv is the environment variable used when the source sets no token_env.
	TokenEnv string        `json:"token_env,omitempty"`
	Config   []ConfigField `json:"config,omitempty"`
}

// Source is the source block the plugin is asked to read.
type Source struct {
	Name   string            `json:"name"`
	Config map[string]string `json:"config"`
	// TokenEnv names the environment variable that holds the token. The
	// token itself never passes through infrawalk.
	TokenEnv string `json:"token_env,omitempty"`
}

// CollectRequest is sent on stdin to `collect`.
type CollectRequest struct {
	Protocol int    `json:"protocol"`
	Source   Source `json:"source"`
}

// ValueType says which field of an Attr holds the value.
type ValueType string

const (
	TypeString ValueType = "string"
	TypeBool   ValueType = "bool"
	TypeNumber ValueType = "number"
	TypeList   ValueType = "list"
	TypeMap    ValueType = "map"
)

// Attr is one attribute. References to other resources are strings holding
// that resource's label (its ID), like observed files written by sync.
type Attr struct {
	Name   string            `json:"name"`
	Type   ValueType         `json:"type"`
	String string            `json:"string,omitempty"`
	Bool   bool              `json:"bool,omitempty"`
	Number float64           `json:"number,omitempty"`
	List   []string          `json:"list,omitempty"`
	Map    map[string]string `json:"map,omitempty"`
}

// Nested is a nested block (rare for plugins; inbound and listener exist).
type Nested struct {
	Type   string   `json:"type"`
	Attrs  []Attr   `json:"attrs"`
	Nested []Nested `json:"nested,omitempty"`
}

// Block is one observed block. Label is the resource's stable ID in its
// provider, unique within the account.
type Block struct {
	Kind   string   `json:"kind"`
	Label  string   `json:"label"`
	Attrs  []Attr   `json:"attrs"`
	Nested []Nested `json:"nested,omitempty"`
}

// File groups blocks; Scope becomes part of the file name (like a region,
// or "global").
type File struct {
	Scope  string  `json:"scope"`
	Blocks []Block `json:"blocks"`
}

// CollectResponse is what `collect` prints.
type CollectResponse struct {
	Protocol int `json:"protocol"`
	// Account identifies the account or organization read; files are named
	// <type>.<account>.<scope>.iw.hcl.
	Account  string   `json:"account"`
	Files    []File   `json:"files"`
	Warnings []string `json:"warnings,omitempty"`
}

// Attribute helpers. Empty values are skipped so files stay small.

// Str adds a string unless it is empty.
func Str(attrs []Attr, name, v string) []Attr {
	if v == "" {
		return attrs
	}
	return append(attrs, Attr{Name: name, Type: TypeString, String: v})
}

// Bool adds a bool.
func Bool(attrs []Attr, name string, v bool) []Attr {
	return append(attrs, Attr{Name: name, Type: TypeBool, Bool: v})
}

// Num adds a number.
func Num(attrs []Attr, name string, v float64) []Attr {
	return append(attrs, Attr{Name: name, Type: TypeNumber, Number: v})
}

// List adds a list of strings unless it is empty.
func List(attrs []Attr, name string, v []string) []Attr {
	if len(v) == 0 {
		return attrs
	}
	return append(attrs, Attr{Name: name, Type: TypeList, List: v})
}

// Map adds a map of strings unless it is empty.
func Map(attrs []Attr, name string, v map[string]string) []Attr {
	if len(v) == 0 {
		return attrs
	}
	return append(attrs, Attr{Name: name, Type: TypeMap, Map: v})
}

// Connection builds a connection block between two labels.
func Connection(label, from, to, kind, via, evidence string) Block {
	var a []Attr
	a = Str(a, "from", from)
	a = Str(a, "to", to)
	a = Str(a, "kind", kind)
	a = Str(a, "via", via)
	a = Str(a, "evidence", evidence)
	return Block{Kind: "connection", Label: label, Attrs: a}
}

// Plugin is implemented by a collector.
type Plugin interface {
	Describe() Description
	Collect(ctx context.Context, src Source) (CollectResponse, error)
}

// ErrUsage is returned for an unknown command.
var ErrUsage = errors.New("usage: infrawalk-plugin-<type> describe|collect")

// Main runs p as a plugin process and exits.
func Main(p Plugin) {
	if err := Run(context.Background(), p, os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// Run answers one command; Main calls it, tests can call it directly.
func Run(ctx context.Context, p Plugin, args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) != 1 {
		return ErrUsage
	}
	enc := json.NewEncoder(stdout)
	switch args[0] {
	case CommandDescribe:
		d := p.Describe()
		d.Protocol = ProtocolVersion
		return enc.Encode(d)
	case CommandCollect:
		var req CollectRequest
		if err := json.NewDecoder(stdin).Decode(&req); err != nil {
			return fmt.Errorf("reading the request: %w", err)
		}
		if req.Protocol != ProtocolVersion {
			return fmt.Errorf("infrawalk speaks protocol %d, this plugin speaks %d", req.Protocol, ProtocolVersion)
		}
		if req.Source.Config == nil {
			req.Source.Config = map[string]string{}
		}
		res, err := p.Collect(ctx, req.Source)
		if err != nil {
			return err
		}
		res.Protocol = ProtocolVersion
		for i := range res.Files {
			sort.SliceStable(res.Files[i].Blocks, func(a, b int) bool {
				x, y := res.Files[i].Blocks[a], res.Files[i].Blocks[b]
				if x.Kind != y.Kind {
					return x.Kind < y.Kind
				}
				return x.Label < y.Label
			})
		}
		return enc.Encode(res)
	}
	return ErrUsage
}

// Token reads the token for src: the variable src.TokenEnv names, or
// fallback when the source names none.
func Token(src Source, fallback string) (string, error) {
	name := src.TokenEnv
	if name == "" {
		name = fallback
	}
	v := os.Getenv(name)
	if v == "" {
		return "", fmt.Errorf("environment variable %s is empty; set it to a read-only token", name)
	}
	return v, nil
}

// ErrWriteBlocked is returned by ReadOnlyClient for any request that could
// change something.
var ErrWriteBlocked = errors.New("read-only: only GET and HEAD requests are allowed")

type readOnly struct{ next http.RoundTripper }

func (r readOnly) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		return nil, fmt.Errorf("%w (tried %s %s)", ErrWriteBlocked, req.Method, req.URL.Path)
	}
	return r.next.RoundTrip(req)
}

// ReadOnlyClient wraps next (nil: http.DefaultTransport) so only GET and HEAD
// requests leave the plugin.
func ReadOnlyClient(next http.RoundTripper) *http.Client {
	if next == nil {
		next = http.DefaultTransport
	}
	return &http.Client{Transport: readOnly{next: next}}
}

// graphQLWrite matches operation keywords that change or stream data.
var graphQLWrite = regexp.MustCompile(`\b(mutation|subscription)\b`)

type queryOnly struct {
	endpoint string
	next     http.RoundTripper
}

func (q queryOnly) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodPost || req.URL.String() != q.endpoint {
		return nil, fmt.Errorf("%w (tried %s %s)", ErrWriteBlocked, req.Method, req.URL.Path)
	}
	if req.Body == nil {
		return nil, fmt.Errorf("%w: empty GraphQL request", ErrWriteBlocked)
	}
	body, err := io.ReadAll(req.Body)
	_ = req.Body.Close()
	if err != nil {
		return nil, err
	}
	var gql struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal(body, &gql); err != nil || strings.TrimSpace(gql.Query) == "" {
		return nil, fmt.Errorf("%w: not a GraphQL request", ErrWriteBlocked)
	}
	if graphQLWrite.MatchString(gql.Query) {
		return nil, fmt.Errorf("%w: only GraphQL queries may be sent, not mutations or subscriptions", ErrWriteBlocked)
	}
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.ContentLength = int64(len(body))
	return q.next.RoundTrip(req)
}

// GraphQLQueryOnlyClient returns a client for a GraphQL API that only lets
// POST requests to endpoint through, and only when they carry a query (no
// mutation or subscription). Use it for APIs whose tokens cannot be made
// read-only.
func GraphQLQueryOnlyClient(endpoint string, next http.RoundTripper) *http.Client {
	if next == nil {
		next = http.DefaultTransport
	}
	return &http.Client{Transport: queryOnly{endpoint: endpoint, next: next}}
}
