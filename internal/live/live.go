// Package live keeps short-lived runtime observations ("A talked to B just
// now") next to the map. Observations never change the map: they add no
// resources, are never written to files, and disappear after a TTL. See
// docs/LIVE.md.
package live

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/catchmeif404/infrawalk/internal/secrets"
)

const (
	// DefaultTTL is how long a connection stays after it was last observed.
	DefaultTTL = time.Minute
	// maxLinks bounds the connections kept at once.
	maxLinks = 20000
	// maxName bounds an endpoint name, maxLabel a kind or source label.
	maxName  = 512
	maxLabel = 64
	// maxSkew is how far ahead of this machine's clock a time may be.
	maxSkew = time.Minute
	// defaultKind names an observation without a kind.
	defaultKind = "other"
)

// Observation is one input line: From opened or used a connection to To.
type Observation struct {
	At     time.Time `json:"at"`
	From   string    `json:"from"`
	To     string    `json:"to"`
	Kind   string    `json:"kind"`
	Source string    `json:"source"`
}

// Parse reads one line. Unknown fields are ignored, so existing JSON logs can
// carry more than infrawalk needs. Errors never quote the line.
func Parse(line []byte) (Observation, error) {
	var o Observation
	if err := json.Unmarshal(line, &o); err != nil {
		return o, errors.New("not a JSON object with at, from and to")
	}
	if o.At.IsZero() || o.From == "" || o.To == "" {
		return o, errors.New("at, from and to are required")
	}
	if len(o.From) > maxName || len(o.To) > maxName || len(o.Kind) > maxLabel || len(o.Source) > maxLabel {
		return o, errors.New("a field is too long")
	}
	for _, s := range []string{o.From, o.To, o.Kind, o.Source} {
		if len(secrets.Find(s)) > 0 {
			return o, errors.New("a field looks like a credential")
		}
	}
	if o.Kind == "" {
		o.Kind = defaultKind
	}
	return o, nil
}

type linkKey struct{ from, to, kind string }

type link struct {
	first, last time.Time
	count       int
	source      string
}

// Store holds the observations of one run. It is safe for concurrent use.
type Store struct {
	ttl time.Duration
	now func() time.Time

	mu    sync.Mutex
	known map[string]string // resource key or id → resource key
	links map[linkKey]*link
	seen  map[string]time.Time // resource key → last observation in this run

	invalid, dropped int
	ended            bool
}

// New makes a store whose connections expire ttl after they were last seen.
func New(ttl time.Duration) (*Store, error) {
	if ttl < time.Second || ttl > 24*time.Hour {
		return nil, fmt.Errorf("the live TTL must be between 1s and 24h, not %s", ttl)
	}
	return &Store{ttl: ttl, now: time.Now, known: map[string]string{}, links: map[linkKey]*link{}, seen: map[string]time.Time{}}, nil
}

// SetKnown replaces the names observations are matched against: every
// resource key and id, each mapped to the resource key.
func (s *Store) SetKnown(names map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.known = names
}

// Line adds one input line. Blank lines are skipped, bad ones only counted.
func (s *Store) Line(line []byte) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return
	}
	o, err := Parse(line)
	if err != nil {
		s.reject()
		return
	}
	s.Add(o)
}

func (s *Store) reject() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.invalid++
}

// end records that the input will bring nothing more.
func (s *Store) end() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ended = true
}

// Add records an observation. One older than the TTL is ignored.
func (s *Store) Add(o Observation) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if o.At.After(now.Add(maxSkew)) {
		s.invalid++
		return
	}
	if o.At.After(now) {
		o.At = now
	}
	if now.Sub(o.At) >= s.ttl {
		return
	}
	k := linkKey{s.name(o.From), s.name(o.To), o.Kind}
	l := s.links[k]
	if l == nil {
		if len(s.links) >= maxLinks {
			s.prune(now)
		}
		if len(s.links) >= maxLinks {
			s.dropped++
			return
		}
		l = &link{first: o.At, last: o.At}
		s.links[k] = l
	}
	l.count++
	if !o.At.Before(l.last) {
		l.last, l.source = o.At, o.Source
	}
	if o.At.Before(l.first) {
		l.first = o.At
	}
	for _, name := range []string{o.From, o.To} {
		if key, ok := s.known[name]; ok && o.At.After(s.seen[key]) {
			s.seen[key] = o.At
		}
	}
}

// name folds the names of one resource together, so an id and a kind.name
// for the same peer make one connection.
func (s *Store) name(raw string) string {
	if key, ok := s.known[raw]; ok {
		return key
	}
	return raw
}

func (s *Store) prune(now time.Time) {
	for k, l := range s.links {
		if now.Sub(l.last) >= s.ttl {
			delete(s.links, k)
		}
	}
}

// Link is a current connection between two resources on the map.
type Link struct {
	From   string    `json:"from"`
	To     string    `json:"to"`
	Kind   string    `json:"kind"`
	Source string    `json:"source,omitempty"`
	First  time.Time `json:"first"`
	Last   time.Time `json:"last"`
	Count  int       `json:"count"`
}

// Peer is a resource observed at least once in this run. Inbound and Outbound
// count the current peers that are not on the map; their names stay here.
type Peer struct {
	Key      string    `json:"key"`
	Last     time.Time `json:"last"`
	Inbound  int       `json:"inbound"`
	Outbound int       `json:"outbound"`
	// Quiet is true when no connection was observed within the TTL.
	Quiet bool `json:"quiet"`
}

// Snapshot is what the viewer polls.
type Snapshot struct {
	Now        time.Time `json:"now"`
	TTLSeconds float64   `json:"ttlSeconds"`
	Links      []Link    `json:"links"`
	Peers      []Peer    `json:"peers"`
	// Unlisted counts current connections with neither end on the map.
	Unlisted int  `json:"unlisted"`
	Invalid  int  `json:"invalid"`
	Dropped  int  `json:"dropped"`
	Ended    bool `json:"ended"`
}

// Snapshot returns the connections observed within the TTL.
func (s *Store) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.prune(now)
	out := Snapshot{Now: now, TTLSeconds: s.ttl.Seconds(), Links: []Link{}, Peers: []Peer{}, Invalid: s.invalid, Dropped: s.dropped, Ended: s.ended}
	onMap := map[string]bool{}
	for _, key := range s.known {
		onMap[key] = true
	}
	inbound, outbound := map[string]map[string]bool{}, map[string]map[string]bool{}
	active := map[string]bool{}
	for k, l := range s.links {
		from, to := s.name(k.from), s.name(k.to)
		switch {
		case onMap[from] && onMap[to]:
			out.Links = append(out.Links, Link{From: from, To: to, Kind: k.kind, Source: l.source, First: l.first, Last: l.last, Count: l.count})
			// A resource talking to itself is not connected to a peer.
			if from != to {
				active[from], active[to] = true, true
			}
		case onMap[from]:
			add(outbound, from, to)
			active[from] = true
		case onMap[to]:
			add(inbound, to, from)
			active[to] = true
		default:
			out.Unlisted++
		}
	}
	for key, last := range s.seen {
		if onMap[key] {
			out.Peers = append(out.Peers, Peer{Key: key, Last: last, Inbound: len(inbound[key]), Outbound: len(outbound[key]), Quiet: !active[key]})
		}
	}
	sort.Slice(out.Links, func(i, j int) bool {
		a, b := out.Links[i], out.Links[j]
		return strings.Join([]string{a.From, a.To, a.Kind}, "\x00") < strings.Join([]string{b.From, b.To, b.Kind}, "\x00")
	})
	sort.Slice(out.Peers, func(i, j int) bool { return out.Peers[i].Key < out.Peers[j].Key })
	return out
}

func add(m map[string]map[string]bool, key, peer string) {
	if m[key] == nil {
		m[key] = map[string]bool{}
	}
	m[key][peer] = true
}
