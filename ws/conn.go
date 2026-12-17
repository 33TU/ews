package ws

import (
	"cmp"
	"net"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/33TU/ews/deflate"
	"github.com/33TU/ews/handshake"
)

// Role identifies the local endpoint.
type Role uint8

// The two roles. A Server reads masked frames and writes unmasked ones; a
// Client does the reverse.
const (
	Server Role = iota
	Client
)

// Defaults for the zero values of the corresponding Config fields.
const (
	DefaultReadBufferSize = 4 << 10
	DefaultMaxMessageSize = 8 << 20
	DefaultFragmentSize   = 64 << 10
	// DefaultMinSize is the payload size below which messages go uncompressed
	// when Compression.MinSize is zero: flate encoders emit literals only for
	// smaller flushed blocks, so compressing them costs CPU and adds bytes.
	DefaultMinSize = 128
)

// poolKeep is the largest buffer kept by the pools of small, frequent
// buffers. An arena, message buffer or decompressor output that grew past
// it goes to the size-class pool in internal/bufpool instead, so a huge
// message is served from storage of its own class and does not pin memory
// in a pool meant for small ones.
const poolKeep = 1 << 20

// Config describes the local endpoint and negotiated parameters.
type Config struct {
	Role Role
	// ReadBufferSize is the transport read size. Zero uses DefaultReadBufferSize.
	ReadBufferSize int
	// MaxMessageSize bounds ReadMessage. Zero uses DefaultMaxMessageSize.
	MaxMessageSize int
	// FragmentSize is the chunk WriteFrom reads and sends per frame, and so
	// the largest content it sends as a single frame. Larger fragments mean
	// fewer frames and syscalls; two buffers of this size are in flight per
	// call. Zero uses DefaultFragmentSize.
	FragmentSize int
	// ValidateUTF8 makes ReadMessage check that text messages are valid
	// UTF-8 and fail the connection with close code 1007 when they are not,
	// as RFC 6455 requires. Off by default: it costs one pass over each text
	// message, and applications that decode text themselves catch invalid
	// input anyway. Read delivers chunks unvalidated either way, and outgoing
	// text is never checked: the sender knows its own data.
	ValidateUTF8 bool
	// Compression holds negotiated permessage-deflate parameters, or nil.
	Compression *handshake.Compression
	// CompressionShared borrows a compressor from the shared pool for every
	// compressed write instead of keeping one attached to the connection.
	// Without send context takeover compressors are always shared.
	//
	// With send context takeover an attached compressor continues one
	// stream and is the fastest per message, but holds about 800 KB per
	// connection; a shared one is primed from the 32 KB window on each
	// message and costs more CPU per message but almost no memory, which
	// wins once thousands of connections compete for cache.
	CompressionShared bool
	// ControlHandler replaces the defaults. Nil uses DefaultControlHandler.
	ControlHandler ControlHandler
	// UserData is the initial value of Conn.UserData, for state a caller has
	// before the connection exists.
	UserData any
	// WriteTimeout bounds each transport write: before every write, direct
	// or a Queue's flush, the write deadline is set this far ahead, so a peer
	// that stops reading fails the write instead of holding it until the
	// kernel gives up. It applies to each write, not to a backlog: a Queue
	// flushing a megabyte gets the whole timeout for that write. A write
	// fails after at least the timeout and at most half again, since the
	// deadline is moved in steps rather than on every write. While it is set
	// the connection owns the write deadline, and the next write replaces
	// one set with SetWriteDeadline. Zero sets no deadline.
	WriteTimeout time.Duration
}

// Conn is a WebSocket connection over an upgraded transport.
// One goroutine may read at a time; writes may come from any goroutine.
type Conn struct {
	// ControlHandler overrides default control handling. Set before reading.
	ControlHandler ControlHandler

	// UserData holds application state. Concurrent access is the caller's responsibility.
	UserData any

	// Transport and configuration, fixed at construction.
	conn         net.Conn
	role         Role
	vectored     bool // conn is a kernel socket, so net.Buffers writes header and payload in one writev.
	limit        int  // MaxMessageSize.
	fragmentSize int  // WriteFrom chunk size.
	validateUTF8 bool // Check text messages in ReadMessage.
	// Deadline each transport write sets ahead of itself; zero sets none.
	writeTimeout time.Duration

	// Read side, used by the one goroutine reading at a time.
	rx        receiver
	buf       []byte  // Transport read buffer.
	msg       *msgBuf // ReadMessage assembly, pooled; held until the next read.
	msgHint   int     // Size of the last assembled message, reserved past poolKeep.
	inMessage bool    // NextMessage returned and Read has not reached io.EOF.
	readErr   error   // Terminal read state.
	decomp    decompressorContext

	// Write side. wmu guards encoder and compressor state and is held only
	// briefly; iomu serializes transport writes, taken inside wmu by direct
	// writers and alone by a Queue's writer.
	wmu   sync.Mutex
	iomu  sync.Mutex
	tx    sender
	queue *Queue // Set by NewQueue; synchronous sends then join it.
	comp  compressorContext
	frag  fragmentState
	out   writeBuffers

	// failed is the Queue's write error, stored before the writer closes
	// the transport, so the reader returns it in place of the closed read.
	failed atomic.Pointer[error]

	// armed is the write deadline armWrite last set, as an offset from
	// epoch on the monotonic clock, or zero once the application has set
	// its own.
	epoch time.Time
	armed atomic.Int64
}

// NewConn wraps an upgraded transport. Deadlines and addresses are the
// transport's, reachable through the Conn; closing it stays with the caller,
// since Close on a Conn sends the close frame. The one exception is a Queue
// whose write fails, which closes the transport so that reads end too.
func NewConn(conn net.Conn, cfg Config) (*Conn, error) {
	if conn == nil || cfg.Role != Server && cfg.Role != Client || cfg.ReadBufferSize < 0 || cfg.MaxMessageSize < 0 || cfg.FragmentSize < 0 || cfg.WriteTimeout < 0 {
		return nil, ErrInvalidConfig
	}
	comp := cfg.Compression
	if comp != nil && (comp.Level < -2 || comp.Level > 9 || comp.MinSize < 0 || !validBits(comp.SendWindowBits) || !validBits(comp.ReceiveWindowBits)) {
		return nil, ErrInvalidConfig
	}

	c := &Conn{
		ControlHandler: cfg.ControlHandler,
		UserData:       cfg.UserData,
		conn:           conn,
		role:           cfg.Role,
		limit:          cmp.Or(cfg.MaxMessageSize, DefaultMaxMessageSize),
		fragmentSize:   cmp.Or(cfg.FragmentSize, DefaultFragmentSize),
		validateUTF8:   cfg.ValidateUTF8,
		writeTimeout:   cfg.WriteTimeout,
		buf:            make([]byte, cmp.Or(cfg.ReadBufferSize, DefaultReadBufferSize)),
	}
	if cfg.WriteTimeout > 0 {
		c.epoch = time.Now()
	}
	_, c.vectored = conn.(interface {
		SyscallConn() (syscall.RawConn, error)
	})
	c.rx.Init(cfg.Role, comp != nil)
	c.tx.Init(cfg.Role)

	if comp != nil {
		c.comp.config = comp
		c.comp.minSize = cmp.Or(comp.MinSize, DefaultMinSize)
		c.comp.shared = cfg.CompressionShared
		c.comp.window = window(comp.SendContextTakeover, comp.SendWindowBits)
		c.decomp.window = window(comp.ReceiveContextTakeover, comp.ReceiveWindowBits)
	}
	return c, nil
}

// window returns a history window of the negotiated size when takeover was
// agreed for that direction, else nil.
func window(takeover bool, bits int) *deflate.Window {
	if !takeover {
		return nil
	}
	return &deflate.Window{Bits: bits}
}

func validBits(b int) bool { return b == 0 || b >= 8 && b <= 15 }

// Transport returns the connection NewConn was given, for closing it or
// anything else the Conn does not forward.
func (c *Conn) Transport() net.Conn { return c.conn }

// Role returns the endpoint the connection was created as.
func (c *Conn) Role() Role { return c.role }

// LocalAddr returns the transport's local address.
func (c *Conn) LocalAddr() net.Addr { return c.conn.LocalAddr() }

// RemoteAddr returns the transport's remote address.
func (c *Conn) RemoteAddr() net.Addr { return c.conn.RemoteAddr() }

// SetDeadline sets the transport's read and write deadlines.
func (c *Conn) SetDeadline(t time.Time) error {
	c.armed.Store(0)
	return c.conn.SetDeadline(t)
}

// SetReadDeadline sets the transport's read deadline. An expired read
// deadline interrupts the blocked read with a timeout error and leaves the
// connection usable, so it serves as an idle timeout that a handler refreshes.
func (c *Conn) SetReadDeadline(t time.Time) error { return c.conn.SetReadDeadline(t) }

// SetWriteDeadline sets the transport's write deadline. A deadline that
// expires mid-frame ends the connection, as it would any framed protocol;
// with a Queue, the writer goroutine is what it interrupts. With
// Config.WriteTimeout set, the next write replaces it with its own.
func (c *Conn) SetWriteDeadline(t time.Time) error {
	c.armed.Store(0)
	return c.conn.SetWriteDeadline(t)
}
