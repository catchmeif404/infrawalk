package aws

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
)

// Resolve identifiers only; no secret or parameter value APIs are needed.
func (c *collector) secretRef(region, owner, variable, ref string) {
	if ref == "" {
		return
	}
	if !strings.HasPrefix(ref, "arn:") {
		// ECS accepts an SSM parameter name in the task's region.
		ref = fmt.Sprintf("arn:%s:ssm:%s:%s:parameter/%s", c.partition, region, c.account, strings.TrimPrefix(ref, "/"))
	}
	p := strings.Split(ref, ":")
	if len(p) < 6 || p[4] != c.account {
		return
	}
	switch {
	case p[2] == "secretsmanager" && p[5] == "secret" && len(p) >= 7:
		ref = strings.Join(p[:7], ":")
	case p[2] == "ssm" && strings.HasPrefix(p[5], "parameter/"):
		ref = strings.Join(p[:6], ":")
	default:
		return
	}
	if c.kindOf[ref] == "" {
		attrs := observed.Str(nil, lang.AttrTitle, SecretName(ref))
		attrs = observed.Str(attrs, lang.AttrAccount, c.account)
		attrs = observed.Str(attrs, "type", typeOfARN(ref))
		attrs = observed.Str(attrs, "region", p[3])
		c.add(global, observed.Block{Kind: lang.KindResource, Label: ref, Attrs: attrs})
	}
	c.pend(owner, ref, "secret", "secret_ref", "ECS secret reference "+variable)
}

var repositoryPath = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*(/[a-z0-9][a-z0-9._-]*)+$`)

// Use the image repository, not a mutable tag, as the deployment source.
func (c *collector) imageSource(service, image string) {
	repo, _, _ := strings.Cut(image, "@")
	if i := strings.LastIndex(repo, ":"); i > strings.LastIndex(repo, "/") {
		repo = repo[:i]
	}
	if !strings.Contains(repo, "/") {
		repo = "library/" + repo
	}
	host, _, _ := strings.Cut(repo, "/")
	if !strings.Contains(host, ".") {
		repo = "docker.io/" + repo
	}
	if !repositoryPath.MatchString(repo) {
		return
	}
	id := "registry:" + c.account + ":" + repo
	if c.kindOf[id] == "" {
		attrs := observed.Str(nil, lang.AttrTitle, repo)
		attrs = observed.Str(attrs, lang.AttrProv, "registry")
		c.add(global, observed.Block{Kind: lang.KindExternal, Label: id, Attrs: attrs})
	}
	c.connection(global, id, service, "deploy", "image", "ECS task definition image")
}

// Connection kinds written for the references below.
const (
	kindS3  = "s3"
	kindSQL = "sql"
)

// evidenceManagedSecret is constant: the secret ARN never reaches the file.
const evidenceManagedSecret = "RDS managed secret reference"

// --- S3 ---------------------------------------------------------------

const (
	s3Region = `[a-z]{2}(?:-[a-z]+)+-[0-9]`
	s3Domain = `amazonaws\.com(?:\.cn)?`
	// Endpoint forms that take the bucket in the path.
	s3PathService = `s3(?:[.-]` + s3Region + `|\.dualstack\.` + s3Region + `|-fips(?:\.dualstack)?\.` + s3Region + `)?`
	// Virtual-hosted forms add accelerate and website.
	s3HostService = s3PathService + `|s3-accelerate(?:\.dualstack)?|s3-website(?:[.-]|\.dualstack\.)` + s3Region
)

var (
	bucketName    = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	s3VirtualHost = regexp.MustCompile(`^([a-z0-9][a-z0-9.-]*[a-z0-9])\.(?:` + s3HostService + `)\.` + s3Domain + `$`)
	s3PathHost    = regexp.MustCompile(`^` + s3PathService + `\.` + s3Domain + `$`)
)

func validBucketName(name string) bool {
	return bucketName.MatchString(name) && !strings.Contains(name, "..") &&
		!strings.Contains(name, ".s3.") && !strings.Contains(name, ".s3-") && !strings.HasSuffix(name, ".amazonaws.com")
}

// s3Reference reads a value that is, as a whole, an S3 reference: an s3://
// style URI, a bucket ARN, or an AWS S3 endpoint URL or host. isS3 is true
// when the syntax is S3 even if the bucket name is not valid. A host that
// merely ends like an S3 host (spoofed suffix) is not an S3 reference.
func (c *collector) s3Reference(v string) (bucket string, isS3 bool) {
	for _, scheme := range []string{"s3://", "s3a://", "s3n://"} {
		if rest, ok := strings.CutPrefix(v, scheme); ok {
			bucket, _, _ = strings.Cut(rest, "/")
			return bucket, true
		}
	}
	if rest, ok := strings.CutPrefix(v, "arn:"+c.partition+":s3:::"); ok {
		bucket, _, _ = strings.Cut(rest, "/")
		return bucket, true
	}
	rest := v
	for _, scheme := range []string{"https://", "http://"} {
		rest = strings.TrimPrefix(rest, scheme)
	}
	host, path, _ := strings.Cut(rest, "/")
	if strings.ContainsAny(host, "@?#") {
		return "", false
	}
	if h, port, has := strings.Cut(host, ":"); has && port != "" && strings.Trim(port, "0123456789") == "" {
		host = h
	}
	host = strings.ToLower(host)
	if m := s3VirtualHost.FindStringSubmatch(host); m != nil {
		return m[1], true
	}
	if s3PathHost.MatchString(host) {
		bucket, _, _ = strings.Cut(path, "/")
		bucket, _, _ = strings.Cut(bucket, "?")
		return bucket, true
	}
	return "", false
}

// --- Databases --------------------------------------------------------

// Client settings that carry a database host, in lower case.
var (
	dbSchemes   = map[string]bool{"postgresql": true, "postgres": true, "mysql": true, "mariadb": true}
	dbURLPrefix = map[string]bool{"jdbc": true, "r2dbc": true}
	dbHostKeys  = map[string]bool{"server": true, "data source": true, "host": true, "hostname": true, "address": true,
		"endpoint": true, "db_host": true, "dbhost": true, "database_host": true, "hosts": true, "writer": true, "reader": true}
	dbURLKeys = map[string]bool{"url": true, "uri": true, "dsn": true, "jdbc_url": true, "jdbcurl": true, "database_url": true,
		"databaseurl": true, "connectionstring": true, "connection_string": true}
)

const (
	// dbJSONDepth stops runaway nesting in a JSON setting.
	dbJSONDepth = 4
	adoTCP      = "tcp:"
)

// dbHosts lists the host names a database setting points at. Only the host
// part is read: user names, passwords and query parameters never count.
func dbHosts(value string) []string {
	return dbHostsAt(strings.TrimSpace(value), 0)
}

func dbHostsAt(v string, depth int) []string {
	switch {
	case strings.HasPrefix(v, "{") && depth < dbJSONDepth:
		return jsonDBHosts(v, depth)
	case isURLSetting(v):
		return urlDBHosts(v)
	case strings.Contains(v, "="):
		return keyValueDBHosts(v)
	}
	return nil
}

// isURLSetting tells a URL from key/value settings that hold a URL somewhere.
func isURLSetting(v string) bool {
	i := strings.Index(v, "://")
	return i > 0 && !strings.ContainsAny(v[:i], "=; ")
}

// urlDBHosts reads jdbc:/r2dbc: and postgres/mysql URLs, with several hosts.
func urlDBHosts(v string) []string {
	i := strings.Index(v, "://")
	parts := strings.FieldsFunc(strings.ToLower(v[:i]), func(r rune) bool { return r == ':' || r == '+' })
	if len(parts) == 0 || !(dbURLPrefix[parts[0]] || dbSchemes[parts[0]]) {
		return nil
	}
	known := false
	for _, p := range parts {
		known = known || dbSchemes[p]
	}
	if !known {
		return nil
	}
	authority := v[i+3:]
	if end := strings.IndexAny(authority, "/?#"); end >= 0 {
		authority = authority[:end]
	}
	if at := strings.LastIndex(authority, "@"); at >= 0 {
		authority = authority[at+1:]
	}
	return hostList(authority)
}

// keyValueDBHosts reads Server=, Data Source=, Host= settings, either
// ;-separated or space-separated like a libpq DSN.
func keyValueDBHosts(v string) []string {
	var out []string
	for _, token := range splitOutsideQuotes(v, func(r rune) bool { return r == ';' || r == '\n' }) {
		if k, val, ok := strings.Cut(token, "="); ok && dbHostKeys[strings.ToLower(strings.TrimSpace(k))] {
			// libpq puts more settings after the host in one token.
			if fields := splitOutsideQuotes(val, unicode.IsSpace); len(fields) > 0 {
				out = append(out, hostList(strings.Trim(fields[0], `'"`))...)
			}
			continue
		}
		if strings.Contains(v, ";") {
			continue // ADO style: a space inside a value (a password) is not a new setting
		}
		for _, field := range splitOutsideQuotes(token, unicode.IsSpace) {
			if k, val, ok := strings.Cut(field, "="); ok && dbHostKeys[strings.ToLower(k)] {
				out = append(out, hostList(strings.Trim(val, `'"`))...)
			}
		}
	}
	return out
}

// jsonDBHosts reads hosts under well-defined keys of a JSON setting.
func jsonDBHosts(v string, depth int) []string {
	var obj map[string]json.RawMessage
	if depth > dbJSONDepth || json.Unmarshal([]byte(v), &obj) != nil {
		return nil
	}
	var out []string
	for _, key := range sortedKeys(obj) {
		if isCredentialName(key) {
			continue
		}
		out = append(out, jsonValueHosts(strings.ToLower(key), obj[key], depth)...)
	}
	return out
}

func jsonValueHosts(key string, raw json.RawMessage, depth int) []string {
	if depth > dbJSONDepth {
		return nil
	}
	var s string
	var list []json.RawMessage
	var obj map[string]json.RawMessage
	switch {
	case json.Unmarshal(raw, &s) == nil:
		switch {
		case dbHostKeys[key]:
			return hostList(s)
		case dbURLKeys[key]:
			return dbHostsAt(strings.TrimSpace(s), depth+1)
		}
	case json.Unmarshal(raw, &list) == nil:
		var out []string
		for _, item := range list {
			out = append(out, jsonValueHosts(key, item, depth+1)...)
		}
		return out
	case json.Unmarshal(raw, &obj) == nil:
		return jsonDBHosts(string(raw), depth+1)
	}
	return nil
}

// hostList reads "h1:5432,h2" into lower-case host names; ports are dropped.
func hostList(list string) []string {
	var out []string
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(item)), adoTCP)
		if i := strings.Index(item, ":"); i >= 0 {
			item = item[:i]
		}
		if hostInString.MatchString(item) {
			out = append(out, normalizeDNS(item))
		}
	}
	return out
}

// splitOutsideQuotes splits s at separators that are not inside quotes.
func splitOutsideQuotes(s string, sep func(rune) bool) []string {
	var out []string
	var quote rune
	start := 0
	for i, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"':
			quote = r
		case sep(r):
			if t := strings.TrimSpace(s[start:i]); t != "" {
				out = append(out, t)
			}
			start = i + utf8.RuneLen(r)
		}
	}
	if t := strings.TrimSpace(s[start:]); t != "" {
		out = append(out, t)
	}
	return out
}

// dbTargets matches the hosts of a database setting to registered database
// endpoints. Exact hosts only, and only databases (a load balancer or cache
// with the same setting key does not count).
func (c *collector) dbTargets(value string) []string {
	var out []string
	seen := map[string]bool{}
	for _, h := range dbHosts(withoutCredentials(value)) {
		id := c.hosts[h]
		if id == "" || seen[id] || c.kindOf[id] != lang.KindDatabase || strings.Contains(id, ":dynamodb:") {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// managedDBOf finds the database whose RDS-managed master secret is exactly
// this ARN. The secret need not be in the inventory.
func (c *collector) managedDBOf(value string) string {
	p := strings.Split(strings.TrimSpace(value), ":")
	if len(p) < 7 || p[0] != "arn" || p[2] != "secretsmanager" || p[5] != "secret" {
		return ""
	}
	return c.managedDB[strings.Join(p[:7], ":")]
}

// credentialWords are names that are credentials when they are a whole word
// of a setting or variable name; credentialParts when they appear anywhere.
var (
	credentialWords = map[string]bool{"password": true, "passwd": true, "pwd": true, "pass": true, "user": true, "username": true,
		"userid": true, "uid": true, "secret": true, "token": true}
	credentialParts    = []string{"password", "passwd", "passphrase", "secret", "token", "credential", "accesskey", "apikey", "privatekey", "username", "userid"}
	credentialSuffixes = []string{"user", "uid", "pwd", "pass"}
)

// isCredentialName reports whether a setting or environment variable name
// holds a credential (password, user, access key, token ...). Such values
// are never endpoint evidence.
func isCredentialName(name string) bool {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for _, w := range words {
		if credentialWords[w] {
			return true
		}
	}
	compact := strings.Join(words, "")
	for _, p := range credentialParts {
		if strings.Contains(compact, p) {
			return true
		}
	}
	for _, p := range credentialSuffixes {
		if strings.HasSuffix(compact, p) {
			return true
		}
	}
	return false
}

// cutURL drops the query and fragment of a URL, and the user info when
// dropUser is set. The scheme and path stay.
func cutURL(t string, dropUser bool) string {
	i := strings.Index(t, "://")
	rest := t[i+3:]
	authority, path := rest, ""
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		authority, path = rest[:end], rest[end:]
	}
	if at := strings.LastIndex(authority, "@"); at >= 0 && dropUser {
		authority = authority[at+1:]
	}
	if end := strings.IndexAny(path, "?#"); end >= 0 {
		path = path[:end]
	}
	return t[:i+3] + authority + path
}

// withoutCredentials drops what must not be matched from a setting: user
// info and query of a URL, credential entries of key/value settings and JSON
// (nested too). A JSON setting that cannot be cleaned within the depth bound
// is dropped whole.
func withoutCredentials(v string) string {
	return withoutCredentialsAt(v, 0)
}

func withoutCredentialsAt(v string, depth int) string {
	t := strings.TrimSpace(v)
	switch {
	case strings.HasPrefix(t, "{"), strings.HasPrefix(t, "["):
		clean, ok := scrubJSON(json.RawMessage(t), depth)
		if !ok {
			return ""
		}
		return string(clean)
	case isURLSetting(t):
		return cutURL(t, len(urlDBHosts(t)) > 0)
	case strings.Contains(t, "="):
		sep := unicode.IsSpace
		if strings.Contains(t, ";") {
			sep = func(r rune) bool { return r == ';' }
		}
		var kept []string
		dropped := false
		for _, token := range splitOutsideQuotes(t, sep) {
			k, _, _ := strings.Cut(token, "=")
			if isCredentialName(strings.TrimSpace(k)) {
				dropped = true
				continue
			}
			kept = append(kept, token)
		}
		if dropped {
			return strings.Join(kept, ";")
		}
	}
	return v
}

// scrubJSON removes credential fields at any depth, and cleans string values
// that hold a URL or key/value setting. It fails closed: invalid JSON or
// nesting past dbJSONDepth (objects, arrays and strings) reports false.
func scrubJSON(raw json.RawMessage, depth int) (json.RawMessage, bool) {
	if depth > dbJSONDepth {
		return nil, false
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil, false
	}
	switch trimmed[0] {
	case '{':
		var obj map[string]json.RawMessage
		if json.Unmarshal(raw, &obj) != nil {
			return nil, false
		}
		for k, item := range obj {
			if isCredentialName(k) {
				delete(obj, k)
				continue
			}
			clean, ok := scrubJSON(item, depth+1)
			if !ok {
				return nil, false
			}
			obj[k] = clean
		}
		out, err := json.Marshal(obj)
		return out, err == nil
	case '[':
		var list []json.RawMessage
		if json.Unmarshal(raw, &list) != nil {
			return nil, false
		}
		for i, item := range list {
			clean, ok := scrubJSON(item, depth+1)
			if !ok {
				return nil, false
			}
			list[i] = clean
		}
		out, err := json.Marshal(list)
		return out, err == nil
	case '"':
		var str string
		if json.Unmarshal(raw, &str) != nil {
			return nil, false
		}
		out, err := json.Marshal(withoutCredentialsAt(str, depth+1))
		return out, err == nil
	}
	return raw, json.Valid(raw)
}
