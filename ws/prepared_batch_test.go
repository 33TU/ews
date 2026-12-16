package ws

import (
	"bytes"
	"net"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/33TU/ews/codec"
	"github.com/33TU/ews/handshake"
)

type batchRecorder struct {
	nopConn
	bytes.Buffer
}

// Compare the complete wire stream, including the next ordinary compressed
// message which can refer back to the batch on a takeover connection.
func TestPreparedBatchWire(t *testing.T) {
	small, _ := Prepare(codec.Text, []byte("first"))
	body := bytes.Repeat([]byte("binary message "), 90)
	large, _ := Prepare(codec.Binary, body)
	// The last two compressed messages straddle the 1 KiB window.
	middle, _ := Prepare(codec.Binary, bytes.Repeat([]byte("middle"), 100))
	last, _ := Prepare(codec.Binary, bytes.Repeat([]byte("last"), 153))
	messages := []*Prepared{small, large, large, small, middle, last}
	input := slices.Clone(messages)
	batch, err := PrepareBatch(input)
	if err != nil {
		t.Fatal(err)
	}
	clear(input)

	for name, cfg := range map[string]*handshake.Compression{
		"plain":             nil,
		"default threshold": {Level: 6},
		"all compressed":    {Level: 6, MinSize: 1},
		"all plain":         {Level: 6, MinSize: 4096},
		"takeover":          {Level: 6, SendContextTakeover: true},
		"small window":      {Level: 1, SendWindowBits: 10, SendContextTakeover: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var wire [2]batchRecorder
			for i := range wire {
				c, err := NewConn(&wire[i], Config{Role: Server, Compression: cfg})
				if err != nil {
					t.Fatal(err)
				}
				q := c.NewQueue(0)
				if err := q.Send(codec.Text, []byte("before")); err != nil {
					t.Fatal(err)
				}
				if i == 0 {
					for _, p := range messages {
						if err := q.SendPrepared(p); err != nil {
							t.Fatal(err)
						}
					}
				} else if err := q.SendPreparedBatch(batch); err != nil {
					t.Fatal(err)
				}
				if err := q.Send(codec.Binary, slices.Concat(middle.Payload(), last.Payload())); err != nil {
					t.Fatal(err)
				}
				if err := q.Wait(); err != nil {
					t.Fatal(err)
				}
			}
			if !bytes.Equal(wire[0].Bytes(), wire[1].Bytes()) {
				t.Fatal("wire stream differs from individually queued messages")
			}
		})
	}
}

// A compressed encoding is shared even if its first recipient negotiated
// no takeover. A later takeover recipient needs the trailing compressed
// messages in order, including the one that straddles the window boundary.
func TestPreparedBatchHistoryWindow(t *testing.T) {
	var messages []*Prepared
	for i, size := range []int{1024, 600, 20, 600, 20} {
		p, err := Prepare(codec.Binary, bytes.Repeat([]byte{byte(i)}, size))
		if err != nil {
			t.Fatal(err)
		}
		messages = append(messages, p)
	}
	b, err := PrepareBatch(messages)
	if err != nil {
		t.Fatal(err)
	}
	for _, takeover := range []bool{false, true} {
		c, err := NewConn(sink{}, Config{Role: Server, Compression: &handshake.Compression{
			Level: 1, MinSize: 100, SendWindowBits: 10, SendContextTakeover: takeover,
		}})
		if err != nil {
			t.Fatal(err)
		}
		q := c.NewQueue(0)
		if err := q.SendPreparedBatch(b); err != nil {
			t.Fatal(err)
		}
		if err := q.Wait(); err != nil {
			t.Fatal(err)
		}
	}
	if len(b.variants) != 1 {
		t.Fatalf("got %d encodings, want one", len(b.variants))
	}
	if !slices.Equal(b.variants[0].history, []*Prepared{messages[1], messages[3]}) {
		t.Fatal("wrong message order or extent for the 1 KiB history window")
	}
}

// A compressed-only room never needs the joined plaintext buffer. A plain
// subscriber arriving later gets the same messages in order.
func TestPreparedBatchDefersPlainBuffer(t *testing.T) {
	first, _ := Prepare(codec.Text, []byte("first"))
	last, _ := Prepare(codec.Binary, []byte("last"))
	b, err := PrepareBatch([]*Prepared{first, last})
	if err != nil {
		t.Fatal(err)
	}

	c, err := NewConn(sink{}, Config{Role: Server, Compression: &handshake.Compression{Level: 6, MinSize: 1}})
	if err != nil {
		t.Fatal(err)
	}
	q := c.NewQueue(0)
	if err := q.SendPreparedBatch(b); err != nil {
		t.Fatal(err)
	}
	if err := q.Wait(); err != nil {
		t.Fatal(err)
	}
	if b.plain != nil {
		t.Fatal("allocated joined plaintext for a compressed subscriber")
	}

	var wire batchRecorder
	plain, err := NewConn(&wire, Config{Role: Server})
	if err != nil {
		t.Fatal(err)
	}
	pq := plain.NewQueue(0)
	if err := pq.SendPreparedBatch(b); err != nil {
		t.Fatal(err)
	}
	if err := pq.Wait(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(wire.Bytes(), slices.Concat(first.frame, last.frame)) {
		t.Fatal("late plain subscriber got different frames")
	}
}

func TestOversizedPlainBatchSkipsBuild(t *testing.T) {
	p, _ := Prepare(codec.Text, []byte("first"))
	b, err := PrepareBatch([]*Prepared{p, p})
	if err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []*handshake.Compression{nil, {MinSize: 1024}} {
		c, err := NewConn(sink{}, Config{Role: Server, Compression: cfg})
		if err != nil {
			t.Fatal(err)
		}
		if err := c.NewQueue(1).SendPreparedBatch(b); err != ErrQueueFull {
			t.Fatalf("oversized batch: %v", err)
		}
		if b.plain != nil {
			t.Fatal("joined plaintext for a batch larger than the queue limit")
		}
	}
}

func TestPreparedBatchAdmission(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, _ := Prepare(codec.Binary, bytes.Repeat([]byte("xyz"), 1024))
		batch, err := PrepareBatch([]*Prepared{p, p})
		if err != nil {
			t.Fatal(err)
		}
		comp := &handshake.Compression{Level: 6, MinSize: 1, SendContextTakeover: true}
		release := make(chan struct{})
		defer close(release)
		c, err := NewConn(held{release: release}, Config{Role: Server, Compression: comp})
		if err != nil {
			t.Fatal(err)
		}
		limit := 2 * len(p.compressedFor(comp))
		q := c.NewQueue(limit - 1)
		if err := q.SendPreparedBatch(batch); err != ErrQueueFull {
			t.Fatalf("oversized batch: %v", err)
		}
		if q.enqueued != 0 || c.comp.npending != 0 {
			t.Fatal("rejected batch changed the queue or send history")
		}

		c.NewQueue(limit)
		if err := q.SendPreparedBatch(batch); err != nil {
			t.Fatal(err)
		}
		if c.comp.npending != 2 || q.enqueued != 1 {
			t.Fatal("expected two history entries and one queue segment")
		}
		// The writer can take one batch, then blocks on the transport.
		synctest.Wait()
		if err := q.SendPreparedBatch(batch); err != nil {
			t.Fatal(err)
		}
		if err := q.SendPreparedBatch(batch); err != ErrQueueFull {
			t.Fatalf("full queue: %v", err)
		}
		if q.Pending() != limit || q.enqueued != 2 || c.comp.npending != 4 {
			t.Fatal("full queue admitted part of the batch")
		}
	})
}

func TestPreparedBatchState(t *testing.T) {
	for _, messages := range [][]*Prepared{nil, {nil}, {new(Prepared)}} {
		if _, err := PrepareBatch(messages); err != ErrProtocol {
			t.Fatalf("invalid input: %v", err)
		}
	}
	p, _ := Prepare(codec.Text, nil)
	b, err := PrepareBatch([]*Prepared{p})
	if err != nil {
		t.Fatal(err)
	}
	client, _ := NewConn(sink{}, Config{Role: Client})
	if err := client.NewQueue(0).SendPreparedBatch(b); err != ErrInvalidConfig {
		t.Fatalf("client: %v", err)
	}
	c, _ := NewConn(sink{}, Config{Role: Server})
	q := c.NewQueue(0)
	for _, invalid := range []*PreparedBatch{nil, {}} {
		if err := q.SendPreparedBatch(invalid); err != ErrProtocol {
			t.Fatalf("invalid batch: %v", err)
		}
	}
	if err := c.BeginMessage(codec.Binary); err != nil {
		t.Fatal(err)
	}
	if err := q.SendPreparedBatch(b); err != ErrMessageOpen {
		t.Fatalf("fragmented message: %v", err)
	}
	if err := c.EndMessage(); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(1000, ""); err != nil {
		t.Fatal(err)
	}
	if err := q.SendPreparedBatch(b); err != ErrClosing {
		t.Fatalf("closed: %v", err)
	}
}

func TestPreparedBatchEquivalentThresholds(t *testing.T) {
	small, _ := Prepare(codec.Text, make([]byte, 32))
	large, _ := Prepare(codec.Binary, make([]byte, 256))
	b, err := PrepareBatch([]*Prepared{small, large})
	if err != nil {
		t.Fatal(err)
	}
	for _, threshold := range []int{32, 1, 33, 256, 200, 257} {
		c, err := NewConn(sink{}, Config{Role: Server, Compression: &handshake.Compression{Level: 6, MinSize: threshold}})
		if err != nil {
			t.Fatal(err)
		}
		v, err := b.encoding(c)
		if err != nil {
			t.Fatal(err)
		}
		want := 0
		for _, p := range b.messages {
			if len(p.Payload()) >= threshold {
				want++
			}
		}
		if len(v.history) != want {
			t.Fatalf("threshold %d: compressed %d, want %d", threshold, len(v.history), want)
		}
	}
	if len(b.variants) != 2 {
		t.Fatalf("cached %d encodings for two compressed frame selections", len(b.variants))
	}
}

func TestFailedQueueReleasesPendingBatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, r := net.Pipe()
		defer s.Close()
		defer r.Close()
		c, _ := NewConn(s, Config{Role: Server})
		q := c.NewQueue(128)
		p, _ := Prepare(codec.Binary, []byte("body"))
		b, _ := PrepareBatch([]*Prepared{p, p})
		if err := q.SendPreparedBatch(b); err != nil {
			t.Fatal(err)
		}
		synctest.Wait() // First batch is blocked in Write.
		if err := q.SendPreparedBatch(b); err != nil {
			t.Fatal(err)
		}
		r.Close()
		if err := q.Wait(); err == nil {
			t.Fatal("expected transport error")
		}
		synctest.Wait()
		for _, s := range q.segments[:cap(q.segments)] {
			if s.ext != nil {
				t.Fatal("failed queue retained pending batch bytes")
			}
		}
	})
}

func TestPreparedCachesUseEncoderConfiguration(t *testing.T) {
	p, _ := Prepare(codec.Binary, bytes.Repeat([]byte("payload"), 100))
	b, _ := PrepareBatch([]*Prepared{p, p})
	for _, tc := range []struct{ level, bits, variants int }{
		{1, 10, 1}, {9, 10, 1}, // A reduced window fixes the encoder.
		{6, 0, 2}, {6, 15, 2}, // Both request the full window.
		{1, 15, 3}, {1, 9, 4}, // Different effective encoders.
	} {
		c, err := NewConn(sink{}, Config{Role: Server, Compression: &handshake.Compression{
			Level: tc.level, SendWindowBits: tc.bits, MinSize: 1,
		}})
		if err != nil {
			t.Fatal(err)
		}
		p.compressedFor(c.comp.config)
		if _, err := b.encoding(c); err != nil {
			t.Fatal(err)
		}
		if len(b.variants) != tc.variants || len(p.variants) != tc.variants {
			t.Fatalf("level %d, window %d: %d batch and %d message variants, want %d each",
				tc.level, tc.bits, len(b.variants), len(p.variants), tc.variants)
		}
	}
}

func TestFailedQueueSkipsBatchCompression(t *testing.T) {
	s, r := net.Pipe()
	defer s.Close()
	r.Close()
	c, err := NewConn(s, Config{Role: Server, Compression: &handshake.Compression{Level: 6, MinSize: 1}})
	if err != nil {
		t.Fatal(err)
	}
	q := c.NewQueue(0)
	if err := q.Send(codec.Text, nil); err != nil {
		t.Fatal(err)
	}
	failure := q.Wait()
	if failure == nil {
		t.Fatal("expected a failed transport write")
	}
	p, _ := Prepare(codec.Text, []byte("new broadcast"))
	b, _ := PrepareBatch([]*Prepared{p, p})
	if err := q.SendPreparedBatch(b); err != failure {
		t.Fatalf("send returned %v, want %v", err, failure)
	}
	if len(b.variants) != 0 || len(p.variants) != 0 {
		t.Fatal("failed queue compressed a new batch")
	}
}
