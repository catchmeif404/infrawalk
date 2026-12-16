package model

import (
	"fmt"
	"sort"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/lang"
)

// Attributes that carry host names.
const (
	attrRoutes = "routes"
	attrRecord = "record"
	attrValue  = "value"
	attrType   = "type"
)

// LinkVia marks connections the model infers from host names.
const LinkVia = "dns"

const cnameType = "CNAME"

// hostLinks connects a DNS record to the resource that serves its host name,
// across providers: each plugin reads one provider, so a Cloudflare record for
// api.example.com and the Railway service with that custom domain (or whose
// generated domain the record's CNAME points at) only meet here. The links
// are derived on every build and never written to a file.
func hostLinks(nodes []Node, edges []Edge) []Edge {
	servedBy := map[string][]Node{}
	for _, n := range nodes {
		for _, r := range n.Attrs[attrRoutes].List {
			if h := routeHost(r); h != "" {
				servedBy[h] = append(servedBy[h], n)
			}
		}
	}
	if len(servedBy) == 0 {
		return nil
	}
	exists := map[[2]NodeKey]bool{}
	for _, e := range edges {
		exists[[2]NodeKey{e.From, e.To}] = true
	}
	var out []Edge
	for _, n := range nodes {
		if n.Kind != lang.KindDNSRecord {
			continue
		}
		name := hostName(n.Attrs[attrRecord].Str)
		var hosts []string
		if name != "" {
			hosts = append(hosts, name)
		}
		if strings.EqualFold(n.Attrs[attrType].Str, cnameType) {
			if t := hostName(n.Attrs[attrValue].Str); t != "" {
				hosts = append(hosts, t)
			}
		}
		for _, h := range hosts {
			for _, target := range servedBy[h] {
				pair := [2]NodeKey{n.Key, target.Key}
				if target.Key == n.Key || exists[pair] {
					continue
				}
				exists[pair] = true
				out = append(out, Edge{
					Name:     fmt.Sprintf("host/%s->%s", name, target.Key),
					From:     n.Key,
					To:       target.Key,
					Kind:     "http",
					Via:      LinkVia,
					Evidence: fmt.Sprintf("%s is served by %s (host name match)", name, displayName(target)),
					Observed: true,
				})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// routeHost reduces a route such as "api.example.com/*" or
// "https://x.up.railway.app" to its host name.
func routeHost(route string) string {
	r := strings.TrimSpace(route)
	if i := strings.Index(r, "://"); i >= 0 {
		r = r[i+3:]
	}
	if i := strings.IndexAny(r, "/:"); i >= 0 {
		r = r[:i]
	}
	if strings.Contains(r, "*") {
		return "" // wildcard routes match too much to link
	}
	return hostName(r)
}

func hostName(h string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), "."))
}

func displayName(n Node) string {
	if t := n.Attrs[lang.AttrTitle].Str; t != "" {
		return t
	}
	return n.Name
}
