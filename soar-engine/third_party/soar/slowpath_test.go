package soar

import (
	"context"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"slices"
	"testing"
	"time"
)

// A resolver slower than the initial rto still carries the tunnel: its answers arrive after
// their queries expired, and the client learns the path's round trip from them rather than
// writing every query off as lost. Answers here take 1.4 to 1.8 s against a first rto of 1 s.
func TestSlowResolverLearnsItsRoundTrip(t *testing.T) {
	srv, pub := startServer(t)
	res := lossyForwarder(t, srv, 0, 700*time.Millisecond, 200*time.Millisecond)
	c, err := NewClient(Config{Zone: testZone, ServerKey: pub, Resolvers: []string{res}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	origin := startOrigin(t)
	if d := fetch(t, c, origin, 4000); d > 45*time.Second {
		t.Fatalf("4 KB took %v", d)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var srtt time.Duration
	for _, p := range c.paths {
		if p.hasRTT && p.tcp == nil {
			srtt = p.srtt
		}
	}
	if srtt < time.Second {
		t.Fatalf("the path's srtt is %v; it should have learned a round trip over 1 s", srtt)
	}
}

// A path slower than the old 3 s cap: answers take 3.4 to 4 s, so rto has to grow past 3 s, or
// every query on it expires before its answer and the stream's destination never reaches the
// server.
func TestVerySlowResolverNeedsAHigherRTOCap(t *testing.T) {
	srv, pub := startServer(t)
	res := lossyForwarder(t, srv, 0, 1700*time.Millisecond, 300*time.Millisecond)
	c, err := NewClient(Config{Zone: testZone, ServerKey: pub, Resolvers: []string{res}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fetch(t, c, startOrigin(t), 100)
}

// A late answer is a sample only while nothing on the path answers in time: on a path that does,
// it may be a resolver's own retry, whose round trip says nothing about the path.
func TestLateAnswerSampledOnlyWhenNothingCameInTime(t *testing.T) {
	sent := time.Unix(100, 0)
	p := &path{}
	p.onLate(sent, 2*time.Second)
	if !p.hasRTT || p.srtt != 2*time.Second {
		t.Fatalf("a late answer on a path with nothing on time since: srtt %v, want 2s", p.srtt)
	}

	p = &path{srtt: 100 * time.Millisecond, rttvar: 50 * time.Millisecond, hasRTT: true, consec: 3, lastSuccess: sent.Add(time.Second)}
	p.onLate(sent, 2*time.Second)
	if p.srtt != 100*time.Millisecond {
		t.Fatalf("a late answer on a path answering on time moved srtt to %v", p.srtt)
	}

	// A quiet fast path with one query out and one loss: nothing else could have answered in
	// time, but a single expiry isn't evidence that rto is too short.
	p = &path{srtt: 100 * time.Millisecond, rttvar: 50 * time.Millisecond, hasRTT: true, consec: 1, lastSuccess: sent.Add(-time.Second)}
	p.onLate(sent, 2*time.Second)
	if p.srtt != 100*time.Millisecond {
		t.Fatalf("one late answer after a single loss moved srtt to %v", p.srtt)
	}
	p.consec = 2
	p.onLate(sent, 2*time.Second)
	if p.srtt == 100*time.Millisecond {
		t.Fatal("a late answer after a run of losses should be a sample")
	}
}

// A poll waits out the hold its header asks for, at most 1.5 s, not the configured Hold: with a
// longer Hold and a slow path's rto, a lost poll's retry could otherwise come after the session's
// liveness limit.
func TestPollTimeoutUsesTheEncodedHold(t *testing.T) {
	srv, pub := startServer(t)
	c, err := NewClient(Config{Zone: testZone, ServerKey: pub, Resolvers: []string{srv}, Hold: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	conn, err := c.DialContext(context.Background(), "tcp", startOrigin(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		for _, q := range c.pending {
			if q.poll && !q.expired {
				wait := q.deadline.Sub(q.sent)
				limit := q.p.rto() + 1500*time.Millisecond
				c.mu.Unlock()
				if wait > limit {
					t.Fatalf("a poll waits %v, more than rto plus the 1.5 s hold its header can ask for (%v)", wait, limit)
				}
				return
			}
		}
		c.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("no poll went out")
}

// An authenticated hello answered after it expired teaches its path the round trip, as a late
// data answer does.
func TestLateHelloAnswerIsAnRTTSample(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	c, err := NewClient(Config{Zone: testZone, ServerKey: pub, Resolvers: []string{"192.0.2.1:53"}, TCP: "off"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	eph, _ := ecdh.X25519().GenerateKey(rand.Reader)
	reply, _, _, err := serverHello(priv, eph.PublicKey().Bytes(), 7)
	if err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	p := c.paths[0]
	now := time.Now()
	const rtt = 2500 * time.Millisecond
	q := &pendingQuery{txn: 1, p: p, sess: &clientSession{ready: make(chan struct{}), eph: eph}, sent: now.Add(-rtt), hello: true, expired: true, errRcode: -1}
	c.pending[q.txn] = q
	c.onHelloLocked(q, reply, now)
	if !p.hasRTT || p.srtt != rtt {
		t.Fatalf("hasRTT=%v srtt=%v; want the late hello's %v", p.hasRTT, p.srtt, rtt)
	}
}

// A discovered resolver whose first queries all expired, but which then answered one late, isn't
// dropped before a query can use the timeout it learned; if it keeps failing, it still is.
func TestLateAnswerKeepsASlowCandidate(t *testing.T) {
	c := gapClient(t, Config{Resolvers: []string{"192.0.2.1:53"}, TCP: "off"})
	c.mu.Lock()
	defer c.mu.Unlock()
	enableDiscovery(c, 2, "192.0.2.2:53")
	now := time.Now()
	c.paths[0].verified = true
	c.discoverLocked(now)
	if len(c.paths) != 2 || !c.paths[1].candidate {
		t.Fatalf("no candidate added: %d paths", len(c.paths))
	}
	cand := c.paths[1]
	for range 3 {
		cand.onLoss(now)
	}
	cand.onLate(now.Add(-2500*time.Millisecond), 2500*time.Millisecond)
	c.discoverLocked(now)
	if len(c.paths) != 2 {
		t.Fatal("the candidate was dropped although it had just answered")
	}
	for range 3 {
		cand.onLoss(now)
	}
	c.discoverLocked(now)
	for _, p := range c.paths {
		if p == cand {
			t.Fatal("a candidate failing with its learned timeout was kept")
		}
	}
}

// A candidate that failed without an RTT estimate is kept for lateGrace, long enough for a probe
// on a 3 to 4 s path to be answered late; a dead one is still pruned once that has passed, even
// while it keeps probing, and one that already learned its RTT is pruned at once.
func TestFailedCandidateWaitsOutTheLateGrace(t *testing.T) {
	c := gapClient(t, Config{Resolvers: []string{"192.0.2.1:53"}, TCP: "off"})
	c.mu.Lock()
	defer c.mu.Unlock()
	enableDiscovery(c, 2, "192.0.2.2:53")
	now := time.Now()
	c.paths[0].verified = true
	c.discoverLocked(now)
	if len(c.paths) != 2 || !c.paths[1].candidate {
		t.Fatalf("no candidate added: %d paths", len(c.paths))
	}
	cand := c.paths[1]
	for range 3 {
		cand.onLoss(now)
	}
	c.discoverLocked(now)
	c.discoverLocked(now.Add(lateGrace - time.Millisecond))
	if len(c.paths) != 2 || c.paths[1] != cand {
		t.Fatal("dropped before a late answer could come")
	}
	// It keeps probing: a probe in flight, then expired.
	cand.inflight = 1
	c.discoverLocked(now.Add(time.Second))
	cand.inflight = 0
	cand.onLoss(now.Add(2 * time.Second))
	c.discoverLocked(now.Add(lateGrace + time.Millisecond))
	if slices.Contains(c.paths, cand) {
		t.Fatal("a dead candidate outlived the late grace")
	}

	enableDiscovery(c, 2, "192.0.2.3:53")
	now = now.Add(time.Minute)
	c.discoverLocked(now)
	if len(c.paths) != 2 {
		t.Fatalf("no second candidate added: %d paths", len(c.paths))
	}
	slow := c.paths[1]
	// Losses reset another way (AAAA after a refusal) give a fresh grace too.
	for range 3 {
		slow.onLoss(now)
	}
	c.discoverLocked(now)
	slow.outN, slow.outIdx, slow.consec = 0, 0, 0
	c.discoverLocked(now.Add(5 * time.Second))
	now = now.Add(5 * time.Second)
	for range 3 {
		slow.onLoss(now)
	}
	c.discoverLocked(now)
	slow.onLate(now.Add(-3500*time.Millisecond), 3500*time.Millisecond)
	c.discoverLocked(now.Add(lateGrace + time.Millisecond))
	if !slices.Contains(c.paths, slow) {
		t.Fatal("a slow candidate that answered late was dropped")
	}
	for range 3 {
		slow.onLoss(now)
	}
	c.discoverLocked(now.Add(lateGrace + 2*time.Millisecond))
	if slices.Contains(c.paths, slow) {
		t.Fatal("a candidate with an RTT estimate wasn't pruned at once")
	}
}

// A configured resolver's late answer clears its losses too, so pickPathLocked doesn't rank it
// behind dead resolvers for timeouts that were only too short for it.
func TestLateAnswerClearsAConfiguredPathsLosses(t *testing.T) {
	c := gapClient(t, Config{Resolvers: []string{"192.0.2.1:53"}, TCP: "auto"})
	c.mu.Lock()
	defer c.mu.Unlock()
	p := c.paths[0]
	now := time.Now()
	for range 3 {
		p.onLoss(now)
	}
	p.onLate(now.Add(-2500*time.Millisecond), 2500*time.Millisecond)
	if !p.hasRTT || p.outN != 0 || p.consec != 0 {
		t.Fatalf("hasRTT=%v outN=%d consec=%d; want the sample and the losses cleared", p.hasRTT, p.outN, p.consec)
	}
}

// A doomed candidate that then answers in time stops scheduling the grace's wake.
func TestVerifiedCandidateNoLongerWakesForItsGrace(t *testing.T) {
	c := gapClient(t, Config{Resolvers: []string{"192.0.2.1:53"}, TCP: "off"})
	c.mu.Lock()
	defer c.mu.Unlock()
	enableDiscovery(c, 2, "192.0.2.2:53")
	now := time.Now()
	c.paths[0].verified = true
	c.discoverLocked(now)
	cand := c.paths[1]
	for range 3 {
		cand.onLoss(now)
	}
	c.discoverLocked(now)
	cand.onSuccess(now, 300*time.Millisecond, c.cfg.MaxPathWindow)
	if d := c.nextDeadlineLocked(now.Add(lateGrace + time.Second)); d < 500*time.Millisecond {
		t.Fatalf("next wake in %v after the candidate was verified; the loop would spin", d)
	}
}

// A candidate waiting out its late grace still counts toward Concurrency, and is pruned when the
// grace ends even with a probe in flight.
func TestDoomedCandidateHoldsItsSlotUntilTheGraceEnds(t *testing.T) {
	c := gapClient(t, Config{Resolvers: []string{"192.0.2.1:53"}, TCP: "off"})
	c.mu.Lock()
	defer c.mu.Unlock()
	enableDiscovery(c, 3, "192.0.2.2:53", "192.0.2.3:53")
	c.cfg.Discovery.Concurrency = 1
	now := time.Now()
	c.paths[0].verified = true
	c.discoverLocked(now)
	if len(c.paths) != 2 {
		t.Fatalf("no candidate added: %d paths", len(c.paths))
	}
	cand := c.paths[1]
	for range 3 {
		cand.onLoss(now)
	}
	c.discoverLocked(now)
	cand.inflight = 1
	c.discoverLocked(now.Add(time.Second))
	if len(c.paths) != 2 || c.wantsCandidateLocked(now.Add(time.Second)) {
		t.Fatalf("%d paths; a doomed candidate must still hold its slot", len(c.paths))
	}
	if d := c.nextDeadlineLocked(now.Add(2500 * time.Millisecond)); d > lateGrace-2500*time.Millisecond+time.Millisecond {
		t.Fatalf("next wake in %v; want the grace's end", d)
	}
	c.discoverLocked(now.Add(lateGrace))
	if slices.Contains(c.paths, cand) {
		t.Fatal("not pruned when the grace ended, with a probe in flight")
	}
}
