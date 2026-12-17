package burst

import (
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/33TU/ews/bench/internal/harness"
	"github.com/33TU/ews/codec"
	"github.com/33TU/ews/hub"
	"github.com/33TU/ews/transport"
	"github.com/33TU/ews/ws"
	gorilla "github.com/gorilla/websocket"
	"github.com/klauspost/compress/flate"
	"github.com/lxzan/gws"
)

// drainLimit caps the messages the ews-drain consumer folds into one batch,
// and is the capacity of its channel.
const drainLimit = 128

// drainPublishers is how many goroutines publish into the ews-drain channel.
const drainPublishers = 4

// BenchmarkBurst delivers a burst of fresh messages to every connected
// client and times the round until all clients have received all of them.
// Every message is prepared inside the timed round. ews sends each message
// with SendPrepared on every queue; ews-batch prepares the burst, groups it
// with PrepareBatch and calls SendPreparedBatch once per queue; ews-drain has
// several publishers prepare single messages into a channel that one
// goroutine drains into batches, sending a lone message with SendPrepared;
// ews-hub is the same shape through hub.Hub with its default config.
// gws and gorilla broadcast each message as BenchmarkBroadcast does, having
// no batch API. Throughput is in messages delivered.
func BenchmarkBurst(b *testing.B) {
	rng := rand.New(rand.NewPCG(13, 17))
	for _, mode := range []harness.Mode{harness.Plain, harness.Takeover, harness.NoTakeover} {
		for _, size := range []int{64, 1 << 10} {
			for _, conns := range []int{128, 1000} {
				for _, burst := range []int{1, 4, 20, 128} {
					libs := []string{"ews", "ews-batch", "ews-drain", "ews-hub", "gws", "gorilla"}
					if mode == harness.Takeover {
						libs = libs[:5] // gorilla supports only no_context_takeover.
					}
					rng.Shuffle(len(libs), func(i, j int) { libs[i], libs[j] = libs[j], libs[i] })
					for _, lib := range libs {
						b.Run(fmt.Sprintf("compress=%s/size=%d/conns=%d/burst=%d/%s", mode, size, conns, burst, lib), func(b *testing.B) {
							runBurst(b, lib, mode, size, conns, burst)
						})
					}
				}
			}
		}
	}
}

func runBurst(b *testing.B, lib string, mode harness.Mode, size, conns, burst int) {
	var mu sync.Mutex
	var ewsConns []*ws.Conn
	var gwsConns []*gws.Conn
	var gorillaConns []*gorilla.Conn
	var srv *httptest.Server
	switch lib {
	case "gorilla":
		up := &gorilla.Upgrader{EnableCompression: mode.Compressed(), CheckOrigin: func(*http.Request) bool { return true }}
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := up.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			c.SetCompressionLevel(flate.BestSpeed)
			mu.Lock()
			gorillaConns = append(gorillaConns, c)
			mu.Unlock()
			for {
				if _, _, err := c.ReadMessage(); err != nil {
					return
				}
			}
		}))
	case "gws":
		up := harness.GwsUpgrader(mode, gws.BuiltinEventHandler{})
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			socket, err := up.Upgrade(w, r)
			if err != nil {
				return
			}
			mu.Lock()
			gwsConns = append(gwsConns, socket)
			mu.Unlock()
			for {
				msg, err := socket.ReadMessage()
				if err != nil {
					return
				}
				msg.Close()
			}
		}))
	default:
		opts := mode.Options()
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, res, err := transport.Upgrade(w, r, opts)
			if err != nil {
				return
			}
			defer conn.Close()
			c, _ := ws.NewConn(conn, ws.Config{Role: ws.Server, Compression: res.Compression, CompressionShared: true})
			c.NewQueue(0)
			mu.Lock()
			ewsConns = append(ewsConns, c)
			mu.Unlock()
			for {
				if _, _, err := c.ReadMessage(); err != nil {
					return
				}
			}
		}))
	}
	defer srv.Close()

	// Each client reports once per burst, so the wait costs the same for
	// every server and does not grow with the burst.
	received := make(chan struct{}, conns)
	for range conns {
		c := harness.Dial(b, srv.URL, mode)
		go func() {
			for n := 1; ; n++ {
				if _, p, err := c.ReadMessage(); err != nil || len(p) != size {
					return
				}
				if n%burst == 0 {
					received <- struct{}{}
				}
			}
		}()
	}
	for {
		mu.Lock()
		ready := len(ewsConns) == conns || len(gwsConns) == conns || len(gorillaConns) == conns
		mu.Unlock()
		if ready {
			break
		}
	}
	var queues []*ws.Queue
	for _, c := range ewsConns {
		queues = append(queues, c.NewQueue(0)) // Returns the queue made in the handler.
	}

	msg := harness.Payload(size, mode.Compressed())
	prepare := func() *ws.Prepared {
		p, err := ws.Prepare(codec.Binary, msg)
		if err != nil {
			panic(err)
		}
		return p
	}

	var publish func()
	var batches atomic.Int64
	switch lib {
	case "ews":
		publish = func() {
			for range burst {
				p := prepare()
				for _, q := range queues {
					if err := q.SendPrepared(p); err != nil {
						b.Fatal(err)
					}
				}
			}
		}
	case "ews-batch":
		ps := make([]*ws.Prepared, burst)
		publish = func() {
			for i := range ps {
				ps[i] = prepare()
			}
			batch, err := ws.PrepareBatch(ps)
			if err != nil {
				b.Fatal(err)
			}
			for _, q := range queues {
				if err := q.SendPreparedBatch(batch); err != nil {
					b.Fatal(err)
				}
			}
		}
	case "ews-drain":
		in := make(chan *ws.Prepared, drainLimit)
		work := make(chan int, drainPublishers)
		consumed := make(chan struct{})
		defer func() {
			close(work)
			close(in)
			<-consumed
		}()
		go func() {
			defer close(consumed)
			var buf [drainLimit]*ws.Prepared
			for first := range in {
				msgs := append(buf[:0], first)
			drain:
				for len(msgs) < len(buf) {
					select {
					case p := <-in:
						msgs = append(msgs, p)
					default:
						break drain
					}
				}
				batches.Add(1)
				if len(msgs) == 1 {
					for _, q := range queues {
						if err := q.SendPrepared(first); err != nil {
							panic(err)
						}
					}
					continue
				}
				batch, err := ws.PrepareBatch(msgs)
				if err != nil {
					panic(err)
				}
				for _, q := range queues {
					if err := q.SendPreparedBatch(batch); err != nil {
						panic(err)
					}
				}
			}
		}()
		for range drainPublishers {
			go func() {
				for n := range work {
					for range n {
						in <- prepare()
					}
				}
			}()
		}
		publish = func() {
			pubs := min(burst, drainPublishers)
			for i := range pubs {
				n := burst / pubs
				if i < burst%pubs {
					n++
				}
				work <- n
			}
		}
	case "ews-hub":
		h := hub.New(hub.Config{})
		for _, c := range ewsConns {
			if err := h.Add(c); err != nil {
				b.Fatal(err)
			}
		}
		work := make(chan int, drainPublishers)
		defer func() {
			close(work)
			h.Close()
		}()
		for range drainPublishers {
			go func() {
				for n := range work {
					for range n {
						if err := h.Publish(prepare()); err != nil {
							panic(err)
						}
					}
				}
			}()
		}
		publish = func() {
			pubs := min(burst, drainPublishers)
			for i := range pubs {
				n := burst / pubs
				if i < burst%pubs {
					n++
				}
				work <- n
			}
		}
	case "gws":
		publish = func() {
			for range burst {
				bc := gws.NewBroadcaster(gws.OpcodeBinary, msg)
				for _, c := range gwsConns {
					if err := bc.Broadcast(c, nil); err != nil {
						b.Fatal(err)
					}
				}
				bc.Close()
			}
		}
	case "gorilla":
		publish = func() {
			for range burst {
				pm, err := gorilla.NewPreparedMessage(gorilla.BinaryMessage, msg)
				if err != nil {
					b.Fatal(err)
				}
				for _, c := range gorillaConns {
					if err := c.WritePreparedMessage(pm); err != nil {
						b.Fatal(err)
					}
				}
			}
		}
	}
	round := func() {
		publish()
		for range conns {
			<-received
		}
	}

	for range 20 {
		round() // Warm up: pools, goroutines, and socket buffers settle.
	}
	b.ReportAllocs()
	b.SetBytes(int64(size * burst * conns))
	batches.Store(0)
	b.ResetTimer()
	cpu := harness.CPUTime()
	for b.Loop() {
		round()
	}
	b.StopTimer()
	cpu = harness.CPUTime() - cpu
	delivered := float64(b.N) * float64(burst) * float64(conns)
	b.ReportMetric(delivered/b.Elapsed().Seconds(), "msgs/s")
	b.ReportMetric(float64(cpu.Nanoseconds())/delivered, "cpu-ns/msg")
	if lib == "ews-drain" {
		b.ReportMetric(float64(b.N)*float64(burst)/float64(batches.Load()), "msgs/batch")
	}
}
