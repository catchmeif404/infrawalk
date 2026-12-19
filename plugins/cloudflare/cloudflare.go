// Package cloudflare is the infrawalk plugin for Cloudflare: zones and DNS
// records, Workers (routes, custom domains, bindings), Pages, D1, R2, Workers
// KV and Queues. It only sends GET requests and never reads secret values:
// Worker secrets and variables are recorded by name only.
package cloudflare

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/catchmeif404/infrawalk/plugin"
)

// Name is the source type: source "cloudflare" "<name>" {}.
const Name = "cloudflare"

// TokenEnv is the default variable that holds the API token.
const TokenEnv = "CLOUDFLARE_API_TOKEN"

// ConfigAccountID selects the account when the token sees more than one.
const ConfigAccountID = "account_id"

const scope = "global"

// Platform values written on resources.
const (
	platformWorkers = "cloudflare-workers"
	platformPages   = "cloudflare-pages"
	platformD1      = "d1"
	platformR2      = "r2"
	platformKV      = "workers-kv"
	platformQueues  = "cloudflare-queues"
)

// dnsTypes are the record types kept (TXT often holds verification tokens).
var dnsTypes = map[string]bool{"A": true, "AAAA": true, "CNAME": true}

// Plugin reads one Cloudflare account.
type Plugin struct {
	// BaseURL is the API root; tests point it at a fake server.
	BaseURL string
	// Transport is the HTTP transport under the read-only guard.
	Transport http.RoundTripper
	// Version is printed by describe.
	Version string
}

// Describe implements plugin.Plugin.
func (p Plugin) Describe() plugin.Description {
	return plugin.Description{
		Name:        Name,
		Version:     p.Version,
		Description: "Cloudflare: DNS, Workers (routes, custom domains, bindings), Pages, D1, R2, KV, Queues. GET requests only.",
		TokenEnv:    TokenEnv,
		Config: []plugin.ConfigField{
			{Name: ConfigAccountID, Description: "account to read; needed only when the token can see several accounts"},
			{Name: ConfigAuth, Description: `"token" (default: the token_env variable) or "wrangler" to borrow this machine's wrangler login`},
		},
	}
}

// collector keeps what one run has read.
type collector struct {
	c        *client
	acct     string
	blocks   []plugin.Block
	warnings []string
	conns    map[string]int
	// dnsByName maps a host name to the DNS record label, for routes.
	dnsByName map[string]string
	// labels of resources by Cloudflare ID, for bindings.
	d1, kv, queues map[string]string
	// routes of every zone, read with the DNS records.
	routes []route
}

// Collect implements plugin.Plugin.
func (p Plugin) Collect(ctx context.Context, src plugin.Source) (plugin.CollectResponse, error) {
	var token string
	var err error
	switch src.Config[ConfigAuth] {
	case AuthWrangler:
		token, err = wranglerLogin(time.Now())
	case "", "token":
		token, err = plugin.Token(src, TokenEnv)
	default:
		err = fmt.Errorf("config %s must be \"token\" or %q", ConfigAuth, AuthWrangler)
	}
	if err != nil {
		return plugin.CollectResponse{}, err
	}
	base := p.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	c := &client{base: strings.TrimSuffix(base, "/"), token: token, http: plugin.ReadOnlyClient(p.Transport)}

	acct, err := pickAccount(ctx, c, src.Config[ConfigAccountID])
	if err != nil {
		return plugin.CollectResponse{}, err
	}
	col := &collector{c: c, acct: acct.ID, conns: map[string]int{}, dnsByName: map[string]string{},
		d1: map[string]string{}, kv: map[string]string{}, queues: map[string]string{}}

	var attrs []plugin.Attr
	attrs = plugin.Str(attrs, "provider", Name)
	attrs = plugin.Str(attrs, "title", acct.Name)
	col.blocks = append(col.blocks, plugin.Block{Kind: "account", Label: acct.ID, Attrs: attrs})

	col.dns(ctx)
	col.d1Databases(ctx)
	col.r2Buckets(ctx)
	col.kvNamespaces(ctx)
	col.queueList(ctx)
	col.workers(ctx)
	col.pages(ctx)

	return plugin.CollectResponse{Account: acct.ID, Files: []plugin.File{{Scope: scope, Blocks: col.blocks}}, Warnings: col.warnings}, nil
}

func pickAccount(ctx context.Context, c *client, want string) (account, error) {
	accounts, err := list[account](ctx, c, "/accounts", nil)
	if err != nil {
		return account{}, fmt.Errorf("listing accounts: %w (the token needs Account Settings: Read)", err)
	}
	if want != "" {
		for _, a := range accounts {
			if a.ID == want {
				return a, nil
			}
		}
		return account{}, fmt.Errorf("the token cannot see account %s", want)
	}
	switch len(accounts) {
	case 0:
		return account{}, fmt.Errorf("the token sees no account")
	case 1:
		return accounts[0], nil
	}
	var names []string
	for _, a := range accounts {
		names = append(names, fmt.Sprintf("%s (%s)", a.Name, a.ID))
	}
	return account{}, fmt.Errorf("the token sees several accounts; set config { %s = \"...\" } to one of: %s", ConfigAccountID, strings.Join(names, ", "))
}

// label makes an ARN-like label, unique across kinds and accounts.
func (col *collector) label(kind, id string) string {
	return fmt.Sprintf("cloudflare:%s:%s/%s", col.acct, kind, id)
}

// skip records a product the token cannot read; other errors also become
// warnings so one product never fails the whole source.
func (col *collector) skip(what string, err error) {
	if forbidden(err) {
		col.warnings = append(col.warnings, fmt.Sprintf("%s: the token cannot read it (%v)", what, err))
		return
	}
	col.warnings = append(col.warnings, fmt.Sprintf("%s: %v", what, err))
}

func (col *collector) resource(kind, label, title, platform string, extra ...plugin.Attr) {
	var a []plugin.Attr
	a = plugin.Str(a, "title", title)
	a = plugin.Str(a, "account", col.acct)
	a = plugin.Str(a, "platform", platform)
	a = append(a, extra...)
	col.blocks = append(col.blocks, plugin.Block{Kind: kind, Label: label, Attrs: a})
}

func (col *collector) connect(from, to, kind, via, evidence, short string) {
	base := via + "/" + short
	col.conns[base]++
	label := base
	if n := col.conns[base]; n > 1 {
		label = fmt.Sprintf("%s#%d", base, n)
	}
	col.blocks = append(col.blocks, plugin.Connection(label, from, to, kind, via, evidence))
}

func (col *collector) dns(ctx context.Context) {
	zones, err := list[zone](ctx, col.c, "/zones", url.Values{"account.id": {col.acct}})
	if err != nil {
		col.skip("zones", err)
		return
	}
	for _, z := range zones {
		records, err := list[dnsRecord](ctx, col.c, "/zones/"+z.ID+"/dns_records", nil)
		if err != nil {
			col.skip("DNS records of "+z.Name, err)
		}
		for _, r := range records {
			if !dnsTypes[r.Type] {
				continue
			}
			label := col.label("dns", z.Name+"/"+r.ID)
			col.dnsByName[strings.ToLower(r.Name)] = label
			var a []plugin.Attr
			a = plugin.Str(a, "title", r.Name+" "+r.Type)
			a = plugin.Str(a, "account", col.acct)
			a = plugin.Str(a, "zone", z.Name)
			a = plugin.Str(a, "record", r.Name)
			a = plugin.Str(a, "type", r.Type)
			// A proxied A/AAAA record hides the origin IP; keep it hidden. A CNAME
			// target is a host name (often the origin platform's, like
			// x.up.railway.app), which links the record to what serves it.
			if r.Proxied && r.Type != "CNAME" {
				a = plugin.Str(a, "value", "proxied by Cloudflare")
			} else {
				a = plugin.Str(a, "value", r.Content)
			}
			col.blocks = append(col.blocks, plugin.Block{Kind: "dns_record", Label: label, Attrs: a})
		}
		routes, err := list[route](ctx, col.c, "/zones/"+z.ID+"/workers/routes", nil)
		if err != nil {
			col.skip("Worker routes of "+z.Name, err)
			continue
		}
		for _, r := range routes {
			if r.Script != "" {
				col.routes = append(col.routes, r)
			}
		}
	}
}

func (col *collector) d1Databases(ctx context.Context) {
	dbs, err := list[d1Database](ctx, col.c, "/accounts/"+col.acct+"/d1/database", nil)
	if err != nil {
		col.skip("D1", err)
		return
	}
	for _, db := range dbs {
		label := col.label("d1", db.UUID)
		col.d1[db.UUID] = label
		col.resource("database", label, db.Name, platformD1, plugin.Attr{Name: "engine", Type: plugin.TypeString, String: "sqlite"})
	}
}

func (col *collector) r2Buckets(ctx context.Context) {
	cursor := ""
	for {
		q := url.Values{"per_page": {"1000"}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		env, err := col.c.get(ctx, "/accounts/"+col.acct+"/r2/buckets", q)
		if err != nil {
			col.skip("R2", err)
			return
		}
		var res r2List
		if err := decode(env, &res); err != nil {
			col.skip("R2", err)
			return
		}
		for _, b := range res.Buckets {
			col.resource("bucket", col.label("r2", b.Name), b.Name, platformR2, plugin.Str(nil, "region", b.Location)...)
		}
		if cursor = env.Info.Cursor; cursor == "" || len(res.Buckets) == 0 {
			return
		}
	}
}

func (col *collector) kvNamespaces(ctx context.Context) {
	nss, err := list[kvNamespace](ctx, col.c, "/accounts/"+col.acct+"/storage/kv/namespaces", nil)
	if err != nil {
		col.skip("Workers KV", err)
		return
	}
	for _, ns := range nss {
		label := col.label("kv", ns.ID)
		col.kv[ns.ID] = label
		col.resource("kv", label, ns.Title, platformKV)
	}
}

func (col *collector) queueList(ctx context.Context) {
	qs, err := list[queue](ctx, col.c, "/accounts/"+col.acct+"/queues", nil)
	if err != nil {
		col.skip("Queues", err)
		return
	}
	for _, q := range qs {
		label := col.label("queue", q.ID)
		col.queues[q.Name] = label
		col.resource("queue", label, q.Name, platformQueues)
	}
}

func (col *collector) workers(ctx context.Context) {
	scripts, err := list[script](ctx, col.c, "/accounts/"+col.acct+"/workers/scripts", nil)
	if err != nil {
		col.skip("Workers", err)
		return
	}
	domains, err := list[customDomain](ctx, col.c, "/accounts/"+col.acct+"/workers/domains", nil)
	if err != nil {
		col.skip("Worker custom domains", err)
	}
	routesOf := map[string][]string{}
	for _, r := range col.routes {
		routesOf[r.Script] = append(routesOf[r.Script], r.Pattern)
	}
	for _, d := range domains {
		routesOf[d.Service] = append(routesOf[d.Service], d.Hostname)
	}
	labels := map[string]string{}
	for _, s := range scripts {
		labels[s.ID] = col.label("worker", s.ID)
	}
	for _, s := range scripts {
		label := labels[s.ID]
		env, err := col.c.get(ctx, "/accounts/"+col.acct+"/workers/scripts/"+url.PathEscape(s.ID)+"/settings", nil)
		var settings scriptSettings
		if err == nil {
			err = decode(env, &settings)
		}
		if err != nil {
			col.skip("bindings of Worker "+s.ID, err)
		}
		var secrets []string
		for _, b := range settings.Bindings {
			switch b.Type {
			case "secret_text":
				secrets = append(secrets, b.Name) // name only; the API never returns the value
			case "d1":
				id := b.DatabaseID
				if id == "" {
					id = b.ID
				}
				if to, ok := col.d1[id]; ok {
					col.connect(label, to, "sql", "binding", "binding "+b.Name, s.ID+"->"+b.Name)
				}
			case "r2_bucket":
				col.connect(label, col.label("r2", b.BucketName), "storage", "binding", "binding "+b.Name, s.ID+"->"+b.Name)
			case "kv_namespace":
				if to, ok := col.kv[b.NamespaceID]; ok {
					col.connect(label, to, "kv", "binding", "binding "+b.Name, s.ID+"->"+b.Name)
				}
			case "queue":
				if to, ok := col.queues[b.QueueName]; ok {
					col.connect(label, to, "queue", "binding", "binding "+b.Name, s.ID+"->"+b.Name)
				}
			case "service":
				if to, ok := labels[b.Service]; ok {
					col.connect(label, to, "http", "binding", "service binding "+b.Name, s.ID+"->"+b.Service)
				}
			}
		}
		routes := uniqueSorted(routesOf[s.ID])
		sort.Strings(secrets)
		var extra []plugin.Attr
		extra = plugin.List(extra, "routes", routes)
		extra = plugin.List(extra, "secrets", secrets)
		col.resource("function", label, s.ID, platformWorkers, extra...)
		for _, r := range routes {
			host := strings.ToLower(strings.SplitN(strings.TrimSuffix(r, "*"), "/", 2)[0])
			if dns, ok := col.dnsByName[host]; ok {
				col.connect(dns, label, "http", "route", "route "+r, host+"->"+s.ID)
			}
		}
	}
}

func (col *collector) pages(ctx context.Context) {
	projects, err := list[pagesProject](ctx, col.c, "/accounts/"+col.acct+"/pages/projects", url.Values{"per_page": {"10"}})
	if err != nil {
		col.skip("Pages", err)
		return
	}
	for _, p := range projects {
		label := col.label("pages", p.Name)
		var extra []plugin.Attr
		extra = plugin.Str(extra, "url", httpsURL(p.Subdomain))
		extra = plugin.List(extra, "routes", uniqueSorted(p.Domains))
		prod := p.Deployments.Production
		extra = plugin.List(extra, "endpoint_hashes", endpointHashes(prod.Variables))
		col.resource("website", label, p.Name, platformPages, extra...)
		bind := func(binding, target, kind string) {
			if target == "" {
				return
			}
			col.connect(label, target, kind, "binding", "Pages production binding "+binding, p.Name+"->"+binding)
		}
		for _, k := range keys(prod.D1) {
			bind(k, col.d1[prod.D1[k].ID], "sql")
		}
		for _, k := range keys(prod.KV) {
			bind(k, col.kv[prod.KV[k].ID], "kv")
		}
		for _, k := range keys(prod.R2) {
			bind(k, col.known("r2", prod.R2[k].Bucket), "storage")
		}
		for _, k := range keys(prod.Services) {
			bind(k, col.known("worker", prod.Services[k].Service), "http")
		}
		for _, d := range p.Domains {
			if dns, ok := col.dnsByName[strings.ToLower(d)]; ok {
				col.connect(dns, label, "http", "route", "custom domain "+d, d+"->"+p.Name)
			}
		}
	}
}

func httpsURL(host string) string {
	if host == "" {
		return ""
	}
	return "https://" + host
}

func uniqueSorted(items []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range items {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (col *collector) known(kind, name string) string {
	id := col.label(kind, name)
	for _, b := range col.blocks {
		if b.Label == id {
			return id
		}
	}
	return ""
}

// Compare host fingerprints across providers. Never serialize variable names,
// URLs, userinfo, paths, query strings or secret bindings.
func endpointHashes(vars map[string]pagesVariable) []string {
	var hashes []string
	for key, v := range vars {
		if v.Type != "plain_text" {
			continue
		}
		key = strings.ToUpper(key)
		if !strings.Contains(key, "API") && !strings.Contains(key, "SERVER") && !strings.Contains(key, "BACKEND") && !strings.Contains(key, "ENDPOINT") {
			continue
		}
		u, err := url.Parse(strings.TrimSpace(v.Value))
		if err != nil || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
			continue
		}
		host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
		if host != "" {
			hashes = append(hashes, fmt.Sprintf("%x", sha256.Sum256([]byte(host))))
		}
	}
	return uniqueSorted(hashes)
}
