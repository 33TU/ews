package ws

import (
	"sync"

	"github.com/33TU/ews/codec"
	"github.com/33TU/ews/deflate"
	"github.com/33TU/ews/handshake"
)

// Prepared is a message encoded once for sending to many connections. Server
// frames carry no mask, so one encoding serves every recipient; a compressed
// variant is built on first use per compression configuration. A Prepared is
// immutable once made, safe for concurrent use, and garbage collected like
// any value: queues and connections that still refer to it keep it alive.
type Prepared struct {
	op         codec.Opcode
	headerSize uint8
	frame      []byte // Plain header and payload, contiguous.

	mu       sync.Mutex
	variants []variant // Compressed frames by configuration.
}

type variant struct {
	pool  *sync.Pool
	frame []byte
}

// Prepare encodes a text or binary message for WritePrepared. payload is copied.
func Prepare(op codec.Opcode, payload []byte) (*Prepared, error) {
	if op != codec.Text && op != codec.Binary {
		return nil, ErrProtocol
	}
	var enc codec.Encoder
	if err := enc.Encode(true, op, payload, nil); err != nil {
		return nil, err
	}

	header := enc.HeaderBytes()
	p := &Prepared{op: op, frame: make([]byte, 0, len(header)+len(payload))}
	p.frame = append(append(p.frame, header...), payload...)
	p.headerSize = uint8(len(header))
	return p, nil
}

// PrepareAppend is Prepare for an encoder that appends: fill appends the
// payload to dst and returns the result, so a protobuf MarshalAppend or a
// JSON append marshals straight into the frame, one allocation and no copy.
// size is a capacity hint for the payload, such as proto.Size; with zero
// the frame grows as the encoder appends. A fill error is returned as is.
func PrepareAppend(op codec.Opcode, size int, fill func(dst []byte) ([]byte, error)) (*Prepared, error) {
	if op != codec.Text && op != codec.Binary {
		return nil, ErrProtocol
	}
	buf := make([]byte, codec.MaxHeaderSize, codec.MaxHeaderSize+max(size, 0))
	buf, err := fill(buf)
	if err != nil {
		return nil, err
	}
	if len(buf) < codec.MaxHeaderSize {
		return nil, ErrProtocol
	}

	payload := buf[codec.MaxHeaderSize:]
	var enc codec.Encoder
	if err := enc.Encode(true, op, payload, nil); err != nil {
		return nil, err
	}

	header := enc.HeaderBytes()
	start := codec.MaxHeaderSize - len(header)
	copy(buf[start:codec.MaxHeaderSize], header)
	p := &Prepared{op: op, frame: buf[start:]}
	p.headerSize = uint8(len(header))
	return p, nil
}

// Opcode returns the message type.
func (p *Prepared) Opcode() codec.Opcode { return p.op }

// Payload borrows the message payload.
func (p *Prepared) Payload() []byte { return p.frame[p.headerSize:] }

// frameFor picks the bytes to send on a connection: the compressed variant
// when the connection compresses and the payload clears MinSize, else plain.
// It reports whether the compressed variant was chosen. Callers hold wmu.
func (p *Prepared) frameFor(c *Conn) ([]byte, bool) {
	if c.comp.config == nil || len(p.Payload()) < c.comp.minSize {
		return p.frame, false
	}
	frame := p.compressedFor(c.comp.config)
	return frame, frame[0]&0x40 != 0 // RSV1 is clear on a plain fallback.
}

func (p *Prepared) compressedFor(comp *handshake.Compression) []byte {
	pool := compressorPool(comp)
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.variants {
		if p.variants[i].pool == pool {
			return p.variants[i].frame
		}
	}

	// Compressed against an empty dictionary, so any peer decodes it, with or
	// without history; a takeover connection then re-primes its compressor.
	cp, ok := pool.Get().(*deflate.Compressor)
	if !ok {
		cp = newCompressor(comp)
	}
	v := variant{pool: pool}
	compressed, err := cp.Compress(p.Payload(), nil)
	if err == nil {
		var enc codec.Encoder
		if err = enc.EncodeCompressed(true, p.op, compressed, nil); err == nil {
			v.frame = append(append(make([]byte, 0, len(enc.HeaderBytes())+len(compressed)), enc.HeaderBytes()...), compressed...)
		}
	}
	cp.Reset()
	pool.Put(cp)

	if err != nil {
		// Compression cannot fail on valid input; fall back rather than error.
		v.frame = p.frame
	}
	p.variants = append(p.variants, v)
	return v.frame
}

// WritePrepared sends a prepared message. On a server it writes the shared
// bytes with no encoding or copying; a client must mask, so it falls back to
// Write. A compressed variant advances the send window like any compressed
// message.
//
// On a connection with a Queue the message joins the queue in order and
// WritePrepared returns once it has been written.
func (c *Conn) WritePrepared(p *Prepared) error {
	if c.role == Client {
		return c.Write(p.op, p.Payload())
	}
	c.wmu.Lock()
	frame, err := c.preparedFrame(p)
	if err != nil {
		c.wmu.Unlock()
		return err
	}

	if q := c.queue; q != nil {
		seq, err := q.enqueue(nil, nil, frame)
		c.wmu.Unlock()
		return await(q, seq, err)
	}
	err = c.write(frame, nil)
	c.wmu.Unlock()
	return err
}

// preparedFrame checks the connection state and picks the variant to send,
// recording a compressed one in the send window. Callers hold wmu.
func (c *Conn) preparedFrame(p *Prepared) ([]byte, error) {
	if c.frag.op != 0 {
		return nil, ErrMessageOpen
	}
	if c.tx.CloseSent() {
		return nil, ErrClosing
	}
	frame, compressed := p.frameFor(c)
	if compressed && c.comp.window != nil {
		c.notePrepared(p)
	}
	return frame, nil
}
