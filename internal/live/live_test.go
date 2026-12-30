package live

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var start = time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)

type clock struct{ t time.Time }

func testStore(t *testing.T) (*Store, *clock) {
	t.Helper()
	s, err := New(time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{start}
	s.now = func() time.Time { return c.t }
	s.SetKnown(map[string]string{"instance.a": "instance.a", "peer-a": "instance.a", "instance.b": "instance.b", "peer-b": "instance.b"})
	return s, c
}

func observe(s *Store, at time.Time, from, to string) {
	s.Add(Observation{At: at, From: from, To: to, Kind: "gossip"})
}

func TestLinkExpiresAndPeerGoesQuiet(t *testing.T) {
	s, c := testStore(t)
	observe(s, start, "peer-a", "instance.b")
	observe(s, start, "instance.a", "peer-b")
	got := s.Snapshot()
	if len(got.Links) != 1 || got.Links[0].From != "instance.a" || got.Links[0].To != "instance.b" || got.Links[0].Count != 2 {
		t.Fatalf("an id and a kind.name must make one link: %+v", got.Links)
	}
	c.t = start.Add(59 * time.Second)
	if got := s.Snapshot(); len(got.Links) != 1 || got.Peers[0].Quiet {
		t.Fatalf("link expired early: %+v", got)
	}
	c.t = start.Add(time.Minute)
	got = s.Snapshot()
	if len(got.Links) != 0 || len(got.Peers) != 2 || !got.Peers[0].Quiet || !got.Peers[1].Quiet {
		t.Fatalf("want no links and two quiet peers: %+v", got)
	}
}

func TestDirectionsStaySeparate(t *testing.T) {
	s, _ := testStore(t)
	observe(s, start, "peer-a", "peer-b")
	observe(s, start, "peer-b", "peer-a")
	if got := s.Snapshot().Links; len(got) != 2 {
		t.Fatalf("want both directions: %+v", got)
	}
}

func TestPeersOutsideTheMapAreOnlyCounted(t *testing.T) {
	s, _ := testStore(t)
	observe(s, start, "203.0.113.7:40001", "peer-a")
	observe(s, start, "203.0.113.8:40001", "peer-a")
	observe(s, start, "peer-a", "203.0.113.9:30303")
	observe(s, start, "203.0.113.7:1", "203.0.113.8:1")
	got := s.Snapshot()
	if len(got.Links) != 0 || len(got.Peers) != 1 || got.Peers[0].Inbound != 2 || got.Peers[0].Outbound != 1 || got.Peers[0].Quiet || got.Unlisted != 1 {
		t.Fatalf("unexpected snapshot: %+v", got)
	}
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "203.0.113") {
		t.Errorf("addresses of unlisted peers must not leave the server: %s", b)
	}
}

func TestSelfConnectionIsStillQuiet(t *testing.T) {
	s, _ := testStore(t)
	observe(s, start, "peer-a", "instance.a")
	if got := s.Snapshot(); !got.Peers[0].Quiet {
		t.Fatalf("a peer that only reaches itself is isolated: %+v", got)
	}
}

func TestTimes(t *testing.T) {
	s, _ := testStore(t)
	observe(s, start.Add(-time.Minute), "peer-a", "peer-b")
	observe(s, start.Add(2*time.Minute), "peer-a", "peer-b")
	if got := s.Snapshot(); len(got.Links) != 0 || got.Invalid != 1 {
		t.Fatalf("old lines are ignored, future ones invalid: %+v", got)
	}
	observe(s, start.Add(30*time.Second), "peer-a", "peer-b")
	observe(s, start.Add(-30*time.Second), "peer-a", "peer-b")
	l := s.Snapshot().Links[0]
	if !l.Last.Equal(start) || !l.First.Equal(start.Add(-30*time.Second)) {
		t.Fatalf("clock skew is clamped and late lines do not move last: %+v", l)
	}
}

func TestBadLinesAreCounted(t *testing.T) {
	s, _ := testStore(t)
	input := strings.Join([]string{
		"",
		"nope",
		`{"from":"peer-a","to":"peer-b"}`,
		`{"at":"2026-12-30T08:00:00Z","from":"peer-a","to":"ghp_` + strings.Repeat("a", 30) + `"}`,
		strings.Repeat("x", 3*maxLine),
		`{"at":"2026-12-30T08:00:00Z","from":"peer-a","to":"peer-b","extra":1}`,
	}, "\n")
	if err := s.Read(strings.NewReader(input)); err != nil {
		t.Fatal(err)
	}
	got := s.Snapshot()
	if got.Invalid != 4 || len(got.Links) != 1 || got.Links[0].Kind != defaultKind || !got.Ended {
		t.Fatalf("unexpected snapshot: %+v", got)
	}
}

func TestLimit(t *testing.T) {
	s, c := testStore(t)
	for i := range maxLinks + 5 {
		observe(s, start, fmt.Sprint("x", i), "peer-a")
	}
	if got := s.Snapshot(); got.Dropped != 5 || got.Peers[0].Inbound != maxLinks {
		t.Fatalf("dropped %d, inbound %d", got.Dropped, got.Peers[0].Inbound)
	}
	c.t = start.Add(time.Minute)
	observe(s, c.t, "peer-a", "peer-b")
	if got := s.Snapshot(); len(got.Links) != 1 {
		t.Fatal("expired links must make room")
	}
}

func TestTTLRange(t *testing.T) {
	for _, ttl := range []time.Duration{0, -time.Second, 25 * time.Hour} {
		if _, err := New(ttl); err == nil {
			t.Errorf("New(%s) accepted", ttl)
		}
	}
}

func TestFollow(t *testing.T) {
	s, err := New(time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	s.SetKnown(map[string]string{"a": "a", "b": "b", "c": "c", "d": "d"})
	path := filepath.Join(t.TempDir(), "live.ndjson")
	line := func(from, to string) string {
		return fmt.Sprintf("{\"at\":%q,\"from\":%q,\"to\":%q}\n", time.Now().Format(time.RFC3339Nano), from, to)
	}
	write := func(flag int, text string) {
		t.Helper()
		f, err := os.OpenFile(path, flag|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(text); err != nil {
			t.Fatal(err)
		}
	}
	wait := func(n int) {
		t.Helper()
		for range 100 {
			if len(s.Snapshot().Links) == n {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("want %d links, got %+v", n, s.Snapshot())
	}
	write(os.O_TRUNC, line("a", "b"))
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Follow(ctx, path) }()
	wait(1)
	// A line written in two parts.
	next := line("b", "c")
	write(os.O_APPEND, next[:20])
	time.Sleep(2 * pollEvery)
	write(os.O_APPEND, next[20:])
	wait(2)
	// Rotated away and created again.
	if err := os.Rename(path, path+".1"); err != nil {
		t.Fatal(err)
	}
	write(os.O_TRUNC, line("c", "d"))
	wait(3)
	stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := s.Snapshot(); got.Invalid != 0 {
		t.Fatalf("invalid lines: %d", got.Invalid)
	}
	if err := s.Follow(context.Background(), path+".missing"); err == nil {
		t.Error("a missing file must be an error")
	}
}
