package model

import (
	"crypto/sha256"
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

// Older snapshots encoded security group permissions as application calls
// and sometimes emitted the same route twice. Upgrade observed rules and their copies;
// keep hand-written connections and independent protocols intact.
func normalizePermissions(edges []Edge, copied bool) []Edge {
	type pair struct{ from, to NodeKey }
	primary := make(map[pair]int)
	for i, e := range edges {
		if !e.Observed && (!copied || e.Via == "manual" || e.Via == "") {
			continue
		}
		if e.Via == "security_group" || e.Via == "nat_ip" {
			if strings.Contains(e.Evidence, "; variable ") {
				edges[i].Via = "env"
			} else {
				edges[i].Kind = "network_allow"
				continue
			}
		}
		primary[pair{e.From, e.To}] = i
	}
	drop := map[int]bool{}
	for index, e := range edges {
		if (e.Observed || copied) && e.Kind == "network_allow" && (e.Via == "security_group" || e.Via == "nat_ip") {
			if i, ok := primary[pair{e.From, e.To}]; ok {
				if e.Evidence != "" {
					edges[i].Evidence = strings.TrimPrefix(edges[i].Evidence+"; "+e.Evidence, "; ")
				}
				drop[index] = true
			}
		}
	}
	out := edges[:0]
	for i, e := range edges {
		if !drop[i] {
			out = append(out, e)
		}
	}
	return out
}

// Resolve deployment endpoints through the provider's route, or through a
// DNS record with a known target. Only unique, non-self resolutions qualify.
func endpointLinks(nodes []Node, edges []Edge) []Edge {
	byHost := map[string]NodeKey{}
	names := map[string]string{}
	records := map[NodeKey]string{}
	register := func(host string, key NodeKey) {
		if host == "" {
			return
		}
		hash := fmt.Sprintf("%x", sha256.Sum256([]byte(host)))
		if prev, ok := byHost[hash]; ok && prev != key {
			byHost[hash] = ""
			return
		}
		names[hash] = host
		byHost[hash] = key
	}
	for _, n := range nodes {
		if n.Kind == lang.KindDNSRecord {
			records[n.Key] = hostName(n.Attrs[attrRecord].Str)
			continue
		}
		for _, route := range n.Attrs[attrRoutes].List {
			register(routeHost(route), n.Key)
		}
		if n.Kind == lang.KindWebsite || n.Kind == lang.KindService || n.Kind == lang.KindFunction {
			register(routeHost(n.Attrs["url"].Str), n.Key)
		}
		if n.Kind == lang.KindLoadBalancer {
			register(hostName(n.Attrs["dns_name"].Str), n.Key)
		}
	}
	seen := map[[2]NodeKey]bool{}
	for _, e := range edges {
		seen[[2]NodeKey{e.From, e.To}] = true
		if host := records[e.From]; host != "" && (e.Kind == "dns" || e.Kind == "http") && records[e.To] == "" {
			register(host, e.To)
		}
	}
	var out []Edge
	for _, n := range nodes {
		byTarget := map[NodeKey]int{}
		for _, hash := range n.Attrs["endpoint_hashes"].List {
			to := byHost[hash]
			if to == "" || to == n.Key || seen[[2]NodeKey{n.Key, to}] {
				continue
			}
			i, ok := byTarget[to]
			if !ok {
				i = len(out)
				byTarget[to] = i
				out = append(out, Edge{Name: fmt.Sprintf("endpoint/%s->%s", n.Key, to), From: n.Key, To: to, Kind: "http", Via: "env", Evidence: "Production API endpoint matches a configured host", Observed: true})
			}
			out[i].Hosts = append(out[i].Hosts, names[hash])
		}
	}
	return out
}
