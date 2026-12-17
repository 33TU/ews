// Package hub broadcasts prepared messages to a set of server connections,
// in one order for every connection, batching bursts.
//
// One goroutine per Hub sends. It takes a published message, drains
// whatever else is already waiting, and queues the group to every member's
// ws.Queue as one ws.PreparedBatch: a burst costs one queue operation per
// member, and a lone message goes out at once with no timer. Each message
// still arrives as its own WebSocket message.
//
// Publishers prepare their messages, so compression runs on their
// goroutines, once per message, not on the hub's.
//
// A member that falls behind by more than its queue limit, or whose queue
// failed, is removed and handed to Config.OnDrop; by default its transport
// is closed, which ends its read loop. The queue limit is therefore the
// slow-client policy: set it with Conn.NewQueue before Add.
package hub

import (
	"errors"
	"sync"

	"github.com/33TU/ews/ws"
)

// ErrClosed is returned by Publish and Add after Close.
var ErrClosed = errors.New("ews/hub: closed")

// Config tunes a Hub. The zero value is ready to use.
type Config struct {
	// BatchMessages caps the messages in one batch. Zero means 128.
	BatchMessages int

	// BatchBytes stops a batch from growing past this many payload bytes; a
	// message larger than this goes alone. Zero means 64 KiB. A queue
	// refuses a batch larger than its free room whole, even when empty, so
	// keep this well below the members' queue limits (1 MiB by default).
	BatchBytes int

	// Buffer is how many published messages may wait for the sender before
	// Publish blocks. Zero means BatchMessages.
	Buffer int

	// OnDrop is called on the hub's goroutine for a member whose queue
	// refused a message: ws.ErrQueueFull for one that fell behind, or the
	// queue's write error. The member is already removed. Nil closes its
	// transport. A member whose connection has already sent a close frame
	// is removed without OnDrop, leaving the close handshake to its owner. OnDrop must not block: every member waits for it. It may
	// call Add and Remove but not Publish or Hub.Close, which wait for the
	// hub's goroutine, nor Conn.Close, which waits behind the member's
	// backlog.
	OnDrop func(c *ws.Conn, err error)
}

// Hub sends every published message to every member. Its methods are safe
// for concurrent use.
type Hub struct {
	cfg  Config
	in   chan *ws.Prepared
	done chan struct{} // Closed when the sender has exited.

	// pub guards closed and the close of in: Publish holds it shared while
	// sending, so a message Publish accepted is never stranded by Close.
	pub    sync.RWMutex
	closed bool

	// mu guards the member list. The sender holds it for one pass over the
	// members, so Add and Remove wait at most one pass.
	mu      sync.Mutex
	members []member
	stopped bool // Close was called; Add refuses. Under mu, not pub, so OnDrop may call Add while a Publish is blocked.
	index   map[*ws.Conn]int
}

type member struct {
	c *ws.Conn
	q *ws.Queue
}

// New starts a Hub's sender goroutine. Close stops it.
func New(cfg Config) *Hub {
	if cfg.BatchMessages <= 0 {
		cfg.BatchMessages = 128
	}
	if cfg.BatchBytes <= 0 {
		cfg.BatchBytes = 64 << 10
	}
	if cfg.Buffer <= 0 {
		cfg.Buffer = cfg.BatchMessages
	}
	h := &Hub{
		cfg:   cfg,
		in:    make(chan *ws.Prepared, cfg.Buffer),
		done:  make(chan struct{}),
		index: make(map[*ws.Conn]int),
	}
	go h.run()
	return h
}

// Add makes c a member: it receives every batch the hub sends after Add
// returns. c must be a server connection. Its queue is created with the
// default 1 MiB limit unless Conn.NewQueue made one first; a limit at or
// below Config.BatchBytes drops the member on its first full batch, since a
// queue refuses a batch larger than its limit even when empty. A member
// must not write fragmented messages (BeginMessage) itself: a broadcast that
// arrives mid-message is refused and drops it. Adding a member twice changes
// nothing. Add returns ws.ErrInvalidConfig for a client connection, which
// cannot take batches, and ErrClosed after Close.
//
// To send a new member its initial state, queue it on the connection before
// Add: the queue keeps it ahead of every broadcast.
func (h *Hub) Add(c *ws.Conn) error {
	if c.Role() != ws.Server {
		return ws.ErrInvalidConfig
	}
	q := c.NewQueue(0)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped {
		return ErrClosed
	}
	if _, ok := h.index[c]; ok {
		return nil
	}
	h.index[c] = len(h.members)
	h.members = append(h.members, member{c, q})
	return nil
}

// Remove takes c out of the hub; nothing is queued to it after Remove
// returns. Messages already queued are still written. Removing a connection
// that is not a member changes nothing.
func (h *Hub) Remove(c *ws.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.removeLocked(c)
}

func (h *Hub) removeLocked(c *ws.Conn) {
	i, ok := h.index[c]
	if !ok {
		return
	}
	last := len(h.members) - 1
	if i != last {
		h.members[i] = h.members[last]
		h.index[h.members[i].c] = i
	}
	h.members[last] = member{}
	h.members = h.members[:last]
	delete(h.index, c)
}

// Each calls f for every member, outside the hub's lock, so f may block
// and may call Add and Remove; members added or removed meanwhile may or
// may not be visited.
func (h *Hub) Each(f func(c *ws.Conn)) {
	h.mu.Lock()
	conns := make([]*ws.Conn, len(h.members))
	for i, m := range h.members {
		conns[i] = m.c
	}
	h.mu.Unlock()
	for _, c := range conns {
		f(c)
	}
}

// Len returns the number of members.
func (h *Hub) Len() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.members)
}

// Publish hands p to the sender, blocking while Config.Buffer messages are
// already waiting. Every member receives messages in the order the hub
// accepted them; messages from one goroutine keep their order. A nil p
// returns ws.ErrProtocol.
func (h *Hub) Publish(p *ws.Prepared) error {
	if p == nil {
		return ws.ErrProtocol
	}
	h.pub.RLock()
	defer h.pub.RUnlock()
	if h.closed {
		return ErrClosed
	}
	h.in <- p
	return nil
}

// Close stops accepting messages, waits until everything already published
// has been queued to the members, and stops the sender. Members and their
// connections are left as they are. Calling Close again does nothing.
func (h *Hub) Close() {
	h.mu.Lock()
	h.stopped = true
	h.mu.Unlock()
	h.pub.Lock()
	if !h.closed {
		h.closed = true
		close(h.in)
	}
	h.pub.Unlock()
	<-h.done
}

// run is the sender: it groups what is waiting into batches and sends each
// to every member, until Close closes in and it has been drained.
func (h *Hub) run() {
	defer close(h.done)
	buf := make([]*ws.Prepared, 0, h.cfg.BatchMessages)
	var next *ws.Prepared // Taken from in but over BatchBytes; starts the next batch.
	for {
		first := next
		if first == nil {
			var ok bool
			if first, ok = <-h.in; !ok {
				return
			}
		}
		next = nil
		msgs, size := append(buf[:0], first), len(first.Payload())
	drain:
		for len(msgs) < cap(msgs) {
			select {
			case p, ok := <-h.in:
				if !ok {
					break drain // Closed: send this batch, then exit at the top.
				}
				if size+len(p.Payload()) > h.cfg.BatchBytes {
					next = p
					break drain
				}
				msgs, size = append(msgs, p), size+len(p.Payload())
			default:
				break drain
			}
		}
		h.send(msgs)
		clear(msgs)
	}
}

// send queues msgs to every member and drops those that refuse.
func (h *Hub) send(msgs []*ws.Prepared) {
	var batch *ws.PreparedBatch
	if len(msgs) > 1 {
		batch, _ = ws.PrepareBatch(msgs) // Cannot fail: msgs are nonempty and prepared.
	}
	type drop struct {
		c   *ws.Conn
		err error
	}
	var drops []drop

	h.mu.Lock()
	for _, m := range h.members {
		var err error
		if batch != nil {
			err = m.q.SendPreparedBatch(batch)
		} else {
			err = m.q.SendPrepared(msgs[0])
		}
		if err != nil {
			drops = append(drops, drop{m.c, err})
		}
	}
	for _, d := range drops {
		h.removeLocked(d.c)
	}
	h.mu.Unlock()

	for _, d := range drops {
		switch {
		case errors.Is(d.err, ws.ErrClosing):
			// The application closed it and owns the close handshake;
			// closing the transport could cut off its close frame.
		case h.cfg.OnDrop != nil:
			h.cfg.OnDrop(d.c, d.err)
		default:
			d.c.Transport().Close()
		}
	}
}
