package hub_test

import (
	"net"
	"sync/atomic"

	"github.com/33TU/ews/codec"
	"github.com/33TU/ews/handshake"
	"github.com/33TU/ews/hub"
	"github.com/33TU/ews/transport"
	"github.com/33TU/ews/ws"
)

// A chat room: every message a client sends goes to every client, in one
// order for all of them.
func Example() {
	h := hub.New(hub.Config{})
	server := &transport.Server{
		Handler: func(conn net.Conn, res handshake.Result, _ *transport.Request) {
			c, err := ws.NewConn(conn, ws.Config{Role: ws.Server, Compression: res.Compression, CompressionShared: true})
			if err != nil {
				return
			}
			if h.Add(c) != nil { // Dropped, and its transport closed, once 1 MiB behind.
				return
			}
			defer h.Remove(c)
			for {
				op, payload, err := c.ReadMessage()
				if err != nil {
					return
				}
				p, err := ws.Prepare(op, payload) // Compressed once, here.
				if err != nil {
					return
				}
				h.Publish(p)
			}
		},
	}
	ln, _ := net.Listen("tcp", ":8080")
	server.Serve(ln)
}

// A member's queue limit is how far it may fall behind before the hub drops
// it; OnDrop replaces the default of closing its transport.
func ExampleConfig() {
	var dropped atomic.Int64
	h := hub.New(hub.Config{
		OnDrop: func(c *ws.Conn, err error) {
			dropped.Add(1)
			c.Transport().Close() // Not c.Close: it would wait behind the backlog.
		},
	})
	var c *ws.Conn // A server connection from an upgrade.
	c.NewQueue(256 << 10)
	h.Add(c)

	p, _ := ws.Prepare(codec.Text, []byte("hello"))
	h.Publish(p)
}
