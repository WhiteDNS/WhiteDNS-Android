package soar

import (
	"testing"
	"time"
)

// A downstream packet on a path slower than LossTimeout isn't declared lost before its ack could
// arrive, and one on a path that stopped answering still is, within maxLossTimeout.
func TestLossTimeoutFollowsTheAckRTT(t *testing.T) {
	const base = 3 * time.Second
	sent := time.Unix(100, 0)
	for _, tc := range []struct {
		name   string
		ackRTT time.Duration
		after  time.Duration
		lost   bool
	}{
		{"fast path, past base", 200 * time.Millisecond, base + time.Millisecond, true},
		{"fast path, within base", 200 * time.Millisecond, base - time.Millisecond, false},
		{"slow path, past base but within twice its RTT", 4 * time.Second, 5 * time.Second, false},
		{"slow path, past twice its RTT", 4 * time.Second, 8*time.Second + time.Millisecond, true},
		{"stalled path, past the cap", time.Minute, maxLossTimeout + time.Millisecond, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSession(false, streamConfig{StreamWindow: 1 << 16, SendBuffer: 1 << 16, MaxStreams: 8}, nil, nil)
			s.ackRTT = tc.ackRTT
			s.sent[7] = &sentPkt{pn: 7, at: sent}
			s.mu.Lock()
			s.expireUnacked(sent.Add(tc.after), base)
			s.mu.Unlock()
			if _, still := s.sent[7]; still == tc.lost {
				t.Fatalf("lost=%v after %v with ackRTT %v; want lost=%v", !still, tc.after, tc.ackRTT, tc.lost)
			}
		})
	}
}

// On a path whose every ack takes longer than the base timeout, the server still learns the
// path's RTT, from acks of packets it already timed out, and stops declaring them lost.
func TestSlowAcksRaiseTheLossTimeout(t *testing.T) {
	const (
		base  = 3 * time.Second
		delay = 4 * time.Second
		every = 200 * time.Millisecond
		tick  = 250 * time.Millisecond
	)
	s := newSession(false, streamConfig{StreamWindow: 1 << 16, SendBuffer: 1 << 16, MaxStreams: 8}, nil, nil)
	t0 := time.Unix(100, 0)
	var next uint64
	lost := map[uint64]bool{}
	s.mu.Lock()
	defer s.mu.Unlock()
	for now := t0; now.Before(t0.Add(60 * time.Second)); now = now.Add(every) {
		s.sent[next] = &sentPkt{pn: next, at: now}
		next++
		// Acks for everything sent delay ago.
		if d := now.Sub(t0) - delay; d >= 0 {
			var rs rangeSet
			pn := uint64(d / every)
			rs.add(pn, pn+1)
			s.onAck(rs, now)
		}
		if now.Sub(t0)%tick < every {
			for pn := range s.sent {
				if now.Sub(s.sent[pn].at) > s.lossTimeout(base) {
					lost[pn] = true
				}
			}
			s.expireUnacked(now, base)
		}
	}
	if s.ackRTT < delay-every || s.ackRTT > delay+every {
		t.Fatalf("ackRTT = %v; want about %v", s.ackRTT, delay)
	}
	// The first packets time out before any ack arrives; once acks come in, none should.
	settle := uint64(20 * time.Second / every)
	for pn := settle; pn < next; pn++ {
		if lost[pn] {
			t.Fatalf("packet %d sent after the RTT was learned was declared lost", pn)
		}
	}
	// The path stops answering: what's left times out, and is forgotten once no ack can matter.
	s.expireUnacked(t0.Add(60*time.Second+lateAckWindow+maxLossTimeout), base)
	if len(s.sent) != 0 || len(s.lostSent) != 0 {
		t.Fatalf("%d unacked and %d lost packets kept; want none after %v", len(s.sent), len(s.lostSent), lateAckWindow)
	}
}

// A packet declared lost any way, here as the client's LOST report does, still gives an RTT
// sample when its ack comes late, counting at most maxLateSample.
func TestLateAckOfALostPacketIsClamped(t *testing.T) {
	s := newSession(false, streamConfig{StreamWindow: 1 << 16, SendBuffer: 1 << 16, MaxStreams: 8}, nil, nil)
	t0 := time.Unix(100, 0)
	s.ackRTT = 200 * time.Millisecond
	s.sent[5] = &sentPkt{pn: 5, at: t0}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.declareLost(5)
	var rs rangeSet
	rs.add(5, 6)
	s.onAck(rs, t0.Add(9*time.Second))
	if want := (7*200*time.Millisecond + maxLateSample) / 8; s.ackRTT != want {
		t.Fatalf("ackRTT = %v; want %v", s.ackRTT, want)
	}
	if len(s.lostSent) != 0 {
		t.Fatal("the acked packet's send time was kept")
	}
}
