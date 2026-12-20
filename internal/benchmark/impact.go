package benchmark

import (
	"slices"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/model"
)

// link says: when failed goes down, affected is hurt.
type link struct {
	failed, affected model.NodeKey
	// hosts are the known hosts of the connection; viaALB marks a shared
	// load balancer rule, which narrows what can be reached on the way back.
	hosts  []string
	viaALB bool
	// viaEnv marks an endpoint taken from configuration; without a known host
	// it cannot be placed behind one rule of a shared load balancer.
	viaEnv bool
	// reversed is true for queue -> consumer, where the consumer depends on the queue.
	reversed bool
}

func runtimeKind(kind string) bool {
	switch kind {
	case kindNetworkAllow, kindDeploy, kindDNS, kindSecret:
		return false
	}
	return true
}

func (g graph) links() []link {
	var out []link
	for _, e := range g.m.Edges {
		from, ok1 := g.byKey[e.From]
		to, ok2 := g.byKey[e.To]
		if !runtimeKind(e.Kind) || !ok1 || !ok2 || e.From == e.To {
			continue
		}
		l := link{failed: e.To, affected: e.From, hosts: edgeHosts(e, from, to), viaALB: e.Via == viaALBRule, viaEnv: e.Via == viaEnv}
		if e.Kind == kindQueue && from.Kind == lang.KindQueue {
			l.failed, l.affected, l.reversed = e.From, e.To, true
		}
		out = append(out, l)
	}
	return out
}

// edgeHosts lists the known, lower-case hosts of an edge.
func edgeHosts(e model.Edge, from, to model.Node) []string {
	var hosts []string
	switch {
	case e.Via == viaALBRule:
		hosts = ruleHosts(from, to)
	default:
		for _, h := range e.Hosts {
			hosts = append(hosts, strings.ToLower(h))
		}
		if from.Kind == lang.KindDNSRecord {
			if h := strings.ToLower(strings.TrimSuffix(from.Attrs["record"].Str, ".")); h != "" {
				hosts = append(hosts, h)
			}
		}
	}
	slices.Sort(hosts)
	return slices.Compact(hosts)
}

// ruleHosts reads the hosts of the listener rules of lb that forward to target.
func ruleHosts(lb, target model.Node) []string {
	var hosts []string
	for _, listener := range lb.Nested {
		if listener.Type != "listener" {
			continue
		}
		for _, rule := range listener.Body.Nested {
			for _, ref := range rule.Body.Attrs["forward"].Refs {
				if (ref.ByID && ref.ID == target.ID) || (!ref.ByID && ref.String() == string(target.Key)) {
					for _, h := range strings.Split(rule.Body.Attrs["host"].Str, ",") {
						if h = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), ".")); h != "" {
							hosts = append(hosts, h)
						}
					}
				}
			}
		}
	}
	return hosts
}

// reaches tells whether the link can go through a shared load balancer rule
// that serves allowed (empty: any host). Same rule as the World view: a link
// without a known host passes unless it comes from an env endpoint.
func (l link) reaches(allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	if len(l.hosts) == 0 {
		return !l.viaEnv
	}
	return intersects(allowed, l.hosts)
}

func intersects(a, b []string) bool {
	for _, x := range a {
		if slices.Contains(b, x) {
			return true
		}
	}
	return false
}

// impact returns every distinct (failed, affected) pair reached over runtime
// links. Each failed node is walked once per state, so cycles end.
func (g graph) impact() map[[2]int32]bool {
	byFailed := map[model.NodeKey][]link{}
	for _, l := range g.links() {
		byFailed[l.failed] = append(byFailed[l.failed], l)
	}
	type state struct {
		node model.NodeKey
		via  string // hosts of the shared load balancer rule we came through
	}
	out := map[[2]int32]bool{}
	for _, start := range g.m.Nodes {
		seen := map[state]bool{{node: start.Key}: true}
		queue := []state{{node: start.Key}}
		for len(queue) > 0 {
			s := queue[0]
			queue = queue[1:]
			var allowed []string
			if s.via != "" {
				allowed = strings.Split(s.via, ",")
			}
			for _, l := range byFailed[s.node] {
				if !l.reversed && !l.reaches(allowed) {
					continue
				}
				next := state{node: l.affected}
				if l.viaALB && !l.reversed {
					next.via = strings.Join(l.hosts, ",")
				}
				if seen[next] {
					continue
				}
				seen[next] = true
				queue = append(queue, next)
				if l.affected != start.Key {
					out[[2]int32{g.num[start.Key], g.num[l.affected]}] = true
				}
			}
		}
	}
	return out
}
