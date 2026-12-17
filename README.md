# ews

A WebSocket library for Go built around plain `[]byte`: no allocations on the
hot paths, streaming in both directions, and the transport left in your hands.

```sh
go get github.com/33TU/ews@latest
```

Requires Go 1.27. Passes the full Autobahn test suite.

![Echo by payload size, compressed with context takeover, 128 connections](bench/echo/echo-sizes-compressed.svg)

![Echo by payload size, compressed without context takeover, 128 connections](bench/echo/echo-sizes-nocontext.svg)

Echo throughput with permessage-deflate on, one round trip at a time per
connection, on a 9950X3D. With context takeover the lead is the compressor that
stays attached to the connection; without it the libraries tie until the
allocations of a 256 KiB message separate them. Uncompressed, every well-built
Go library ties on this test up to 16 KiB and ews pulls ahead at 256 KiB;
[bench/](bench/README.md) has that chart and the rest.

## Packages

| package     | what it does                                                                                   |
| ----------- | ---------------------------------------------------------------------------------------------- |
| `ws`        | connections: read and write messages over an upgraded transport                                |
| `transport` | get a connection: `Upgrade` inside `net/http`, `Server` without it, `Dial` for clients         |
| `events`    | serve connections through a handler with one method per event, over `transport` and `ws.Serve` |
| `hub`       | broadcast to many connections in one order, sending bursts as prepared batches                 |
| `handshake` | the opening handshake rules, including `permessage-deflate` negotiation                        |
| `codec`     | frame encoding and decoding                                                                    |
| `deflate`   | per-message compression with context takeover                                                  |

## Server

```go
server := &transport.Server{
	Handshake: handshake.Options{
		Compression: &handshake.Compress{Level: flate.BestSpeed, ContextTakeover: true},
	},
	Handler: func(conn net.Conn, res handshake.Result, _ *transport.Request) {
		c, err := ws.NewConn(conn, ws.Config{Role: ws.Server, Compression: res.Compression})
		if err != nil {
			return
		}
		for {
			op, payload, err := c.ReadMessage() // Borrowed until the next read: copy to keep it.
			if err != nil {
				return
			}
			if err := c.Write(op, payload); err != nil {
				return
			}
		}
	},
}
ln, _ := net.Listen("tcp", ":8080")
log.Fatal(server.Serve(ln))
```

Inside an existing `net/http` handler, `transport.Upgrade(w, r, opts)` returns
the same `conn, res` pair. Read on a goroutine of your own and return from the
handler: `net/http` keeps about 10 KB of request state alive until it returns,
100 MB at ten thousand connections. The read loop above is what `ws.Serve` does:

```go
err := ws.Serve(c, ws.MessageFunc(func(c *ws.Conn, op codec.Opcode, payload []byte) error {
	return c.Write(op, payload) // Returns a *ws.CloseError when the peer closes.
}))
```

Or as a handler with one method per event, the shape a gws handler takes. Every
event is written out below to show the interface; `events.Base` supplies
defaults for whatever a handler leaves out, and a panic in a handler ends that
connection rather than the process. The whole `echo-events` example:

```go
// echo serves every connection. The read deadline set on open is refreshed
// by each message and pong, so a silent peer is dropped after a minute.
type echo struct{}

func (echo) OnOpen(c *events.Conn) {
	log.Printf("%s connected", c.Request.RemoteAddr)
	c.SetReadDeadline(time.Now().Add(time.Minute))
	c.UserData = time.Now() // Anything you want to keep per connection.
}

func (echo) OnMessage(c *events.Conn, op codec.Opcode, payload []byte) error {
	c.SetReadDeadline(time.Now().Add(time.Minute))
	return c.Write(op, payload)
}

// OnPing owns the reply: a handler that takes pings must send the pong.
func (echo) OnPing(c *events.Conn, payload []byte) error {
	return c.Pong(payload)
}

func (echo) OnPong(c *events.Conn, _ []byte) error {
	return c.SetReadDeadline(time.Now().Add(time.Minute))
}

// OnClose is the last event: a *ws.CloseError when the peer closed
// cleanly, a *events.PanicError when a handler panicked, or the read error.
func (echo) OnClose(c *events.Conn, err error) {
	since := time.Since(c.UserData.(time.Time)).Round(time.Second)
	if _, ok := errors.AsType[*ws.CloseError](err); ok {
		log.Printf("%s closed after %s", c.Request.RemoteAddr, since)
		return
	}
	log.Printf("%s lost after %s: %v", c.Request.RemoteAddr, since, err)
}

func main() {
	server := &transport.Server{
		Handshake: handshake.Options{
			Compression: &handshake.Compress{Level: flate.BestSpeed, ContextTakeover: true},
		},
		Handler: events.Serve(echo{}, ws.Config{MaxMessageSize: 32 << 20, ValidateUTF8: true}),
	}

	ln, err := net.Listen("tcp", ":9005")
	if err != nil {
		log.Fatal(err)
	}

	log.Fatal(server.Serve(ln))
}
```

## Client

```go
conn, res, err := transport.Dial(ctx, "wss://example.com/socket", transport.DialOptions{})
if err != nil {
	return err
}
defer conn.Close()
c, err := ws.NewConn(conn, ws.Config{Role: ws.Client, Compression: res.Compression})
```

Or with the events shape, where `Dial` runs the handler until the connection
ends and returns the error `OnClose` saw, so a reconnect loop is a loop over it.
State you have at dial time reaches `OnOpen` through `Config.UserData`:

```go
type client struct{ events.Base }

func (client) OnOpen(c *events.Conn) { c.Write(codec.Text, []byte("hello")) }

func (client) OnMessage(c *events.Conn, op codec.Opcode, payload []byte) error {
	log.Printf("%s", payload)
	return nil
}

err := events.Dial(ctx, "wss://example.com/socket", transport.DialOptions{}, client{}, ws.Config{UserData: state})
```

## Reading and writing

Three ways to read, one goroutine at a time:

- `ReadMessage()` returns the whole message, valid until the next read.
- `NextMessage()` then `Read(b)` delivers it in chunks as frames arrive, ending
  with `io.EOF`. Compressed messages inflate as they stream.
- `WriteTo(w)` relays the rest of the message to an `io.Writer`; `io.Copy` uses
  it.

Writing from any goroutine:

- `Write(op, p)` sends one message.
- `BeginMessage`, `WriteChunk`, `EndMessage` send a message of unknown length as
  fragments; `WriteFrom(op, r)` does that for an `io.Reader`.
- `NewQueue(limit)` gives an asynchronous queue that coalesces a burst into one
  write and refuses with `ErrQueueFull` past its limit instead of blocking on a
  slow peer.
- `Prepare(op, p)` encodes a message once for every recipient; hand it to
  `WritePrepared` or a queue's `SendPrepared`. `PrepareAppend` lets an encoder
  marshal straight into the frame.
- `NetConn(c, op)` turns the connection into a `net.Conn` for tunneling.

Pings are answered and close frames echoed by the default `ControlHandler`.
Deadlines and addresses are forwarded from the `net.Conn` you were given;
closing it is yours, through `Transport()` if you no longer hold it. The one
exception is a queue whose write fails: it closes the transport, so a blocked
read returns the write error. `Config.WriteTimeout` sets the write deadline
before each write, so a peer that stops reading fails the write instead of
holding it until the kernel gives up.
`hub.Hub` broadcasts to a set of connections in one order, sending bursts as
prepared batches; `examples/broadcast` uses it with a read deadline and one
ping ticker.

## Examples

Runnable programs under `examples/`, each started with
`go run ./examples/<name>`:

| Program         | Shows                                                                                                          |
| --------------- | -------------------------------------------------------------------------------------------------------------- |
| `echo`          | `transport.Server` with the synchronous read and write loop; the shape the Autobahn suite tests                |
| `echo-http`     | the same behind an `http.Handler` through `transport.Upgrade`, using `ws.Serve`, with optional TLS             |
| `echo-stream`   | relaying each message frame by frame with `NextMessage` and `WriteFrom`, memory bounded by `FragmentSize`      |
| `echo-queue`    | replies through a `Queue`, so a slow peer is dropped at its limit instead of stalling the reader               |
| `echo-events`   | the same server as an `events.Handler`, one method per event, the shape a gws handler takes                    |
| `broadcast`     | a chat room on `hub.Hub`: one order for every client, bursts as prepared batches, one ping ticker, a deadline  |
| `client`        | `transport.Dial`; types lines to any of the servers, or streams a file through one and checks the echo         |
| `client-events` | the chat client as an `events.Handler` through `events.Dial`, with dial-time state in `UserData`               |
| `tunnel`        | TCP over WebSocket both ways with `NetConn`, so `io.Copy` carries any protocol; `ssh` through a WebSocket port |

The read, write, queue, prepare and tunnel methods have runnable examples on
[pkg.go.dev](https://pkg.go.dev/github.com/33TU/ews/ws#pkg-examples). These
show what is particular to ews:

Read a message in chunks as its frames arrive, inflating compressed ones on the
way:

```go
op, err := c.NextMessage()
buf := make([]byte, 32<<10)
for {
	n, err := c.Read(buf)
	if err == io.EOF {
		break
	}
	handle(op, buf[:n])
}
```

Send a burst without waiting on the peer; a client more than 1 MiB behind is
dropped:

```go
q := c.NewQueue(1 << 20)
for _, event := range events {
	if err := q.Send(codec.Text, event); err != nil { // ErrQueueFull past the limit.
		conn.Close()
		return
	}
}
```

Broadcast one message to every connection, encoded and compressed once:

```go
p, _ := ws.Prepare(codec.Text, payload)
for _, q := range queues {
	q.SendPrepared(p) // Shared bytes, nothing allocated per recipient.
}
```

Broadcast several prepared messages to a room in one queue operation per
subscriber. Each subscriber receives each message separately, in order.
The same batch can serve plain and compressed connections.

```go
batch, err := ws.PrepareBatch(messages) // []*ws.Prepared
if err != nil {
	return err
}
for _, subscriber := range room {
	if err := subscriber.queue.SendPreparedBatch(batch); errors.Is(err, ws.ErrQueueFull) {
		subscriber.conn.Transport().Close() // This room disconnects slow peers.
	}
}
```

Or let a `hub.Hub` group the bursts: publishers prepare messages on their own
goroutines, and one sender batches whatever is waiting, so every member
receives the same order. A member more than its queue limit behind is
dropped.

```go
h := hub.New(hub.Config{})
h.Add(c) // In each connection's handler, with defer h.Remove(c).
p, _ := ws.Prepare(codec.Text, payload)
h.Publish(p)
```

Tunnel another protocol over the connection:

```go
nc := ws.NetConn(c, codec.Binary) // A net.Conn: one message per Write.
go io.Copy(nc, upstream)
io.Copy(upstream, nc)
```

## Compression

Pass the negotiated `res.Compression` into `ws.Config` and messages of at least
`MinSize` bytes, 128 by default, are compressed. A connection with send context
takeover keeps a compressor attached, about 800 KB, and is fastest on small
messages; `CompressionShared: true` borrows a pooled one per message instead and
wins on large messages once hundreds of connections compete for cache.

## Performance

Uncompressed echo sits within a few percent of a raw TCP echo for every
well-built Go library; the differences are in compression, large messages,
fan-out, memory and allocations, where ews allocates nothing on the hot paths.
Two results stand out. In lxzan's
[go-websocket-benchmark](https://github.com/33TU/go-websocket-benchmark), the
harness behind gws's published chart, every server below answers the full
offered load of the rate test at 10k connections, to within 0.4 percent, and
the difference is the CPU it takes:

| server   | echoes per second per CPU percent | CPU  |
| -------- | --------------------------------- | ---- |
| ews      | 10,994                            | 181% |
| ews_sync | 6,942                             | 287% |
| quickws  | 6,766                             | 295% |
| gws_std  | 6,709                             | 297% |
| gws      | 6,480                             | 307% |
| gorilla  | 6,439                             | 309% |
| nbio_std | 5,772                             | 346% |
| nettyws  | 5,665                             | 351% |

That table is plaintext. The same test over TLS narrows it, since encryption
is a cost none of them avoid: ews answers the whole offered load on 335
percent CPU while gws and ews_sync sit near 450 and end the window 0.2 to 0.3
percent behind it, so the lead becomes 1.36 times the echoes per CPU point
rather than 1.7.

And at 256 KiB payloads over 10,000 connections, where every library reaches the
loopback ceiling, memory follows what each holds per message:

| server   | echoes/s | median round trip | CPU  | memory  |
| -------- | -------- | ----------------- | ---- | ------- |
| ews      | 16,241   | 8.0 ms            | 154% | 160 MB  |
| ews_sync | 16,570   | 6.6 ms            | 143% | 176 MB  |
| nbio_std | 16,633   | 7.5 ms            | 177% | 198 MB  |
| gws      | 12,772   | 14.0 ms           | 396% | 309 MB  |
| gws_std  | 13,411   | 27.7 ms           | 427% | 290 MB  |
| gorilla  | 16,097   | 7.2 ms            | 160% | 4.29 GB |
| quickws  | 14,249   | 12.6 ms           | 228% | 5.38 GB |
| nettyws  | 12,147   | 12.6 ms           | 341% | 9.90 GB |

Every row is from one run on 2026-12-17 at ews v0.6.0 with each library at
its current release, three passes with gws first and last as drift check;
each row is that server's median pass. ews had one slow 256 KiB pass at
13.4k, as in earlier runs, and gws ranged from 11.4k to 13.4k. Updating nbio
also updated the harness's client, which takes less CPU from every server in
the rate test and more so from gws, so the lead there reads 1.7 where
earlier runs read 1.8 with neither library changed. Every run is in the
fork's results directory.

![Broadcast, compressed](bench/broadcast/broadcast-compressed.svg)

Bursts are where batching shows. Sent one at a time every asynchronous
server ties; when messages arrive together, a `PreparedBatch` or a `hub.Hub`
is one queue operation and one write per client for the whole burst, while a
library without a batch send still pays per message:

![Bursts to 1000 connections, uncompressed](bench/burst/burst-plain.svg)

![Text validation, 128 connections](bench/utf8/utf8-128conn.svg)

[bench/](bench/README.md) has the method, the compressed echo charts, the SIMD
build's results, the TLS results and what is behind each number, with raw output
committed so every table can be regenerated.

## Tuning the socket

Sending large messages to many connections at once, the socket send buffer is a
larger lever than anything in this library, and the useful direction is to cap
it rather than raise it. Linux autotunes it into the megabytes; a sender that
fills one puts more in flight than the reader consumes while it is still
cache-resident, so the payload makes a round trip to memory on the way.

This needs a connection to be backlogged past a buffer's worth before it
applies, which means fan-out or streaming. A request-response server never gets
there, whatever its messages weigh: with one message in flight per connection
the buffer never fills, autotuning never grows it, and a cap has nothing to take
away. Capping both buffers on every server in the 10k- connection echo harness
moved nothing at 1 KiB or at 256 KiB.

Where it does apply, delivering 6 MiB to 128 loopback connections, with no
WebSocket work at all so that only the socket varies:

| `SO_SNDBUF` | throughput |
| ----------- | ---------- |
| autotuned   | 50.6 GB/s  |
| 64 KiB      | 96.7 GB/s  |
| 128 KiB     | 107.8 GB/s |
| 256 KiB     | 109.2 GB/s |
| 512 KiB     | 94.5 GB/s  |
| 2 MiB       | 68.8 GB/s  |

In that one-directional shape it is the send buffer that does the work: capping
it and leaving the receive buffer autotuned measured 112.7 GB/s, and doing the
opposite measured 50.9, which is what the default already gives. Traffic that
carries payload both ways puts the receive buffer in the other leg, so the two
are usually set together. Below about 64 KiB the extra syscalls cost more than
the cache saves.

ews never sets this. Every path hands you the socket, so a cap goes in
`net.ListenConfig.Control` for a whole listener, or beside `NewConn` for one
connection:

```go
if tc, ok := conn.(*net.TCPConn); ok {
	tc.SetWriteBuffer(256 << 10)
}
```

Measure it on your own traffic rather than adopting a number. The optimum moves
with the message size, and past it the cap costs more than it buys: on the
broadcast benchmark that same 256 KiB took the 6 MiB cell at 128 connections
from 44 ms per round to 32, and the 2 MiB cell from 3.8 to 10. Over a real
network a small send buffer also caps throughput on any path with a
bandwidth-delay product above it.

## Development

```sh
just check           # fmt, vet, race suite
just test-simd
just autobahn        # needs podman or docker
just bench-echo      # also bench-broadcast, bench-utf8, and -simd variants
```

The benchmark recipes run at `GOMAXPROCS=8` so results from different machines
measure the same shape; each results file records the thread count and library
versions. The committed tables were run pinned to the eight cores of one die
(`taskset -c 0-7`), so the threads share one L3.
