package deflate

import (
	"bytes"
	"strconv"
	"testing"
)

func TestWindowGrowsWithHistory(t *testing.T) {
	var w Window
	p := make([]byte, 1024)
	w.Add(p)
	if got := cap(w.buf); got != len(p) {
		t.Fatalf("first %d-byte payload reserved %d bytes", len(p), got)
	}
	w.Reset()
	if len(w.dict()) != 0 || cap(w.buf) != len(p) {
		t.Fatalf("after reset: dictionary length %d, capacity %d", len(w.dict()), cap(w.buf))
	}
	if allocs := testing.AllocsPerRun(10, func() {
		w.Reset()
		w.Add(p)
	}); allocs != 0 {
		t.Fatalf("reusing a short history allocated %v times", allocs)
	}
}

func TestWindowKeepsLatestBytes(t *testing.T) {
	for bits := 8; bits <= 15; bits++ {
		t.Run(strconv.Itoa(bits), func(t *testing.T) {
			w := Window{Bits: bits}
			size := w.Size()
			var history []byte
			for range 2 {
				for _, n := range []int{0, 1, 13, size/4 - 1, size/2 + 3, size - 1, size - 3, size / 2, size, size + 9, 17} {
					p := make([]byte, n)
					for i := range p {
						p[i] = byte((i + len(history)) % 251)
					}
					history = append(history, p...)
					w.Add(p)
					want := history[max(0, len(history)-size):]
					if !bytes.Equal(w.dict(), want) {
						t.Fatalf("dictionary differs after %d bytes and a %d-byte append", len(history), n)
					}
					if cap(w.buf) > 2*size {
						t.Fatalf("buffer capacity %d exceeds twice the window size %d", cap(w.buf), size)
					}
				}
				w.Reset()
				history = history[:0]
			}
		})
	}
}
