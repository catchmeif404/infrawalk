package configinfer

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/model"
)

type category int

const (
	catDBURL category = iota + 1
	catDBHost
	catDBARN
	catS3
)

// allowedKeys is the only set of config keys that is ever read (normalized:
// lower case, no '-' or '_'). Credential keys are deliberately absent.
var allowedKeys = map[string]category{
	"spring.datasource.url":            catDBURL,
	"spring.datasource.jdbcurl":        catDBURL,
	"spring.datasource.hikari.jdbcurl": catDBURL,
	"spring.r2dbc.url":                 catDBURL,
	"quarkus.datasource.jdbc.url":      catDBURL,
	"quarkus.datasource.reactive.url":  catDBURL,
	"datasource.url":                   catDBURL,
	"datasource.jdbcurl":               catDBURL,
	"database.url":                     catDBURL,
	"db.url":                           catDBURL,
	"spring.datasource.host":           catDBHost,
	"spring.datasource.hostname":       catDBHost,
	"spring.r2dbc.host":                catDBHost,
	"datasource.host":                  catDBHost,
	"database.host":                    catDBHost,
	"database.hostname":                catDBHost,
	"db.host":                          catDBHost,
	"database.arn":                     catDBARN,
	"db.arn":                           catDBARN,
	"rds.arn":                          catDBARN,
	"aws.rds.arn":                      catDBARN,
	"aws.rds.resourcearn":              catDBARN,
	"aws.s3.bucket":                    catS3,
	"aws.s3.bucketname":                catS3,
	"aws.s3.bucketurl":                 catS3,
	"aws.s3.url":                       catS3,
	"aws.s3.uri":                       catS3,
	"cloud.aws.s3.bucket":              catS3,
	"spring.cloud.aws.s3.bucket":       catS3,
	"s3.bucket":                        catS3,
	"s3.bucketname":                    catS3,
	"s3.bucketurl":                     catS3,
	"s3.url":                           catS3,
	"s3.uri":                           catS3,
	"app.s3.bucket":                    catS3,
	"app.s3.bucketname":                catS3,
	"storage.s3.bucket":                catS3,
	"storage.s3.bucketname":            catS3,
	"storage.bucket":                   catS3,
	"storage.bucketname":               catS3,
	"bucket.name":                      catS3,
}

// RejectReason says why a config value was not used.
type RejectReason string

const (
	RejectPlaceholder RejectReason = "placeholder"
	RejectCredential  RejectReason = "credential"
	RejectConflict    RejectReason = "conflicting_values"
	RejectMalformed   RejectReason = "malformed"
	RejectAmbiguous   RejectReason = "ambiguous_match"
)

// Class is the kind of evidence a match rests on.
type Class string

const (
	ClassRDSARN  Class = "rds_arn"
	ClassRDSHost Class = "rds_endpoint_hostname"
	ClassS3Name  Class = "s3_bucket_name"
	ClassS3URI   Class = "s3_uri"
	ClassS3URL   Class = "s3_url"
	ClassS3ARN   Class = "s3_arn"
)

var (
	rdsARNRe        = regexp.MustCompile(`^arn:aws[a-z-]*:rds:([a-z0-9-]+):[0-9]{12}:db:([A-Za-z][A-Za-z0-9-]*)$`)
	rdsClusterARNRe = regexp.MustCompile(`^arn:(aws[a-z-]*):rds:([a-z0-9-]+):[0-9]{12}:cluster:([A-Za-z][A-Za-z0-9-]*)$`)
	hashLabelRe     = regexp.MustCompile(`^[a-z0-9]{8,20}$`)
	clusterLabelRe  = regexp.MustCompile(`^cluster(?:-ro)?-[a-z0-9]{8,20}$`)
	regionRe        = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]$`)
	idLabelRe       = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
	bucketRe        = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	dbSchemeRe      = regexp.MustCompile(`^(?i)(?:(?:jdbc|r2dbc):[a-z0-9:+._-]+|postgres|postgresql|mysql)$`)
	s3HostRe        = regexp.MustCompile(`^(?:(.+)\.)?s3(?:[.-]dualstack)?(?:[.-][a-z]{2}(?:-[a-z]+)+-[0-9])?\.amazonaws\.com$`)
	s3ARNPrefix     = "arn:aws:s3:::"
)

var credWords = []string{"password", "passwd", "pwd", "user", "secret", "token", "credential", "signature", "key", "auth"}

// hit is one proposed link before names are attached.
type hit struct {
	target model.NodeKey
	kind   string
	class  Class
	review bool
}

// index holds the known targets by their match keys.
type index struct {
	dbARN   map[string][]model.NodeKey
	dbHost  map[string][]model.NodeKey // region/identifier (DB instances)
	cluster map[string][]model.NodeKey // region/name (DB clusters, partition aws only)
	buckets map[string][]model.NodeKey
}

func newIndex(nodes []model.Node) *index {
	ix := &index{dbARN: map[string][]model.NodeKey{}, dbHost: map[string][]model.NodeKey{}, cluster: map[string][]model.NodeKey{}, buckets: map[string][]model.NodeKey{}}
	for _, n := range nodes {
		switch n.Kind {
		case "database":
			if m := rdsARNRe.FindStringSubmatch(n.ID); m != nil {
				ix.dbARN[n.ID] = append(ix.dbARN[n.ID], n.Key)
				k := m[1] + "/" + strings.ToLower(m[2])
				ix.dbHost[k] = append(ix.dbHost[k], n.Key)
			} else if m := rdsClusterARNRe.FindStringSubmatch(n.ID); m != nil {
				ix.dbARN[n.ID] = append(ix.dbARN[n.ID], n.Key)
				if m[1] == "aws" { // *.rds.amazonaws.com is the aws partition only
					k := m[2] + "/" + strings.ToLower(m[3])
					ix.cluster[k] = append(ix.cluster[k], n.Key)
				}
			}
		case "bucket":
			if name, ok := strings.CutPrefix(n.ID, s3ARNPrefix); ok && bucketRe.MatchString(name) {
				ix.buckets[name] = append(ix.buckets[name], n.Key)
			}
		}
	}
	return ix
}

// classify turns one value into at most one hit, or a reason it was not used.
// matched is false when the value was fine but names nothing on the map.
func (ix *index) classify(v rawValue) (h hit, matched bool, rej RejectReason) {
	if v.Conflict {
		return h, false, RejectConflict
	}
	val := v.Value
	if val == "" || len(val) > 512 || strings.ContainsAny(val, "${}`<>|\\ \t\r\n\"'") || strings.Contains(val, "%(") {
		if strings.ContainsAny(val, "${}`<>") || strings.Contains(val, "%(") {
			return h, false, RejectPlaceholder
		}
		return h, false, RejectMalformed
	}
	switch v.Cat {
	case catDBARN:
		return ix.pick(ix.dbARN[val], hit{kind: "sql", class: ClassRDSARN})
	case catDBHost:
		return ix.dbByHost(strings.ToLower(val))
	case catDBURL:
		host, rej := dbURLHost(val)
		if rej != "" {
			return h, false, rej
		}
		return ix.dbByHost(host)
	case catS3:
		return ix.s3(val)
	}
	return h, false, RejectMalformed
}

func (ix *index) pick(keys []model.NodeKey, base hit) (hit, bool, RejectReason) {
	switch len(keys) {
	case 0:
		return hit{}, false, ""
	case 1:
		base.target = keys[0]
		return base, true, ""
	}
	return hit{}, false, RejectAmbiguous
}

// dbByHost matches an endpoint-shaped RDS hostname. A hostname never proves
// the account, so the result is always a review item.
func (ix *index) dbByHost(host string) (hit, bool, RejectReason) {
	labels := strings.Split(host, ".")
	if len(labels) != 6 || labels[3] != "rds" || labels[4] != "amazonaws" || labels[5] != "com" ||
		!idLabelRe.MatchString(labels[0]) || !regionRe.MatchString(labels[2]) {
		return hit{}, false, ""
	}
	if clusterLabelRe.MatchString(labels[1]) {
		return ix.pick(ix.cluster[labels[2]+"/"+labels[0]], hit{kind: "sql", class: ClassRDSHost, review: true})
	}
	if !hashLabelRe.MatchString(labels[1]) {
		return hit{}, false, ""
	}
	return ix.pick(ix.dbHost[labels[2]+"/"+labels[0]], hit{kind: "sql", class: ClassRDSHost, review: true})
}

// dbURLHost extracts the host of a jdbc:/r2dbc:/postgres(ql)/mysql URL, refusing credentials.
func dbURLHost(v string) (string, RejectReason) {
	i := strings.Index(v, "://")
	if i < 0 || !dbSchemeRe.MatchString(v[:i]) {
		return "", RejectMalformed
	}
	rest := v[i+3:]
	end := strings.IndexAny(rest, "/?#;")
	auth, tail := rest, ""
	if end >= 0 {
		auth, tail = rest[:end], rest[end:]
	}
	if strings.Contains(auth, "@") || hasCredParam(tail) {
		return "", RejectCredential
	}
	if auth == "" || strings.ContainsAny(auth, ",()[]") {
		return "", RejectMalformed
	}
	host := auth
	if j := strings.LastIndex(auth, ":"); j >= 0 {
		host = auth[:j]
		if p := auth[j+1:]; p == "" || strings.Trim(p, "0123456789") != "" {
			return "", RejectMalformed
		}
	}
	return strings.ToLower(host), ""
}

func hasCredParam(tail string) bool {
	for _, p := range strings.FieldsFunc(tail, func(r rune) bool { return strings.ContainsRune("?&;#/", r) }) {
		k, _, ok := strings.Cut(p, "=")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(k))
		for _, w := range credWords {
			if strings.Contains(k, w) {
				return true
			}
		}
	}
	return false
}

// s3 matches a bucket name, s3:// URI, S3 ARN or exact AWS S3 HTTP(S) URL.
func (ix *index) s3(val string) (hit, bool, RejectReason) {
	base := hit{kind: "s3"}
	name := ""
	switch {
	case strings.HasPrefix(val, s3ARNPrefix):
		name, base.class = strings.TrimPrefix(val, s3ARNPrefix), ClassS3ARN
		if strings.Contains(name, "/") {
			return hit{}, false, RejectMalformed
		}
	case !strings.Contains(val, ":") && !strings.Contains(val, "/"):
		name, base.class = val, ClassS3Name
	default:
		u, err := url.Parse(val)
		if err != nil || u.Host == "" {
			return hit{}, false, RejectMalformed
		}
		if u.User != nil || u.RawQuery != "" && hasCredParam(u.RawQuery) {
			return hit{}, false, RejectCredential
		}
		switch strings.ToLower(u.Scheme) {
		case "s3", "s3a", "s3n":
			name, base.class = u.Host, ClassS3URI
		case "http", "https":
			base.class = ClassS3URL
			host := strings.ToLower(u.Hostname())
			m := s3HostRe.FindStringSubmatch(host)
			if m == nil {
				return hit{}, false, ""
			}
			name = m[1]
			if name == "" { // path style: first path segment
				name, _, _ = strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
			}
		default:
			return hit{}, false, RejectMalformed
		}
	}
	if !bucketRe.MatchString(name) {
		return hit{}, false, ""
	}
	return ix.pick(ix.buckets[name], base)
}
