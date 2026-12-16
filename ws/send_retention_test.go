package ws

import (
	"net"
	"testing"

	"github.com/33TU/ews/codec"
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
