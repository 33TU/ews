package ws

import (
	"bytes"
	"math/rand"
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

// A queue copies the compressed frame before returning, and a client encoder
// already owns its masked bytes. Neither path needs a second scratch buffer.
func TestSharedCompressionScratch(t *testing.T) {
	for name, role := range map[string]Role{"server": Server, "client": Client} {
		t.Run(name, func(t *testing.T) {
			var wire batchRecorder
			cfg := &handshake.Compression{Level: 1, MinSize: 1, SendContextTakeover: true, ReceiveContextTakeover: true}
			c, err := NewConn(&wire, Config{Role: role, Compression: cfg, CompressionShared: true})
			if err != nil {
				t.Fatal(err)
			}
			payload := make([]byte, 64<<10)
			rand.New(rand.NewSource(42)).Read(payload)
			if err := c.Write(codec.Binary, payload); err != nil {
				t.Fatal(err)
			}
			if role == Client && c.comp.scratch != nil {
				t.Fatal("direct client write kept a second copy of the masked frame")
			}
			q := c.NewQueue(0)
			if c.comp.scratch != nil {
				t.Fatal("attaching a queue retained scratch from the direct write")
			}
			tail := payload[len(payload)-1024:]
			if err := q.Send(codec.Binary, tail); err != nil {
				t.Fatal(err)
			}
			if err := c.Write(codec.Binary, payload[:4096]); err != nil {
				t.Fatal(err)
			}
			if c.comp.scratch != nil {
				t.Fatal("queued write retained a copy of the compressed frame")
			}

			otherRole := Client
			if role == Client {
				otherRole = Server
			}
			peer, err := NewConn(&wire, Config{Role: otherRole, Compression: cfg})
			if err != nil {
				t.Fatal(err)
			}
			for i, want := range [][]byte{payload, tail, payload[:4096]} {
				op, got, err := peer.ReadMessage()
				if err != nil || op != codec.Binary || !bytes.Equal(got, want) {
					t.Fatalf("message %d: opcode %d, %d bytes, error %v", i, op, len(got), err)
				}
			}
		})
	}
}
