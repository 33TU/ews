// Command broadcast runs a chat-style hub: every message a client sends is
// relayed to all connected clients, in the same order for every client.
// Messages that arrive together go out as one prepared batch. Try it with
// two terminals:
//
//	go run ./examples/broadcast
//	websocat ws://localhost:8080/
//	websocat ws://localhost:8080/
package main

import (
	"flag"
	"log"
	"net"
	"sync"
	"time"

	"github.com/33TU/ews/codec"
	"github.com/33TU/ews/handshake"
	"github.com/33TU/ews/transport"
	"github.com/33TU/ews/ws"
	"github.com/klauspost/compress/flate"
)

// A client that sends nothing and answers no ping within idleTimeout is
// dropped. Pings go out from one ticker for every client, so keepalive
// costs no timer per connection.
const (
	pingInterval = 30 * time.Second
	idleTimeout  = 2 * pingInterval
)

// A batch takes at most this many messages and stops growing past this many
// payload bytes, well inside each client's 1 MiB queue limit.
const (
	batchMessages = 128
	batchBytes    = 64 << 10
)

// client is one connection: the connection for pings, the queue broadcasts
// go to, and the transport for deadlines and closing.
type client struct {
	c *ws.Conn
	q *ws.Queue
}

var (
	clients sync.Map                                 // Set of *client.
	hub     = make(chan *ws.Prepared, batchMessages) // Readers to sendAll.
)

// each calls f on every client and closes those it fails for, which ends
// their handlers. No lock is held while f runs, so a ping blocked on one
// slow peer delays nobody else.
func each(f func(*client) error) {
	clients.Range(func(key, _ any) bool {
		if cl := key.(*client); f(cl) != nil {
			cl.c.Transport().Close()
		}
		return true
	})
}

// keepalive refreshes the read deadline when a pong arrives, so a quiet but
// live client stays connected.
type keepalive struct{ ws.DefaultControlHandler }

func (keepalive) OnPong(c *ws.Conn, _ []byte) error {
	return c.SetReadDeadline(time.Now().Add(idleTimeout))
}

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()

	server := &transport.Server{
		Handshake: handshake.Options{Compression: &handshake.Compress{Level: flate.BestSpeed, ContextTakeover: true}},
		Handler: func(conn net.Conn, res handshake.Result, _ *transport.Request) {
			c, err := ws.NewConn(conn, ws.Config{
				Role:        ws.Server,
				Compression: res.Compression,
				// Broadcasts are compressed once in Prepare, so per-connection
				// compressors would sit idle at 800 KB each; share them.
				CompressionShared: true,
				ControlHandler:    keepalive{},
			})
			if err != nil {
				return
			}

			cl := &client{c: c, q: c.NewQueue(1 << 20)} // More than 1 MiB behind: dropped.
			clients.Store(cl, nil)
			defer clients.Delete(cl)

			for {
				c.SetReadDeadline(time.Now().Add(idleTimeout))
				op, payload, err := c.ReadMessage()
				if err != nil {
					return
				}
				broadcast(op, payload)
			}
		},
	}

	go sendAll()
	go pingAll()
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("broadcast hub on %s", *addr)
	log.Fatal(server.Serve(ln))
}

// broadcast compresses and encodes the message once, on the reader's own
// goroutine, and hands it to sendAll. A full hub makes readers wait.
func broadcast(op codec.Opcode, payload []byte) {
	p, err := ws.Prepare(op, payload)
	if err != nil {
		return
	}
	hub <- p
}

// sendAll is the only goroutine that queues broadcasts, so every client
// receives them in one order. It takes a message, drains whatever else is
// already waiting, and queues the group to each client as one batch: a burst
// costs one queue operation per client, and a lone message goes out at once
// with no timer. Each message still arrives as its own WebSocket message. A
// client whose queue is full or failed is closed.
func sendAll() {
	var buf [batchMessages]*ws.Prepared
	var next *ws.Prepared // Taken from the hub but over batchBytes; starts the next batch.
	for {
		first := next
		if first == nil {
			first = <-hub
		}
		next = nil
		msgs, size := append(buf[:0], first), len(first.Payload())
	drain:
		for len(msgs) < len(buf) {
			select {
			case p := <-hub:
				if size+len(p.Payload()) > batchBytes {
					next = p
					break drain
				}
				msgs, size = append(msgs, p), size+len(p.Payload())
			default:
				break drain
			}
		}

		if len(msgs) == 1 {
			each(func(cl *client) error { return cl.q.SendPrepared(first) })
			continue
		}
		batch, err := ws.PrepareBatch(msgs)
		if err != nil {
			continue
		}
		each(func(cl *client) error { return cl.q.SendPreparedBatch(batch) })
	}
}

// pingAll pings every client from one ticker. Ping joins the queue without
// waiting, so a client that stops reading cannot hold up the ticker, and a
// failed ping (the queue's write error) closes the client.
func pingAll() {
	for range time.Tick(pingInterval) {
		each(func(cl *client) error { return cl.c.Ping(nil) })
	}
}
