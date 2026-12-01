package ws

import (
	"net"
	"testing"

	"github.com/33TU/ews/codec"
	"github.com/33TU/ews/handshake"
)

// A server encoder borrows its input. Even sending a short slice can hold
// its whole backing array if the connection keeps the frame while idle.
func TestServerReleasesEncodedPayload(t *testing.T) {
	for _, queued := range []bool{false, true} {
		c, err := NewConn(sink{}, Config{Role: Server})
		if err != nil {
			t.Fatal(err)
		}
		var q *Queue
		if queued {
			q = c.NewQueue(0)
		}
		check := func(op string, err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			if c.tx.enc.PayloadBytes() != nil {
				t.Fatalf("queued=%t: %s retained its payload", queued, op)
			}
		}
		payload := []byte("payload")
		check("Write", c.Write(codec.Binary, payload))
		check("Ping", c.Ping(payload))
		check("Pong", c.Pong(payload))
		if err := c.BeginMessage(codec.Binary); err != nil {
			t.Fatal(err)
		}
		check("WriteChunk", c.WriteChunk(payload))
		check("EndMessage", c.EndMessage())
		if queued {
			check("Send", q.Send(codec.Binary, payload))
			if err := q.Wait(); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestFailedWriteReleasesEncodedPayload(t *testing.T) {
	writer, peer := net.Pipe()
	defer writer.Close()
	peer.Close()
	c, err := NewConn(writer, Config{Role: Server})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Write(codec.Binary, []byte("failed write")); err == nil {
		t.Fatal("expected a transport error")
	}
	if c.tx.enc.PayloadBytes() != nil {
		t.Fatal("failed write retained its payload")
	}
}

func TestClosedWriteSkipsCompression(t *testing.T) {
	for _, path := range []string{"Write", "Queue.Send"} {
		t.Run(path, func(t *testing.T) {
			c, err := NewConn(sink{}, Config{Role: Server, Compression: &handshake.Compression{
				Level: 1, MinSize: 1, SendContextTakeover: true,
			}})
			if err != nil {
				t.Fatal(err)
			}
			send := c.Write
			if path == "Queue.Send" {
				send = c.NewQueue(0).Send
			}
			p, err := Prepare(codec.Text, []byte("first message"))
			if err != nil {
				t.Fatal(err)
			}
			if err := c.WritePrepared(p); err != nil {
				t.Fatal(err)
			}
			if err := c.Close(1000, ""); err != nil {
				t.Fatal(err)
			}
			pending := c.comp.npending
			if err := send(codec.Text, []byte("too late")); err != ErrClosing {
				t.Fatalf("got %v, want ErrClosing", err)
			}
			if c.comp.attached != nil || c.comp.npending != pending {
				t.Fatal("rejected write started compression or applied pending history")
			}
		})
	}
}
