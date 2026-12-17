package hub_test

import (
	"encoding/binary"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/33TU/ews/codec"
	"github.com/33TU/ews/handshake"
	"github.com/33TU/ews/hub"
	"github.com/33TU/ews/ws"
	"github.com/klauspost/compress/flate"
)

// pair returns a server connection and its client over loopback TCP.
func pair(t testing.TB, compress bool) (server, client *ws.Conn) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		c, _ := ln.Accept()
		accepted <- c
	}()
	cc, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	sc := <-accepted
	if sc == nil {
		t.Fatal("accept failed")
	}
	t.Cleanup(func() { sc.Close(); cc.Close() })

	var comp *handshake.Compression
	if compress {
		comp = &handshake.Compression{Level: flate.BestSpeed, SendContextTakeover: true, ReceiveContextTakeover: true}
	}
	if server, err = ws.NewConn(sc, ws.Config{Role: ws.Server, Compression: comp, CompressionShared: true}); err != nil {
		t.Fatal(err)
	}
	if client, err = ws.NewConn(cc, ws.Config{Role: ws.Client, Compression: comp}); err != nil {
		t.Fatal(err)
	}
	return server, client
}

func prepare(t testing.TB, publisher, seq int, size int) *ws.Prepared {
	t.Helper()
	b := make([]byte, size)
	binary.BigEndian.PutUint32(b, uint32(publisher))
	binary.BigEndian.PutUint32(b[4:], uint32(seq))
	p, err := ws.Prepare(codec.Binary, b)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// collect reads n messages from c and returns their (publisher, seq) keys.
func collect(c *ws.Conn, n int) ([][2]uint32, error) {
	keys := make([][2]uint32, 0, n)
	for range n {
		c.SetReadDeadline(time.Now().Add(10 * time.Second))
		_, b, err := c.ReadMessage()
		if err != nil {
			return keys, err
		}
		keys = append(keys, [2]uint32{binary.BigEndian.Uint32(b), binary.BigEndian.Uint32(b[4:])})
	}
	return keys, nil
}

// TestOrder publishes from several goroutines, with some messages over
// BatchBytes, and checks that every member receives every message in one
// order that keeps each publisher's own order.
func TestOrder(t *testing.T) {
	for _, compress := range []bool{false, true} {
		t.Run(map[bool]string{false: "plain", true: "compressed"}[compress], func(t *testing.T) {
			const members, publishers, each = 4, 3, 500
			h := hub.New(hub.Config{BatchBytes: 8 << 10})
			defer h.Close()

			clients := make([]*ws.Conn, members)
			for i := range clients {
				var s *ws.Conn
				s, clients[i] = pair(t, compress)
				h.Add(s)
			}

			got := make([][][2]uint32, members)
			errs := make([]error, members)
			var wg sync.WaitGroup
			for i, c := range clients {
				wg.Go(func() { got[i], errs[i] = collect(c, publishers*each) })
			}
			var pub sync.WaitGroup
			for p := range publishers {
				pub.Go(func() {
					for s := range each {
						size := 16
						if s%50 == 0 {
							size = 12 << 10 // Over BatchBytes: goes alone.
						}
						if err := h.Publish(prepare(t, p, s, size)); err != nil {
							t.Error(err)
							return
						}
					}
				})
			}
			pub.Wait()
			wg.Wait()

			for i := range got {
				if errs[i] != nil {
					t.Fatalf("member %d: %v after %d messages", i, errs[i], len(got[i]))
				}
				next := make([]uint32, publishers)
				for _, k := range got[i] {
					if k[1] != next[k[0]] {
						t.Fatalf("member %d: publisher %d sent %d, want %d", i, k[0], k[1], next[k[0]])
					}
					next[k[0]]++
				}
				if i > 0 {
					for j := range got[i] {
						if got[i][j] != got[0][j] {
							t.Fatalf("member %d differs from member 0 at message %d", i, j)
						}
					}
				}
			}
		})
	}
}

// TestDropSlow fills a member that does not read until its queue refuses,
// and checks that it is dropped with ErrQueueFull while the others receive
// everything.
func TestDropSlow(t *testing.T) {
	type dropped struct {
		c   *ws.Conn
		err error
	}
	drops := make(chan dropped, 2) // OnDrop must not block: room for every member.
	h := hub.New(hub.Config{OnDrop: func(c *ws.Conn, err error) { drops <- dropped{c, err} }})
	defer h.Close()

	slow, _ := pair(t, false) // Its client never reads.
	slow.NewQueue(256 << 10)  // Room for a full 64 KiB batch, so only the backlog drops it.
	h.Add(slow)
	fast, client := pair(t, false)
	fast.NewQueue(64 << 20) // Above all n messages, so it is never dropped however it is scheduled.
	h.Add(fast)

	const n = 2000 // 2000 * 16 KiB = 32 MiB, far past the socket buffers and the limit.
	done := make(chan error, 1)
	go func() {
		_, err := collect(client, n)
		done <- err
	}()
	for s := range n {
		if err := h.Publish(prepare(t, 0, s, 16<<10)); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case d := <-drops:
		if d.c != slow || !errors.Is(d.err, ws.ErrQueueFull) {
			t.Fatalf("dropped %p with %v, want %p with ErrQueueFull", d.c, d.err, slow)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("slow member was not dropped")
	}
	if err := <-done; err != nil {
		t.Fatalf("fast member: %v", err)
	}
	if got := h.Len(); got != 1 {
		t.Fatalf("Len = %d after the drop, want 1", got)
	}
	select {
	case d := <-drops:
		t.Fatalf("second drop: %p with %v", d.c, d.err)
	default:
	}
}

// TestDropClosesTransport checks the default OnDrop: the dropped member's
// transport is closed, so its peer sees the connection end.
func TestDropClosesTransport(t *testing.T) {
	h := hub.New(hub.Config{})
	defer h.Close()
	slow, _ := pair(t, false)
	slow.NewQueue(1 << 10)
	h.Add(slow)
	for s := range 64 {
		h.Publish(prepare(t, 0, s, 4<<10))
	}
	deadline := time.Now().Add(10 * time.Second)
	for h.Len() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("member was not dropped")
		}
		time.Sleep(time.Millisecond)
	}
	slow.SetReadDeadline(time.Now().Add(10 * time.Second))
	if _, _, err := slow.ReadMessage(); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("read on the dropped connection: %v, want net.ErrClosed", err)
	}
}

// TestCloseFlushes checks that Close returns only after every accepted
// message is queued, and that Publish fails afterwards.
func TestCloseFlushes(t *testing.T) {
	h := hub.New(hub.Config{Buffer: 1024})
	s, client := pair(t, false)
	h.Add(s)
	const n = 1000
	for i := range n {
		if err := h.Publish(prepare(t, 0, i, 32)); err != nil {
			t.Fatal(err)
		}
	}
	h.Close()
	h.Close() // A second Close does nothing.
	if err := h.Publish(prepare(t, 0, n, 32)); !errors.Is(err, hub.ErrClosed) {
		t.Fatalf("Publish after Close: %v, want ErrClosed", err)
	}
	if err := h.Publish(nil); !errors.Is(err, ws.ErrProtocol) {
		t.Fatalf("Publish(nil): %v, want ErrProtocol", err)
	}
	keys, err := collect(client, n)
	if err != nil {
		t.Fatalf("%v after %d messages", err, len(keys))
	}
}

// TestRemove checks that a removed member gets nothing published after
// Remove returns, and that the rest keep receiving.
func TestRemove(t *testing.T) {
	h := hub.New(hub.Config{})
	defer h.Close()
	a, ca := pair(t, false)
	b, cb := pair(t, false)
	h.Add(a)
	h.Add(b)
	h.Add(b) // Twice is once.
	if got := h.Len(); got != 2 {
		t.Fatalf("Len = %d, want 2", got)
	}

	h.Publish(prepare(t, 0, 0, 32))
	if _, err := collect(ca, 1); err != nil {
		t.Fatal(err)
	}
	h.Remove(a)
	h.Remove(a) // Not a member: no effect.
	h.Publish(prepare(t, 0, 1, 32))
	keys, err := collect(cb, 2)
	if err != nil || keys[1][1] != 1 {
		t.Fatalf("remaining member: %v %v", keys, err)
	}
	ca.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	if _, _, err := ca.ReadMessage(); err == nil {
		t.Fatal("removed member received a message")
	}
}

// TestEach checks that Each visits every member and that f may remove the
// member it is given.
func TestEach(t *testing.T) {
	h := hub.New(hub.Config{})
	defer h.Close()
	want := map[*ws.Conn]bool{}
	for range 3 {
		s, _ := pair(t, false)
		h.Add(s)
		want[s] = true
	}
	h.Each(func(c *ws.Conn) {
		if !want[c] {
			t.Errorf("visited %p, not a member", c)
		}
		delete(want, c)
		h.Remove(c)
	})
	if len(want) != 0 || h.Len() != 0 {
		t.Fatalf("%d members not visited, Len = %d", len(want), h.Len())
	}
}

// TestClosingMember checks that a member which sent its own close frame is
// removed without OnDrop and without its transport being closed, so its peer
// still receives the close.
func TestClosingMember(t *testing.T) {
	dropped := make(chan error, 1)
	h := hub.New(hub.Config{OnDrop: func(_ *ws.Conn, err error) { dropped <- err }})
	defer h.Close()
	s, client := pair(t, false)
	h.Add(s)
	s.NewQueue(0)
	if err := s.Close(1000, "bye"); err != nil {
		t.Fatal(err)
	}
	h.Publish(prepare(t, 0, 0, 32))
	deadline := time.Now().Add(10 * time.Second)
	for h.Len() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("closing member was not removed")
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case err := <-dropped:
		t.Fatalf("OnDrop called with %v", err)
	default:
	}
	client.SetReadDeadline(time.Now().Add(10 * time.Second))
	var ce *ws.CloseError
	if _, _, err := client.ReadMessage(); !errors.As(err, &ce) || ce.Code != 1000 {
		t.Fatalf("peer read %v, want the 1000 close", err)
	}
}

// TestAddErrors checks that Add refuses a client connection and a closed hub.
func TestAddErrors(t *testing.T) {
	h := hub.New(hub.Config{})
	s, client := pair(t, false)
	if err := h.Add(client); !errors.Is(err, ws.ErrInvalidConfig) {
		t.Fatalf("Add(client): %v, want ErrInvalidConfig", err)
	}
	if err := h.Add(s); err != nil {
		t.Fatal(err)
	}
	if err := h.Add(s); err != nil || h.Len() != 1 {
		t.Fatalf("second Add: %v, Len = %d", err, h.Len())
	}
	h.Close()
	other, _ := pair(t, false)
	if err := h.Add(other); !errors.Is(err, hub.ErrClosed) {
		t.Fatalf("Add after Close: %v, want ErrClosed", err)
	}
}
