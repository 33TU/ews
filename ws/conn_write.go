package ws

import (
	"io"
	"net"
	"sync"
	"time"

	"github.com/33TU/ews/codec"
)

// Write sends one text or binary message as a single frame, compressed when
// negotiated and at least Compression.MinSize bytes long.
// payload is not retained after Write returns.
func (c *Conn) Write(op codec.Opcode, payload []byte) error {
	if op != codec.Text && op != codec.Binary {
		return ErrProtocol
	}
	c.wmu.Lock()
	if c.frag.op != 0 {
		c.wmu.Unlock()
		return ErrMessageOpen
	}
	q, seq, err := c.sendData(op, payload)
	c.wmu.Unlock()
	return await(q, seq, err)
}

// sendFrame writes a data frame directly, or on a connection with a Queue
// enqueues it in submission order and returns the sequence number for the
// caller to await after releasing wmu. Callers hold wmu.
func (c *Conn) sendFrame(header, body []byte) (*Queue, uint64, error) {
	// After the write or queue copy, the encoder can release the borrowed
	// payload even if this connection never sends another frame.
	defer c.tx.enc.Reset()
	if q := c.queue; q != nil {
		seq, err := q.enqueue(header, body, nil)
		return q, seq, err
	}
	return nil, 0, c.write(header, body)
}

// sendData encodes a message and sends or enqueues it. Callers hold wmu.
func (c *Conn) sendData(op codec.Opcode, payload []byte) (*Queue, uint64, error) {
	if c.comp.config != nil && len(payload) >= c.comp.minSize {
		return c.sendCompressed(op, payload)
	}
	header, body, err := c.tx.Encode(op, payload)
	if err != nil {
		return nil, 0, err
	}
	return c.sendFrame(header, body)
}

func (c *Conn) sendCompressed(op codec.Opcode, payload []byte) (*Queue, uint64, error) {
	// Check before applying pending history or acquiring a compressor.
	if c.tx.CloseSent() {
		return nil, 0, ErrClosing
	}
	c.applyPending()
	comp, shared := c.compressorFor()
	compressed, err := comp.Compress(payload, c.comp.window)
	var header, body []byte
	if err == nil {
		header, body, err = c.tx.EncodeCompressed(op, compressed)
	}

	if shared {
		if c.queue != nil {
			// enqueue copies the frame into the queue's arena before returning.
			defer c.putCompressor(comp)
		} else {
			// Release the compressor before a blocking write. Client frames
			// already have their own masked copy in the encoder.
			if c.role == Server && err == nil {
				body = append(c.comp.scratch[:0], body...)
				c.comp.scratch = body
			}
			c.putCompressor(comp)
		}
	}
	if err != nil {
		return nil, 0, err
	}
	return c.sendFrame(header, body)
}

// fromPool holds WriteFrom chunk buffers; a buffer smaller than the
// connection's fragment size is regrown.
var fromPool sync.Pool

func (c *Conn) getChunk() *[]byte {
	bp, ok := fromPool.Get().(*[]byte)
	if !ok {
		bp = new([]byte)
	}
	if cap(*bp) < c.fragmentSize {
		*bp = make([]byte, c.fragmentSize)
	}
	*bp = (*bp)[:c.fragmentSize]
	return bp
}

// WriteFrom sends r's content as one message and returns the bytes sent.
// Content that fits one Config.FragmentSize read goes out as a single frame;
// longer content is fragmented as it is read, one chunk ahead so the last
// chunk carries the FIN and nothing is held in memory beyond two chunks. A
// read error is returned with the message still open and the chunk being
// read unsent, since a fragmented message cannot be withdrawn; close the
// connection in that case.
func (c *Conn) WriteFrom(op codec.Opcode, r io.Reader) (int64, error) {
	if op != codec.Text && op != codec.Binary {
		return 0, ErrProtocol
	}
	cur := c.getChunk()
	defer fromPool.Put(cur)

	n, err := io.ReadFull(r, *cur)
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		return int64(n), c.Write(op, (*cur)[:n])
	}
	if err != nil {
		return 0, err
	}

	next := c.getChunk()
	defer fromPool.Put(next)
	if err := c.BeginMessage(op); err != nil {
		return 0, err
	}

	var total int64
	for {
		// Look one chunk ahead so the current one can be final.
		m, err := io.ReadFull(r, *next)
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return total, err
		}

		final := err == io.EOF
		if werr := c.writeFragment((*cur)[:n], final); werr != nil {
			return total, werr
		}
		total += int64(n)
		if final {
			return total, nil
		}
		if err == io.ErrUnexpectedEOF {
			if werr := c.writeFragment((*next)[:m], true); werr != nil {
				return total, werr
			}
			return total + int64(m), nil
		}
		cur, next, n = next, cur, m
	}
}

// BeginMessage starts a fragmented text or binary message. Each WriteChunk
// then sends one fragment and EndMessage finishes it. Until then Write and
// BeginMessage return ErrMessageOpen; Ping, Pong, and Close may interleave,
// as the protocol allows.
//
// The message is compressed whenever compression is negotiated, regardless
// of MinSize.
func (c *Conn) BeginMessage(op codec.Opcode) error {
	if op != codec.Text && op != codec.Binary {
		return ErrProtocol
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if c.frag.op != 0 {
		return ErrMessageOpen
	}
	if c.tx.CloseSent() {
		return ErrClosing
	}

	c.frag.op, c.frag.first, c.frag.compressed = op, true, c.comp.config != nil
	if c.frag.compressed && c.comp.attached == nil {
		// Hold one compressor for the whole message so its chunks continue one stream.
		c.comp.attached, c.frag.heldCompressor = c.getCompressor(), true
	}
	return nil
}

// WriteChunk sends one non-final fragment of the open message. Chunks are
// delivered to the peer as they are written; an empty chunk sends an empty frame.
func (c *Conn) WriteChunk(payload []byte) error {
	return c.writeFragment(payload, false)
}

// EndMessage sends the final, empty fragment of the open message.
func (c *Conn) EndMessage() error {
	return c.writeFragment(nil, true)
}

func (c *Conn) writeFragment(payload []byte, final bool) error {
	c.wmu.Lock()
	q, seq, err := c.fragment(payload, final)
	c.wmu.Unlock()
	return await(q, seq, err)
}

// fragment sends one frame of the open message, directly or through the
// queue. Callers hold wmu and await the returned sequence number.
func (c *Conn) fragment(payload []byte, final bool) (*Queue, uint64, error) {
	if c.frag.op == 0 {
		return nil, 0, ErrNoMessage
	}

	op := codec.Continuation
	if c.frag.first {
		op = c.frag.op
	}
	if c.frag.compressed {
		c.applyPending()
		var err error
		if payload, err = c.comp.attached.CompressChunk(payload, c.comp.window, final); err != nil {
			return nil, 0, c.endFragmented(err)
		}
	}

	header, body, err := c.tx.EncodeFragment(op, final, payload, c.frag.compressed)
	if err != nil {
		return nil, 0, c.endFragmented(err)
	}
	q, seq, err := c.sendFrame(header, body)
	if err != nil {
		return nil, 0, c.endFragmented(err)
	}

	c.frag.first = false
	if final {
		return q, seq, c.endFragmented(nil)
	}
	return q, seq, nil
}

// endFragmented closes the fragmented message state after its final frame or
// a failure, returning any held compressor. Callers hold wmu.
func (c *Conn) endFragmented(err error) error {
	c.frag.op = 0
	if c.frag.heldCompressor {
		c.frag.heldCompressor = false
		if c.comp.shared || c.comp.window == nil {
			c.releaseCompressor()
		}
	}
	return err
}

// Ping sends a ping with at most 125 payload bytes. On a connection with a
// Queue the ping is queued, and Ping returns without waiting for the write.
func (c *Conn) Ping(payload []byte) error { return c.send(codec.Ping, payload) }

// Pong sends a pong with at most 125 payload bytes. Pongs are allowed after
// Close. On a connection with a Queue the pong is queued, and Pong returns
// without waiting for the write.
func (c *Conn) Pong(payload []byte) error { return c.send(codec.Pong, payload) }

// Close sends a close frame once. Code zero sends an empty payload and
// requires an empty reason. Later data writes return ErrClosing. The
// transport stays open; reads deliver the peer's close as a *CloseError.
//
// On a connection with a Queue the frame joins the queue behind the data
// already sent, so nothing queued is lost or follows the close, and Close
// returns once it is written.
func (c *Conn) Close(code uint16, reason string) error {
	c.wmu.Lock()
	header, body, err := c.tx.EncodeClose(code, reason)
	if err != nil {
		c.wmu.Unlock()
		return err
	}
	q, seq, err := c.sendFrame(header, body)
	c.wmu.Unlock()
	return await(q, seq, err)
}

// CloseSent reports whether a close frame has been sent or attempted.
func (c *Conn) CloseSent() bool {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	return c.tx.CloseSent()
}

func (c *Conn) send(op codec.Opcode, payload []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if c.frag.op != 0 && op != codec.Ping && op != codec.Pong && op != codec.Close {
		return ErrMessageOpen
	}
	header, body, err := c.tx.Encode(op, payload)
	if err != nil {
		return err
	}
	return c.sendControl(op, header, body)
}

// sendControl writes a ping or pong directly, or on a connection with a
// Queue queues it without waiting. A direct write would wait for the
// transport lock while holding wmu, so a flush stalled on a peer that stops
// reading would block every sender behind a reply to that peer's ping.
// Callers hold wmu.
func (c *Conn) sendControl(op codec.Opcode, header, body []byte) error {
	defer c.tx.enc.Reset()
	if q := c.queue; q != nil {
		return q.control(op, header, body)
	}
	return c.write(header, body)
}

// fragmentState is the open fragmented message. Guarded by wmu.
type fragmentState struct {
	op             codec.Opcode // Opcode of the open message, or zero.
	first          bool         // The next fragment carries op.
	compressed     bool         // The message is compressed.
	heldCompressor bool         // A compressor was taken for the message in shared mode.
}

// writeBuffers backs the two-element writev of header and payload.
// net.Buffers.WriteTo consumes the slice it is given, so the array is kept
// and the consumable header rebuilt from it each time.
type writeBuffers struct {
	arr  [2][]byte
	bufs net.Buffers
}

// coalesceLimit is the largest payload copied next to its header for one
// write on transports without writev. It matches the TLS record size, so a
// coalesced frame is one record; above it the copy costs more than it saves.
const coalesceLimit = 16 << 10

// write sends header and body: one writev on kernel sockets, one copied
// write for small frames elsewhere, and two writes for large ones. Callers
// hold wmu; the transport lock keeps a Queue's writes from interleaving.
func (c *Conn) write(header, body []byte) error {
	c.iomu.Lock()
	defer c.iomu.Unlock()
	if err := c.armWrite(); err != nil {
		return err
	}
	switch {
	case len(body) == 0:
		_, err := c.conn.Write(header)
		return err
	case c.vectored:
		c.out.bufs = append(net.Buffers(c.out.arr[:0]), header, body)
		_, err := c.out.bufs.WriteTo(c.conn)
		c.out.arr = [2][]byte{} // Do not retain the caller's payload.
		return err
	case len(body) <= coalesceLimit:
		buf := writePool.Get().(*[]byte)
		*buf = append(append((*buf)[:0], header...), body...)
		_, err := c.conn.Write(*buf)
		writePool.Put(buf)
		return err
	default:
		if _, err := c.conn.Write(header); err != nil {
			return err
		}
		_, err := c.conn.Write(body)
		return err
	}
}

// armWrite sets the write deadline for one transport write when
// Config.WriteTimeout is set. Moving the deadline is a timer update, which
// on every small flush costs a broadcast several percent of its CPU, so it
// moves only once less than the timeout remains, to one and a half
// timeouts ahead: each write gets at least the timeout and at most half
// again, and the timer moves about twice per timeout at most.
// Callers hold iomu.
func (c *Conn) armWrite() error {
	if c.writeTimeout == 0 {
		return nil
	}
	now := time.Since(c.epoch)
	if time.Duration(c.armed.Load())-now >= c.writeTimeout {
		return nil
	}
	at := now + c.writeTimeout + c.writeTimeout/2
	c.armed.Store(int64(at))
	return c.conn.SetWriteDeadline(c.epoch.Add(at))
}

// writePool holds coalescing buffers for transports without writev.
var writePool = sync.Pool{New: func() any { b := make([]byte, 0, coalesceLimit+codec.MaxHeaderSize); return &b }}

// sendClose is the best-effort close frame that accompanies a protocol
// failure. Like Close, on a connection with a Queue it waits for the frame
// with wmu released, so it is written before the failed read returns and a
// caller that then closes the transport does not cut it off.
func (c *Conn) sendClose(code uint16) {
	c.wmu.Lock()
	if c.tx.CloseSent() {
		c.wmu.Unlock()
		return
	}
	header, body, err := c.tx.EncodeClose(code, "")
	if err != nil {
		c.wmu.Unlock()
		return
	}
	q, seq, err := c.sendFrame(header, body)
	c.wmu.Unlock()
	_ = await(q, seq, err)
}
