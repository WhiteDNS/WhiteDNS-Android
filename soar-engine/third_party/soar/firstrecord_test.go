package soar

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// recordingOrigin accepts connections and records, for each, how long after its accept the
// first want bytes arrived, or that the connection closed without them.
type recordingOrigin struct {
	mu    sync.Mutex
	conns []originConn
}

type originConn struct {
	got     int
	ready   time.Duration // accept to the want'th byte; zero if it never came
	payload []byte
}

func startRecordingOrigin(t *testing.T, want int) (string, *recordingOrigin) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	o := &recordingOrigin{}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			accepted := time.Now()
			go func() {
				defer c.Close()
				c.SetReadDeadline(time.Now().Add(30 * time.Second))
				buf := make([]byte, want)
				n, err := io.ReadFull(c, buf)
				oc := originConn{got: n, payload: buf[:n]}
				if err == nil {
					oc.ready = time.Since(accepted)
				}
				// Recorded before the reply, so a client that has the reply sees it.
				o.mu.Lock()
				o.conns = append(o.conns, oc)
				o.mu.Unlock()
				if err == nil {
					c.Write([]byte("ok"))
				}
			}()
		}
	}()
	return ln.Addr().String(), o
}

// waitFor returns the recorded connections once there are n of them, or whatever there is after
// timeout.
func (o *recordingOrigin) waitFor(n int, timeout time.Duration) []originConn {
	deadline := time.Now().Add(timeout)
	for {
		conns := o.snapshot()
		if len(conns) >= n || time.Now().After(deadline) {
			return conns
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (o *recordingOrigin) snapshot() []originConn {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]originConn(nil), o.conns...)
}

// tlsRecord is a handshake record with an n-byte body, as a ClientHello arrives.
func tlsRecord(n int) []byte {
	r := make([]byte, 5+n)
	r[0] = recordTypeHandshake
	r[1], r[2] = 3, 1
	binary.BigEndian.PutUint16(r[3:], uint16(n))
	for i := range n {
		r[5+i] = byte(i)
	}
	return r
}

// dialThrough opens a stream to origin over a slow resolver and waits until the server reports it
// reached origin, as kindling's connect phase does.
func dialThrough(t *testing.T, origin string) net.Conn {
	t.Helper()
	return dialThroughWith(t, origin, ServerConfig{Dial: loopbackDial})
}

// dialThroughWith is dialThrough with a server built from cfg. The origin's port stands in for 443,
// whose streams hold for their first record.
func dialThroughWith(t *testing.T, origin string, cfg ServerConfig) net.Conn {
	t.Helper()
	_, port, err := net.SplitHostPort(origin)
	if err != nil {
		t.Fatal(err)
	}
	cfg.tlsPort = port
	srv, pub := startServerWith(t, cfg)
	res := lossyForwarder(t, srv, 0, 50*time.Millisecond, 20*time.Millisecond)
	c, err := NewClient(Config{Zone: testZone, ServerKey: pub, Resolvers: []string{res}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := c.DialContext(ctx, "tcp", origin)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.(*Conn).waitOpened(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// A ClientHello that takes the tunnel seconds to deliver reaches the destination on a connection
// dialed once it's whole, so a destination that times the handshake from its accept, as Google's
// front end does, sees it at once. The connection that confirmed the destination carries nothing.
func TestSlowClientHelloGetsAFreshConnection(t *testing.T) {
	hello := tlsRecord(300)
	origin, o := startRecordingOrigin(t, len(hello))
	conn := dialThrough(t, origin)
	for i := 0; i < len(hello); i += 60 {
		if _, err := conn.Write(hello[i:min(i+60, len(hello))]); err != nil {
			t.Fatal(err)
		}
		time.Sleep(400 * time.Millisecond) // well past reuseDialWithin in all
	}
	conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	reply := make([]byte, 2)
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatalf("no reply through the fresh connection: %v", err)
	}
	// The reply proves only that the fresh connection was recorded. The first one is recorded
	// once its handler sees the server close it, which can come a moment later.
	conns := o.waitFor(2, 5*time.Second)
	var carried []originConn
	for _, oc := range conns {
		if oc.got > 0 {
			carried = append(carried, oc)
		}
	}
	if len(conns) != 2 || len(carried) != 1 {
		t.Fatalf("got %d connections, %d carrying data; want the probe and one fresh connection: %+v", len(conns), len(carried), conns)
	}
	if !bytes.Equal(carried[0].payload, hello) {
		t.Fatal("the fresh connection didn't get the ClientHello intact")
	}
	if carried[0].ready > 500*time.Millisecond {
		t.Fatalf("the ClientHello reached the destination %v after its connect; want it at once", carried[0].ready)
	}
}

// A first record that comes right after the stream opens goes on the connection already dialed.
func TestPromptClientHelloKeepsTheConnection(t *testing.T) {
	hello := tlsRecord(300)
	origin, o := startRecordingOrigin(t, len(hello))
	conn := dialThrough(t, origin)
	if _, err := conn.Write(hello); err != nil {
		t.Fatal(err)
	}
	conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	if _, err := io.ReadFull(conn, make([]byte, 2)); err != nil {
		t.Fatal(err)
	}
	if conns := o.snapshot(); len(conns) != 1 {
		t.Fatalf("got %d connections to the destination, want 1", len(conns))
	}
}

// A stream that doesn't start with a TLS record is relayed on the first connection, however
// slowly its bytes come.
func TestNonTLSStreamKeepsTheConnection(t *testing.T) {
	payload := []byte("GET / HTTP/1.0\r\n\r\n")
	origin, o := startRecordingOrigin(t, len(payload))
	conn := dialThrough(t, origin)
	time.Sleep(1500 * time.Millisecond)
	if _, err := conn.Write(payload); err != nil {
		t.Fatal(err)
	}
	conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	if _, err := io.ReadFull(conn, make([]byte, 2)); err != nil {
		t.Fatal(err)
	}
	conns := o.snapshot()
	if len(conns) != 1 || !bytes.Equal(conns[0].payload, payload) {
		t.Fatalf("got %+v, want the payload on the one connection", conns)
	}
}

func TestReadFirstRecord(t *testing.T) {
	big := make([]byte, 5)
	big[0], big[1] = recordTypeHandshake, 3
	binary.BigEndian.PutUint16(big[3:], maxTLSRecord+1)
	for _, tc := range []struct {
		name    string
		in      []byte
		want    []byte
		wantTLS bool
	}{
		{"whole record", append(tlsRecord(10), 'x'), tlsRecord(10), true},
		{"not TLS", []byte("GET /"), []byte("G"), false},
		{"oversized length", append(big, 1, 2, 3), big, false},
		{"finished mid-header", tlsRecord(10)[:3], tlsRecord(10)[:3], false},
		{"not a TLS version", []byte{recordTypeHandshake, 0, 0, 0, 1}, []byte{recordTypeHandshake, 0}, false},
		{"finished mid-record", tlsRecord(10)[:9], tlsRecord(10)[:9], true},
		{"finished at once", nil, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := pipeConn(t, tc.in)
			got, isTLS, err := readFirstRecord(c, time.Second)
			if err != nil || !bytes.Equal(got, tc.want) || isTLS != tc.wantTLS {
				t.Fatalf("got %q, %v, %v; want %q, %v", got, isTLS, err, tc.want, tc.wantTLS)
			}
		})
	}
}

// pipeConn is a server-side stream that has received in and then the client's FIN.
func pipeConn(t *testing.T, in []byte) *Conn {
	t.Helper()
	s := newSession(false, streamConfig{StreamWindow: 1 << 20, SendBuffer: 1 << 20, MaxStreams: 8}, nil, nil)
	st := newStream(s, 0)
	st.rmax = 1 << 20
	s.mu.Lock()
	s.streams[0] = st
	if err := st.onData(0, in, true); err != nil {
		t.Fatal(err)
	}
	s.mu.Unlock()
	return &Conn{st: st}
}

// If the fresh connection can't be had, the stream goes on over the one that confirmed the
// destination, which may still be inside the destination's window, rather than failing.
func TestFailedRedialKeepsTheFirstConnection(t *testing.T) {
	hello := tlsRecord(300)
	origin, o := startRecordingOrigin(t, len(hello))
	var dials atomic.Int32
	conn := dialThroughWith(t, origin, ServerConfig{Dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if dials.Add(1) > 1 {
			return nil, errors.New("second dial refused")
		}
		return loopbackDial(ctx, network, addr)
	}})
	time.Sleep(2 * reuseDialWithin)
	if _, err := conn.Write(hello); err != nil {
		t.Fatal(err)
	}
	conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	if _, err := io.ReadFull(conn, make([]byte, 2)); err != nil {
		t.Fatalf("no reply over the first connection: %v", err)
	}
	if conns := o.snapshot(); len(conns) != 1 || !bytes.Equal(conns[0].payload, hello) || dials.Load() != 2 {
		t.Fatalf("got %d dials and %+v; want a refused redial and the hello on the first connection", dials.Load(), conns)
	}
}

// A redial that hangs gives up after redialTimeout, and the first connection carries the stream
// while it may still be inside the destination's window.
func TestHungRedialFallsBackQuickly(t *testing.T) {
	hello := tlsRecord(300)
	origin, o := startRecordingOrigin(t, len(hello))
	var dials atomic.Int32
	conn := dialThroughWith(t, origin, ServerConfig{redialTimeout: 500 * time.Millisecond, Dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if dials.Add(1) > 1 {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return loopbackDial(ctx, network, addr)
	}})
	time.Sleep(2 * reuseDialWithin)
	if _, err := conn.Write(hello); err != nil {
		t.Fatal(err)
	}
	conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	if _, err := io.ReadFull(conn, make([]byte, 2)); err != nil {
		t.Fatalf("no reply over the first connection: %v", err)
	}
	conns := o.snapshot()
	if len(conns) != 1 || !bytes.Equal(conns[0].payload, hello) {
		t.Fatalf("got %+v; want the hello on the first connection", conns)
	}
	// The hello was written about 2 s after the first connect: within the redial's 500 ms of
	// that, not after a full dial timeout.
	if conns[0].ready > 2*reuseDialWithin+3*time.Second {
		t.Fatalf("the hello reached the first connection %v after its connect", conns[0].ready)
	}
}

// A stream that never sends its first record gives up its destination connection after
// firstRecordWait. A stream aborted while the server waits ends through the same read error.
func TestWaitingForTheFirstRecordEnds(t *testing.T) {
	origin, o := startRecordingOrigin(t, 1)
	dialThroughWith(t, origin, ServerConfig{Dial: loopbackDial, firstRecordWait: time.Second})
	deadline := time.Now().Add(10 * time.Second)
	for len(o.snapshot()) == 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if conns := o.snapshot(); len(conns) != 1 || conns[0].got != 0 {
		t.Fatalf("got %+v; the destination connection should close without data", conns)
	}
}

// On a port that isn't held for a first record, a destination that speaks first is relayed at
// once, as before.
func TestDestinationFirstOnAnotherPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		c.Write([]byte("hello client"))
		time.Sleep(5 * time.Second)
	}()
	srv, pub := startServer(t)
	res := lossyForwarder(t, srv, 0, 50*time.Millisecond, 20*time.Millisecond)
	c, err := NewClient(Config{Zone: testZone, ServerKey: pub, Resolvers: []string{res}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := c.DialContext(ctx, "tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	got := make([]byte, len("hello client"))
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != "hello client" {
		t.Fatalf("got %q, %v; want the destination's greeting", got, err)
	}
}
