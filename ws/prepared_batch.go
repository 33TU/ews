package ws

import (
	"math"
	"slices"
	"sync"

	"github.com/33TU/ews/deflate"
)

// PreparedBatch holds an ordered group of prepared messages for broadcast.
// Each message keeps its own WebSocket frame. A batch is immutable and safe
// to send concurrently to multiple server queues.
type PreparedBatch struct {
	messages  []*Prepared
	plain     []byte
	plainOnce sync.Once
	plainSize int
	largest   int // Largest payload, for the all-plain fast path.

	mu       sync.Mutex
	variants []batchVariant
}

type batchVariant struct {
	pool *sync.Pool
	// Any MinSize in this inclusive range selects the same frames.
	minThreshold, maxThreshold int
	wire                       []byte
	history                    []*Prepared // Compressed messages, in send order.
}

// PrepareBatch groups a nonempty slice of messages for Queue.SendPreparedBatch.
// The caller may reuse the slice immediately. Each encoding is built on first use.
func PrepareBatch(messages []*Prepared) (*PreparedBatch, error) {
	if len(messages) == 0 {
		return nil, ErrProtocol
	}
	var total, largest int
	for _, p := range messages {
		if p == nil || len(p.frame) == 0 {
			return nil, ErrProtocol
		}
		if len(p.frame) > math.MaxInt-total {
			return nil, ErrMessageTooLarge
		}
		total += len(p.frame)
		largest = max(largest, len(p.Payload()))
	}

	return &PreparedBatch{messages: slices.Clone(messages), largest: largest, plainSize: total}, nil
}

func (b *PreparedBatch) buildPlain() {
	if len(b.messages) == 1 {
		b.plain = b.messages[0].frame
		return
	}
	b.plain = make([]byte, 0, b.plainSize)
	for _, p := range b.messages {
		b.plain = append(b.plain, p.frame...)
	}
}

func (b *PreparedBatch) usesPlain(c *Conn) bool {
	return c.comp.config == nil || c.comp.minSize > b.largest
}

func (b *PreparedBatch) encoding(c *Conn) (batchVariant, error) {
	if b.usesPlain(c) {
		b.plainOnce.Do(b.buildPlain)
		return batchVariant{wire: b.plain}, nil
	}

	pool := compressorPool(c.comp.config)
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, v := range b.variants {
		if v.pool == pool && v.minThreshold <= c.comp.minSize && c.comp.minSize <= v.maxThreshold {
			return v, nil
		}
	}

	v := batchVariant{pool: pool, minThreshold: 1, maxThreshold: b.largest}
	frames := make([][]byte, len(b.messages))
	// Even a recipient using context takeover only needs the final window
	// of compressed payloads. Collect them from the end, preserving the
	// whole first message that contributes to that window.
	window := deflate.Window{Bits: c.comp.config.SendWindowBits}
	remaining := window.Size()
	var total int
	for i := len(b.messages) - 1; i >= 0; i-- {
		p := b.messages[i]
		size := len(p.Payload())
		if size < c.comp.minSize {
			v.minThreshold = max(v.minThreshold, size+1)
		} else {
			v.maxThreshold = min(v.maxThreshold, size)
		}
		frame, compressed := p.frameFor(c)
		if len(frame) > math.MaxInt-total {
			return batchVariant{}, ErrMessageTooLarge
		}
		frames[i] = frame
		total += len(frame)
		if compressed && remaining > 0 {
			v.history = append(v.history, p)
			remaining -= size
		}
	}
	slices.Reverse(v.history)
	if len(frames) == 1 {
		v.wire = frames[0]
	} else {
		v.wire = slices.Concat(frames...)
	}
	b.variants = append(b.variants, v)
	return v, nil
}

// SendPreparedBatch queues the whole batch as one shared byte slice on a
// server connection. Each message follows the connection's compression
// settings. If the encoded batch exceeds the remaining queue limit, even on
// an empty queue, it returns ErrQueueFull without admitting any messages.
// Client queues return ErrInvalidConfig because each client frame needs a
// fresh mask.
func (q *Queue) SendPreparedBatch(b *PreparedBatch) error {
	c := q.c
	if c.role != Server {
		return ErrInvalidConfig
	}
	if b == nil || len(b.messages) == 0 {
		return ErrProtocol
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if failed := c.failed.Load(); failed != nil {
		return *failed
	}
	if c.frag.op != 0 {
		return ErrMessageOpen
	}
	if c.tx.CloseSent() {
		return ErrClosing
	}
	// NewQueue also holds wmu when it changes the limit. The plain size
	// is already known, so an oversized send can skip the shared copy.
	if b.plainSize > q.limit && b.usesPlain(c) {
		return ErrQueueFull
	}
	v, err := b.encoding(c)
	if err != nil {
		return err
	}

	q.mu.Lock()
	if q.err != nil {
		err = q.err
	} else if len(v.wire) > q.limit-q.size {
		err = ErrQueueFull
	} else {
		q.enqueueLocked(nil, nil, v.wire)
	}
	q.mu.Unlock()
	if err == nil && c.comp.window != nil {
		for _, p := range v.history {
			c.notePrepared(p)
		}
	}
	return err
}
