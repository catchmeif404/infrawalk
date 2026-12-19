package aws

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
)

// Relations that AWS configuration states outright: a Lambda trigger, an API
// Gateway integration, a CloudFront origin, an environment variable that
// holds a queue URL or a table name. Collectors note them as pending links
// while they read; resolveLinks matches each target to a resource once the
// whole account (the inventory included) is known.

// Vias of the links resolved here.
const (
	viaEnv         = "env"
	viaTrigger     = "trigger"
	viaIntegration = "integration"
	viaOrigin      = "origin"
)

// minNameMatch is the shortest environment value matched by name alone, so
// values like "prod" or "api" do not link to a bucket that happens to share it.
const minNameMatch = 4

// envMatchLimit stops one variable from linking to many resources.
const envMatchLimit = 3

type pendingLink struct {
	from, target, kind, via, evidence string
}

// envVar is one environment variable of a service or function. The value is
// kept in memory to match resources and never written to a file.
type envVar struct {
	owner, name, value, where string
}

// linkRef finds an existing connection block to add evidence to.
type linkRef struct {
	scope string
	index int
}

func (c *collector) pend(from, target, kind, via, evidence string) {
	c.pending = append(c.pending, pendingLink{from: from, target: target, kind: kind, via: via, evidence: evidence})
}

// Ambiguous short names or reused addresses must not depend on listing order.
func register(index map[string]string, name, id string) {
	if old, exists := index[name]; exists && old != id {
		index[name] = ""
		return
	}
	index[name] = id
}

func (c *collector) kindBucket(name string) string {
	id := "arn:" + c.partition + ":s3:::" + name
	if c.kindOf[id] == lang.KindBucket {
		return id
	}
	return ""
}

// host registers a host name that reaches resource id.
func (c *collector) host(name, id string) {
	if h := normalizeDNS(name); h != "" {
		register(c.hosts, h, id)
	}
}

// indexNames records the names a configuration value may use for each
// resource: queue names and URLs, table, bucket and function names.
func (c *collector) indexNames() {
	for _, scope := range sortedKeys(c.blocks) {
		for _, b := range c.blocks[scope] {
			p := strings.SplitN(b.Label, ":", arnParts)
			if len(p) < arnParts || p[0] != "arn" {
				continue
			}
			service, region, account, res := p[2], p[3], p[4], p[5]
			name := ""
			switch service {
			case "sqs":
				name = res
				c.names[fmt.Sprintf("https://sqs.%s.amazonaws.com/%s/%s", region, account, res)] = b.Label
			case "dynamodb":
				name = strings.TrimPrefix(res, "table/")
			case "s3":
				name = res
			case "lambda":
				name = strings.TrimPrefix(res, "function:")
			}
			if len(name) >= minNameMatch {
				register(c.names, name, b.Label)
			}
		}
	}
}

var (
	arnInText    = regexp.MustCompile(`arn:aws[a-z-]*:[a-z0-9-]+:[^\s"',;]*`)
	lambdaInURI  = regexp.MustCompile(`arn:aws[a-z-]*:lambda:[a-z0-9-]+:\d+:function:[A-Za-z0-9_-]+`)
	hostInString = regexp.MustCompile(`^([A-Za-z0-9.-]+\.[A-Za-z]{2,}|\d{1,3}(\.\d{1,3}){3})$`)
)

// resolve finds the resource a configuration value points at: an ARN (or one
// inside a URI), a listener or stream of a known resource, a host name or URL,
// or the exact name of a queue, table, bucket or function.
func (c *collector) resolve(value string) (string, bool) {
	v := strings.TrimSpace(value)
	if v == "" {
		return "", false
	}
	v = strings.TrimPrefix(v, "jdbc:")
	if u, err := url.Parse(v); err == nil && u.Host != "" {
		host := normalizeDNS(u.Hostname())
		if u.Scheme == "s3" || u.Scheme == "s3a" {
			id := c.kindBucket(host)
			return id, id != ""
		}
		if strings.HasPrefix(host, "s3.") && strings.HasSuffix(host, ".amazonaws.com") {
			bucket, _, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
			if id := c.kindBucket(bucket); id != "" {
				return id, true
			}
		}
		if u.Scheme == "https" && strings.HasPrefix(host, "sqs.") {
			if id := c.names["https://"+host+u.Path]; id != "" {
				return id, true
			}
		}
	}
	if strings.HasPrefix(v, "arn:"+c.partition+":s3:::") {
		bucket, _, _ := strings.Cut(v, "/")
		if c.kindOf[bucket] == lang.KindBucket {
			return bucket, true
		}
	}
	if id, ok := c.resolveARN(v); ok {
		return id, true
	}
	if m := lambdaInURI.FindString(v); m != "" {
		if id, ok := c.resolveARN(m); ok {
			return id, true
		}
	}
	for _, m := range arnInText.FindAllString(v, -1) {
		if id, ok := c.resolveARN(m); ok {
			return id, true
		}
	}
	if id := c.names[strings.TrimSuffix(v, "/")]; id != "" {
		return id, true
	}
	if h := hostOf(v); h != "" {
		if id := c.hosts[h]; id != "" {
			return id, true
		}
		if bucket, ok := bucketOfHost(h); ok {
			if id := c.kindBucket(bucket); id != "" {
				return id, true
			}
		}
	}
	return "", false
}

func (c *collector) resolveARN(arn string) (string, bool) {
	arn = unqualified(arn)
	if c.kindOf[arn] != "" {
		return arn, true
	}
	// A listener belongs to its load balancer.
	if i := strings.Index(arn, ":listener/"); i >= 0 {
		parts := strings.Split(arn[i+len(":listener/"):], "/")
		if len(parts) >= 3 {
			lb := arn[:i] + ":loadbalancer/" + strings.Join(parts[:3], "/")
			if c.kindOf[lb] != "" {
				return lb, true
			}
		}
	}
	// A secondary index belongs to its table.
	if table, _, ok := strings.Cut(arn, "/index/"); ok && strings.Contains(table, ":dynamodb:") && c.kindOf[table] == lang.KindDatabase {
		return table, true
	}
	// A DynamoDB or Kinesis stream belongs to its table.
	if i := strings.Index(arn, "/stream/"); i >= 0 && c.kindOf[arn[:i]] != "" {
		return arn[:i], true
	}
	return "", false
}

// hostOf returns the lower-case host of a URL or bare host name.
func hostOf(v string) string {
	if strings.Contains(v, "://") {
		u, err := url.Parse(v)
		if err != nil {
			return ""
		}
		return normalizeDNS(u.Hostname())
	}
	host := v
	if i := strings.IndexAny(host, ":/"); i >= 0 {
		host = host[:i]
	}
	if !hostInString.MatchString(host) {
		return ""
	}
	return normalizeDNS(host)
}

// bucketOfHost reads the bucket from virtual-hosted S3 names:
// assets.s3.amazonaws.com, assets.s3.ap-northeast-2.amazonaws.com,
// assets.s3-website-us-east-1.amazonaws.com.
func bucketOfHost(h string) (string, bool) {
	if !strings.HasSuffix(h, ".amazonaws.com") {
		return "", false
	}
	for _, marker := range []string{".s3.", ".s3-website-", ".s3-website."} {
		if i := strings.Index(h, marker); i > 0 {
			return h[:i], true
		}
	}
	return "", false
}

// kindTo picks the connection kind for reaching target.
func (c *collector) kindTo(target string) string {
	switch c.kindOf[target] {
	case lang.KindQueue:
		return "queue"
	case lang.KindBucket:
		return "s3"
	case lang.KindFunction, lang.KindService, lang.KindLoadBalancer, lang.KindInstance:
		return "http"
	case lang.KindCache:
		return "cache"
	case lang.KindDatabase:
		if strings.Contains(target, ":dynamodb:") {
			return "kv"
		}
		return "sql"
	case lang.KindResource:
		if strings.Contains(target, ":secretsmanager:") || strings.Contains(target, ":ssm:") {
			return "secret"
		}
		if strings.Contains(target, ":apigateway:") || strings.Contains(target, ":cloudfront:") {
			return "http"
		}
	}
	return "other"
}

// kindFrom picks the kind of a trigger by its source: a queue feeds through
// a queue, a stream through the kind of what owns it.
func (c *collector) kindFrom(source string) string {
	if c.kindOf[source] == lang.KindQueue {
		return "queue"
	}
	return "other"
}

// resolveLinks turns pending links and environment variables into
// connections. A pair sync already connected (by a listener rule, say) gets
// the new evidence instead of a second connection.
func (c *collector) resolveLinks() {
	c.indexNames()
	type pair struct{ from, to string }
	type found struct {
		kind, via string
		evidence  []string
	}
	var order []pair
	links := map[pair]*found{}
	add := func(from, to, kind, via, evidence string) {
		if from == to || c.kindOf[from] == "" {
			return
		}
		p := pair{from, to}
		f, ok := links[p]
		if !ok {
			if kind == "" {
				kind = c.kindTo(to)
			}
			f = &found{kind: kind, via: via}
			links[p] = f
			order = append(order, p)
		}
		for _, e := range f.evidence {
			if e == evidence {
				return
			}
		}
		f.evidence = append(f.evidence, evidence)
	}
	for _, l := range c.pending {
		if to, ok := c.resolve(l.target); ok {
			add(l.from, to, l.kind, l.via, l.evidence)
			if db := c.managedDB[to]; db != "" && l.via == "secret_ref" {
				add(l.from, db, "sql", "secret_ref", "RDS managed secret reference")
			}
		}
	}
	for _, l := range c.pendingFrom {
		if from, ok := c.resolve(l.from); ok && c.kindOf[l.target] != "" {
			add(from, l.target, c.kindFrom(from), l.via, l.evidence)
		}
	}
	sort.SliceStable(c.env, func(i, j int) bool { return c.env[i].owner+c.env[i].name < c.env[j].owner+c.env[j].name })
	for _, e := range c.env {
		matched := 0
		seen := map[string]bool{}
		for _, part := range strings.FieldsFunc(e.value, func(r rune) bool { return strings.ContainsRune(", ;\n\t\"'{}[]", r) }) {
			if matched == envMatchLimit {
				break
			}
			// libpq DSNs and Redis client settings often use host=... .
			if k, v, has := strings.Cut(part, "="); has && (strings.EqualFold(k, "host") || strings.EqualFold(k, "server")) {
				part = v
			}
			if to, ok := c.resolve(part); ok && !seen[to] {
				seen[to] = true
				add(e.owner, to, "", viaEnv, fmt.Sprintf("variable %s (%s)", e.name, e.where))
				if db := c.managedDB[to]; db != "" {
					add(e.owner, db, "sql", "secret_ref", "RDS managed secret reference")
				}
				matched++
			}
		}
	}
	for _, p := range order {
		f := links[p]
		evidence := strings.Join(f.evidence, "; ")
		c.connection(c.scopeOf(p.from, p.to), p.from, p.to, f.kind, f.via, evidence)
	}
}

// scopeOf puts a connection in the file of its source, or its target when
// the source is account-wide.
func (c *collector) scopeOf(from, to string) string {
	if s := c.regionOf[from]; s != "" {
		return s
	}
	return c.regionOf[to]
}

func (c *collector) addEvidence(ref linkRef, more string) {
	b := &c.conns[ref.scope][ref.index]
	for i, a := range b.Attrs {
		if a.Name == "evidence" {
			if more == "" || a.Value.AsString() == more {
				return
			}
			b.Attrs[i] = observed.Str(nil, "evidence", a.Value.AsString()+"; "+more)[0]
			return
		}
	}
	b.Attrs = observed.Str(b.Attrs, "evidence", more)
}
