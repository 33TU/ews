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
	"time"

	"github.com/33TU/ews/handshake"
	"github.com/33TU/ews/hub"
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

// keepalive refreshes the read deadline when a pong arrives, so a quiet but
// live client stays connected.
type keepalive struct{ ws.DefaultControlHandler }

func (keepalive) OnPong(c *ws.Conn, _ []byte) error {
	return c.SetReadDeadline(time.Now().Add(idleTimeout))
}

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()

	// The hub sends from one goroutine, so every client receives broadcasts
	// in one order, and groups what arrives together into one batch per
	// client. A client more than its queue limit (1 MiB) behind is dropped:
	// the hub closes its transport, which ends its read loop below.
	h := hub.New(hub.Config{})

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

			if h.Add(c) != nil {
				return
			}
			defer h.Remove(c)

			for {
				c.SetReadDeadline(time.Now().Add(idleTimeout))
				op, payload, err := c.ReadMessage()
				if err != nil {
					return
				}
				// Compress and encode once, on this reader's goroutine.
				p, err := ws.Prepare(op, payload)
				if err != nil {
					return
				}
				h.Publish(p)
			}
		},
	}

	go pingAll(h)
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("broadcast hub on %s", *addr)
	log.Fatal(server.Serve(ln))
}

// pingAll pings every client from one ticker. Ping joins the client's queue
// without waiting, so a client that stops reading cannot hold up the
// ticker; a failed ping closes the client.
func pingAll(h *hub.Hub) {
	for range time.Tick(pingInterval) {
		h.Each(func(c *ws.Conn) {
			if c.Ping(nil) != nil {
				c.Transport().Close()
			}
		})
	}
}
