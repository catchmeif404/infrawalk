package aws

import (
	"fmt"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/lang"
)

// Connection kinds and vias written by inference.
const (
	viaSG    = "security_group"
	viaNATIP = "nat_ip"
	viaALB   = "alb_rule"
)

// kindForTarget picks a connection kind from what is being reached.
func kindForTarget(k lang.Kind) string {
	switch k {
	case lang.KindDatabase:
		return "sql"
	case lang.KindCache:
		return "cache"
	case lang.KindService, lang.KindLoadBalancer, lang.KindInstance:
		return "http"
	}
	return "network_allow"
}

// inferSecurityGroups adds a connection from A to B when a security group of
// B allows traffic from a security group A uses, and from a NAT gateway to B
// when B allows that NAT's public IP. The evidence lists every rule that
// allows the pair, since one group often opens several ports.
func (c *collector) inferSecurityGroups() {
	type pair struct{ from, to, via string }
	var order []pair
	evidence := map[pair][]string{}
	note := func(p pair, e string) {
		if _, seen := evidence[p]; !seen {
			order = append(order, p)
		}
		for _, x := range evidence[p] {
			if x == e {
				return
			}
		}
		evidence[p] = append(evidence[p], e)
	}
	for _, target := range sortedKeys(c.sgOf) {
		for _, sg := range c.sgOf[target] {
			for _, rule := range c.sgRules[sg] {
				if rule.FromSG != "" {
					for _, src := range c.sgUsers[rule.FromSG] {
						if src != target {
							note(pair{src, target, viaSG}, fmt.Sprintf("%s allows %s %s from %s", sg, rule.Protocol, rule.Ports, rule.FromSG))
						}
					}
				}
				if ip, ok := strings.CutSuffix(rule.CIDR, "/32"); ok {
					if nat, found := c.natByIP[ip]; found {
						note(pair{nat, target, viaNATIP}, fmt.Sprintf("%s allows %s %s from %s (NAT public IP)", sg, rule.Protocol, rule.Ports, rule.CIDR))
					}
				}
			}
		}
	}
	for _, p := range order {
		kind := kindForTarget(c.kindOf[p.to])
		if p.via == viaNATIP {
			kind = "network_allow"
		}
		c.connection(c.regionOf[p.to], p.from, p.to, kind, p.via, strings.Join(evidence[p], "; "))
	}
}

// inferLoadBalancers adds a connection for every listener rule that forwards
// to a target group an ECS service is registered in.
func (c *collector) inferLoadBalancers() {
	for _, lb := range sortedKeys(c.albForwards) {
		seen := map[string]bool{}
		for _, f := range c.albForwards[lb] {
			if seen[f.Service] {
				continue
			}
			seen[f.Service] = true
			c.connection(c.regionOf[lb], lb, f.Service, "http", viaALB, f.Evidence)
		}
	}
}
