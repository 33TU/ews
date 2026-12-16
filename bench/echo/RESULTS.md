# Echo benchmark results

Run at ews commit `fdfc9a5` with `go test -run '^$' -bench Echo -benchtime 1s`; tables and charts generated from the saved output by `go run ../cmd/results` on 2026-12-16.

![echo-sizes-compressed](echo-sizes-compressed.svg)

![echo-sizes-nocontext](echo-sizes-nocontext.svg)

![echo-sizes](echo-sizes.svg)

![echo-plain](echo-plain.svg)

![echo-compressed](echo-compressed.svg)

![echo-nocontext](echo-nocontext.svg)

## Setup

- CPU: AMD Ryzen 9 9950X3D 16-Core Processor
- Kernel: 7.3.8-1-cachyos
- Go: go1.27.5-X:nodwarf5, default build: SWAR masking and the shift-based UTF-8 validator
- GOMAXPROCS: 8
- gws: v1.10.3
- coder/websocket: v1.8.16
- gorilla/websocket: v1.5.3

Echo servers behind `httptest` on loopback TCP, all driven by the same ews client, one ping-pong at a time per connection. Throughput counts payload bytes in one direction per round trip. Allocations are process-wide per message; the ews client allocates nothing, so they are effectively the server's.

- `ews`: `ws.Conn` with `ReadMessage` and `Write`, default 4 KiB read buffer. With compression it keeps a compressor attached per connection.
- `ews-shared`: the same with `CompressionShared`, borrowing a pooled compressor per message as gws and coder do. Takeover table only; it is identical to `ews` otherwise.
- `ews-stream`: `NextMessage` then `WriteFrom` reading the connection itself, so no message is held whole and compressed input is inflated as its frames arrive. Messages above `FragmentSize` (64 KiB) go out as several frames, each compressed chunk flushed on its own, and each chunk is copied out of the read buffer, which is what separates it from `ews` at 256 KiB. This is ews's streaming shape, against `gws-stream` and `coder-stream`.
- `ews-events`: the same echo as an `events.Handler` behind `events.HTTP`, one method per event, against `gws-events`.
- `gws`: gws's `ReadMessage` and `WriteMessage` in a loop, the like-for-like shape against ews. Its event-driven `ReadLoop` shares the frame path and measured the same within noise.
- `gws-stream`: gws's `NextReader` piped into `WriteFile`, so no message is held whole.
- `gws-events`: gws's `ReadLoop` driving an `OnMessage` handler that writes the message back, the shape gws documents.
- `coder`: coder/websocket with `Read` and `Write` in a loop.
- `coder-stream`: coder/websocket piping `Reader` into `Writer` through a reusable buffer, so no message is held whole.
- `gorilla`: gorilla/websocket with `ReadMessage` and `WriteMessage` in a loop. Uncompressed and no-takeover tables only, since gorilla negotiates only `no_context_takeover`.
- `gorilla-stream`: gorilla/websocket piping `NextReader` into `NextWriter` through a reusable buffer.

Compression is permessage-deflate at flate level 1, every message compressed, in two modes that are separate tables because they are different work. With context takeover each direction keeps a 32 KB history that every message extends, so the inflater is primed with a dictionary per message and both ends copy history; it compresses real traffic far better. Without takeover each message is compressed on its own. gws is configured for 15-bit windows to match the 32 KB window ews uses, since its default is 12 bits. coder/websocket uses its fixed level and pooled flate readers and writers, with its compression threshold lowered so that, like the others, it compresses every message. gorilla/websocket uses the standard library's flate. Compressed payloads are repeated JSON-like text; uncompressed payloads are random bytes.

Single-connection small-message cells are dominated by loopback round-trip latency and vary more between runs than large-message and allocation figures. Beyond the machine's thread count, more connections measure scheduling and per-connection overhead rather than parallelism.

## Uncompressed

| Size | Conns | ews | ews-stream | ews-events | gws | gws-stream | gws-events | coder | coder-stream | gorilla | gorilla-stream | allocs/op ews / ews-stream / ews-events / gws / gws-stream / gws-events / coder / coder-stream / gorilla / gorilla-stream |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 64 B | 1 | 20 MB/s | 19 MB/s | 20 MB/s | 19 MB/s | 19 MB/s | 19 MB/s | 14 MB/s | 13 MB/s | 19 MB/s | 19 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 / 16 / 2 / 2 |
| 64 B | 32 | 111 MB/s | 110 MB/s | 111 MB/s | 110 MB/s | 108 MB/s | 111 MB/s | 85 MB/s | 84 MB/s | 107 MB/s | 108 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 / 16 / 2 / 2 |
| 64 B | 128 | 122 MB/s | 121 MB/s | 121 MB/s | 121 MB/s | 119 MB/s | 122 MB/s | 89 MB/s | 88 MB/s | 114 MB/s | 120 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 / 16 / 2 / 2 |
| 64 B | 512 | 124 MB/s | 123 MB/s | 124 MB/s | 124 MB/s | 119 MB/s | 123 MB/s | 92 MB/s | 88 MB/s | 117 MB/s | 121 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 / 16 / 2 / 2 |
| 64 B | 1024 | 124 MB/s | 123 MB/s | 124 MB/s | 123 MB/s | 120 MB/s | 123 MB/s | 92 MB/s | 88 MB/s | 117 MB/s | 122 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 / 16 / 2 / 2 |
| 64 B | 2048 | 123 MB/s | 121 MB/s | 121 MB/s | 121 MB/s | 117 MB/s | 121 MB/s | 89 MB/s | 86 MB/s | 116 MB/s | 120 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 / 16 / 2 / 2 |
| 1 KiB | 1 | 303 MB/s | 298 MB/s | 301 MB/s | 295 MB/s | 287 MB/s | 296 MB/s | 182 MB/s | 204 MB/s | 258 MB/s | 293 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 24 (2 KB) / 16 / 5 (2 KB) / 2 |
| 1 KiB | 32 | 1.7 GB/s | 1.7 GB/s | 1.7 GB/s | 1.7 GB/s | 1.7 GB/s | 1.7 GB/s | 1.0 GB/s | 1.3 GB/s | 1.4 GB/s | 1.7 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 24 (2 KB) / 16 / 5 (2 KB) / 2 |
| 1 KiB | 128 | 1.9 GB/s | 1.8 GB/s | 1.9 GB/s | 1.9 GB/s | 1.8 GB/s | 1.9 GB/s | 1.1 GB/s | 1.3 GB/s | 1.5 GB/s | 1.8 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 24 (2 KB) / 16 / 5 (2 KB) / 2 |
| 1 KiB | 512 | 1.9 GB/s | 1.9 GB/s | 1.9 GB/s | 1.9 GB/s | 1.8 GB/s | 1.9 GB/s | 1.1 GB/s | 1.4 GB/s | 1.6 GB/s | 1.9 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 24 (2 KB) / 16 / 5 (2 KB) / 2 |
| 1 KiB | 1024 | 1.9 GB/s | 1.9 GB/s | 1.9 GB/s | 1.9 GB/s | 1.8 GB/s | 1.9 GB/s | 1.1 GB/s | 1.3 GB/s | 1.6 GB/s | 1.9 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 24 (2 KB) / 16 / 5 (2 KB) / 2 |
| 1 KiB | 2048 | 1.9 GB/s | 1.9 GB/s | 1.9 GB/s | 1.9 GB/s | 1.8 GB/s | 1.9 GB/s | 1.1 GB/s | 1.3 GB/s | 1.5 GB/s | 1.8 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 24 (2 KB) / 16 / 5 (2 KB) / 2 |
| 16 KiB | 1 | 3.1 GB/s | 3.1 GB/s | 3.1 GB/s | 3.0 GB/s | 3.0 GB/s | 3.0 GB/s | 1.0 GB/s | 1.7 GB/s | 1.5 GB/s | 1.4 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 61 (40 KB) / 16 / 16 (38 KB) / 2 |
| 16 KiB | 32 | 18.9 GB/s | 18.9 GB/s | 19.1 GB/s | 18.5 GB/s | 18.7 GB/s | 18.1 GB/s | 4.1 GB/s | 10.6 GB/s | 5.2 GB/s | 8.9 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 61 (39 KB) / 16 / 16 (37 KB) / 2 |
| 16 KiB | 128 | 19.9 GB/s | 19.8 GB/s | 19.9 GB/s | 19.6 GB/s | 19.5 GB/s | 19.6 GB/s | 5.0 GB/s | 11.2 GB/s | 6.4 GB/s | 9.3 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 61 (38 KB) / 16 / 16 (37 KB) / 2 |
| 16 KiB | 512 | 20.1 GB/s | 20.2 GB/s | 20.2 GB/s | 19.8 GB/s | 19.7 GB/s | 19.8 GB/s | 5.6 GB/s | 11.1 GB/s | 7.1 GB/s | 9.5 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 61 (38 KB) / 16 / 16 (37 KB) / 2 |
| 16 KiB | 1024 | 19.6 GB/s | 19.4 GB/s | 19.4 GB/s | 19.3 GB/s | 18.9 GB/s | 19.1 GB/s | 4.9 GB/s | 10.0 GB/s | 6.2 GB/s | 9.3 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 61 (38 KB) / 16 / 16 (37 KB) / 2 |
| 16 KiB | 2048 | 13.6 GB/s | 13.3 GB/s | 13.2 GB/s | 13.7 GB/s | 13.4 GB/s | 13.5 GB/s | 3.8 GB/s | 6.9 GB/s | 4.7 GB/s | 7.4 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 61 (38 KB) / 16 / 16 (37 KB) / 2 |
| 256 KiB | 1 | 7.3 GB/s | 6.1 GB/s | 7.3 GB/s | 3.6 GB/s | 6.4 GB/s | 3.6 GB/s | 2.6 GB/s | 4.1 GB/s | 2.8 GB/s | 1.9 GB/s | 0 / 0 / 0 / 5 (603 KB) / 12 / 5 (603 KB) / 97 (722 KB) / 72 (3 KB) / 24 (718 KB) / 2 |
| 256 KiB | 32 | 39.8 GB/s | 35.5 GB/s | 39.6 GB/s | 13.7 GB/s | 36.6 GB/s | 13.6 GB/s | 12.5 GB/s | 26.1 GB/s | 13.0 GB/s | 13.4 GB/s | 0 / 0 / 0 / 5 (535 KB) / 12 / 5 (535 KB) / 96 (630 KB) / 72 (2 KB) / 23 (624 KB) / 2 |
| 256 KiB | 128 | 38.9 GB/s | 34.6 GB/s | 38.8 GB/s | 10.4 GB/s | 36.6 GB/s | 10.4 GB/s | 10.0 GB/s | 25.1 GB/s | 9.8 GB/s | 13.0 GB/s | 0 / 0 / 0 / 5 (533 KB) / 12 / 5 (533 KB) / 96 (624 KB) / 72 (3 KB) / 23 (621 KB) / 2 |
| 256 KiB | 512 | 11.7 GB/s | 11.1 GB/s | 11.6 GB/s | 5.9 GB/s | 11.2 GB/s | 6.0 GB/s | 5.4 GB/s | 10.1 GB/s | 5.5 GB/s | 8.2 GB/s | 0 / 0 / 0 / 5 (535 KB) / 12 / 5 (535 KB) / 96 (625 KB) / 72 (2 KB) / 23 (623 KB) / 2 |
| 256 KiB | 1024 | 8.5 GB/s | 8.4 GB/s | 8.5 GB/s | 5.1 GB/s | 8.5 GB/s | 5.2 GB/s | 4.9 GB/s | 7.8 GB/s | 4.9 GB/s | 6.8 GB/s | 0 / 0 / 0 / 5 (540 KB) / 12 / 5 (540 KB) / 96 (631 KB) / 72 (2 KB) / 23 (627 KB) / 2 |
| 256 KiB | 2048 | 8.3 GB/s | 8.3 GB/s | 8.3 GB/s | 5.0 GB/s | 8.3 GB/s | 5.0 GB/s | 4.8 GB/s | 7.7 GB/s | 4.8 GB/s | 6.5 GB/s | 0 / 0 / 0 / 5 (551 KB) / 12 / 5 (554 KB) / 96 (642 KB) / 72 (2 KB) / 23 (639 KB) / 2 |
| 2 MiB | 1 | 9.6 GB/s | 6.2 GB/s | 9.4 GB/s | 4.4 GB/s | 7.0 GB/s | 4.3 GB/s | 4.2 GB/s | 4.3 GB/s | 4.0 GB/s | 1.8 GB/s | 3 / 3 (7 KB) / 3 (1 KB) / 12 (5045 KB) / 57 (8 KB) / 12 (5035 KB) / 128 (5698 KB) / 523 (42 KB) / 35 (5686 KB) / 5 (19 KB) |
| 2 MiB | 32 | 14.5 GB/s | 12.4 GB/s | 14.5 GB/s | 4.9 GB/s | 12.3 GB/s | 5.0 GB/s | 5.2 GB/s | 11.4 GB/s | 5.1 GB/s | 8.7 GB/s | 3 / 3 (2 KB) / 3 (1 KB) / 9 (4365 KB) / 57 (3 KB) / 9 (4334 KB) / 126 (4846 KB) / 523 (21 KB) / 33 (4848 KB) / 5 (2 KB) |
| 2 MiB | 128 | 9.2 GB/s | 7.3 GB/s | 9.3 GB/s | 4.2 GB/s | 8.0 GB/s | 4.8 GB/s | 4.8 GB/s | 7.2 GB/s | 4.5 GB/s | 6.9 GB/s | 3 / 3 (1 KB) / 3 (1 KB) / 8 (4248 KB) / 57 (3 KB) / 8 (4268 KB) / 125 (4762 KB) / 523 (19 KB) / 32 (4743 KB) / 5 |
| 6 MiB | 1 | 9.7 GB/s | 6.5 GB/s | 9.7 GB/s | 4.5 GB/s | 7.6 GB/s | 4.4 GB/s | 4.1 GB/s | 4.4 GB/s | 4.0 GB/s | 1.9 GB/s | 3 (18 KB) / 3 (40 KB) / 3 (13 KB) / 15 (19218 KB) / 153 (25 KB) / 15 (19232 KB) / 144 (19273 KB) / 1547 (115 KB) / 39 (19267 KB) / 5 (127 KB) |
| 6 MiB | 32 | 5.9 GB/s | 8.3 GB/s | 5.9 GB/s | 3.5 GB/s | 8.1 GB/s | 3.5 GB/s | 3.9 GB/s | 8.3 GB/s | 4.0 GB/s | 6.9 GB/s | 3 (56 KB) / 3 (2 KB) / 3 (87 KB) / 10 (15026 KB) / 153 (20 KB) / 10 (15208 KB) / 141 (15492 KB) / 1547 (96 KB) / 36 (15387 KB) / 5 (8 KB) |
| 6 MiB | 128 | 4.8 GB/s | 6.4 GB/s | 4.8 GB/s | 3.4 GB/s | 6.3 GB/s | 3.4 GB/s | 3.6 GB/s | 6.3 GB/s | 3.6 GB/s | 5.9 GB/s | 3 (226 KB) / 3 (8 KB) / 3 (314 KB) / 10 (15373 KB) / 153 (12 KB) / 10 (15221 KB) / 141 (15527 KB) / 1547 (57 KB) / 36 (15533 KB) / 5 |

## Compressed with context takeover

| Size | Conns | ews | ews-shared | ews-stream | ews-events | gws | gws-stream | gws-events | coder | coder-stream | allocs/op ews / ews-shared / ews-stream / ews-events / gws / gws-stream / gws-events / coder / coder-stream |
|---|---|---|---|---|---|---|---|---|---|---|---|
| 64 B | 1 | 10 MB/s | 8 MB/s | 10 MB/s | 10 MB/s | 8 MB/s | 8 MB/s | 8 MB/s | 8 MB/s | 7 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) |
| 64 B | 32 | 68 MB/s | 55 MB/s | 67 MB/s | 69 MB/s | 50 MB/s | 50 MB/s | 50 MB/s | 56 MB/s | 48 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 13 / 32 (1 KB) |
| 64 B | 128 | 69 MB/s | 56 MB/s | 68 MB/s | 69 MB/s | 52 MB/s | 52 MB/s | 51 MB/s | 56 MB/s | 48 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 13 / 32 (1 KB) |
| 64 B | 512 | 69 MB/s | 56 MB/s | 69 MB/s | 69 MB/s | 53 MB/s | 52 MB/s | 52 MB/s | 56 MB/s | 48 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) |
| 64 B | 1024 | 63 MB/s | 50 MB/s | 63 MB/s | 63 MB/s | 45 MB/s | 46 MB/s | 45 MB/s | 50 MB/s | 42 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) |
| 64 B | 2048 | 55 MB/s | 46 MB/s | 54 MB/s | 54 MB/s | 45 MB/s | 45 MB/s | 45 MB/s | 43 MB/s | 39 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) |
| 1 KiB | 1 | 158 MB/s | 126 MB/s | 155 MB/s | 158 MB/s | 122 MB/s | 118 MB/s | 122 MB/s | 117 MB/s | 121 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 16 (2 KB) / 20 |
| 1 KiB | 32 | 1.0 GB/s | 851 MB/s | 1.0 GB/s | 1.0 GB/s | 774 MB/s | 777 MB/s | 772 MB/s | 800 MB/s | 815 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 16 (2 KB) / 20 |
| 1 KiB | 128 | 1.0 GB/s | 859 MB/s | 1.0 GB/s | 1.0 GB/s | 791 MB/s | 795 MB/s | 784 MB/s | 784 MB/s | 813 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 16 (2 KB) / 20 |
| 1 KiB | 512 | 976 MB/s | 776 MB/s | 970 MB/s | 968 MB/s | 736 MB/s | 749 MB/s | 743 MB/s | 740 MB/s | 762 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 16 (2 KB) / 20 |
| 1 KiB | 1024 | 738 MB/s | 611 MB/s | 724 MB/s | 726 MB/s | 539 MB/s | 545 MB/s | 539 MB/s | 554 MB/s | 577 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 16 (2 KB) / 20 |
| 1 KiB | 2048 | 540 MB/s | 474 MB/s | 538 MB/s | 541 MB/s | 389 MB/s | 386 MB/s | 388 MB/s | 406 MB/s | 415 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 16 (2 KB) / 20 (1 KB) |
| 16 KiB | 1 | 1.3 GB/s | 1.2 GB/s | 1.3 GB/s | 1.3 GB/s | 1.1 GB/s | 1.1 GB/s | 1.2 GB/s | 779 MB/s | 1.1 GB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 25 (41 KB) / 20 |
| 16 KiB | 32 | 9.0 GB/s | 8.0 GB/s | 8.8 GB/s | 9.0 GB/s | 7.8 GB/s | 7.8 GB/s | 7.8 GB/s | 5.8 GB/s | 7.7 GB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 25 (37 KB) / 20 |
| 16 KiB | 128 | 8.3 GB/s | 8.1 GB/s | 8.2 GB/s | 8.1 GB/s | 7.8 GB/s | 7.7 GB/s | 7.8 GB/s | 4.7 GB/s | 7.2 GB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 25 (37 KB) / 20 |
| 16 KiB | 512 | 3.7 GB/s | 4.5 GB/s | 3.6 GB/s | 3.7 GB/s | 5.2 GB/s | 5.2 GB/s | 5.2 GB/s | 3.1 GB/s | 4.0 GB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 25 (37 KB) / 20 |
| 16 KiB | 1024 | 2.8 GB/s | 3.3 GB/s | 2.7 GB/s | 2.7 GB/s | 3.6 GB/s | 3.6 GB/s | 3.6 GB/s | 2.4 GB/s | 2.9 GB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 25 (37 KB) / 20 |
| 16 KiB | 2048 | 2.4 GB/s | 2.8 GB/s | 2.4 GB/s | 2.4 GB/s | 2.9 GB/s | 2.9 GB/s | 2.9 GB/s | 1.9 GB/s | 2.4 GB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 25 (37 KB) / 20 |
| 256 KiB | 1 | 2.9 GB/s | 2.8 GB/s | 2.4 GB/s | 2.9 GB/s | 1.9 GB/s | 1.9 GB/s | 1.9 GB/s | 1.6 GB/s | 2.4 GB/s | 0 / 0 / 0 / 0 / 18 (1374 KB) / 22 (1140 KB) / 18 (1376 KB) / 40 (831 KB) / 56 (2 KB) |
| 256 KiB | 32 | 21.8 GB/s | 21.8 GB/s | 18.4 GB/s | 21.8 GB/s | 7.2 GB/s | 9.1 GB/s | 7.2 GB/s | 11.5 GB/s | 19.0 GB/s | 0 / 0 / 0 / 0 / 17 (1312 KB) / 21 (1077 KB) / 17 (1312 KB) / 32 (633 KB) / 56 (2 KB) |
| 256 KiB | 128 | 20.4 GB/s | 21.8 GB/s | 18.2 GB/s | 20.2 GB/s | 5.3 GB/s | 5.6 GB/s | 5.3 GB/s | 7.3 GB/s | 17.6 GB/s | 0 / 0 / 0 / 0 / 16 (1304 KB) / 20 (1069 KB) / 16 (1305 KB) / 32 (623 KB) / 56 (2 KB) |
| 256 KiB | 512 | 9.9 GB/s | 16.5 GB/s | 12.4 GB/s | 9.9 GB/s | 4.5 GB/s | 4.5 GB/s | 4.5 GB/s | 5.3 GB/s | 9.6 GB/s | 0 / 0 / 0 / 0 / 16 (1306 KB) / 20 (1071 KB) / 16 (1306 KB) / 32 (627 KB) / 56 (2 KB) |
| 256 KiB | 1024 | 8.8 GB/s | 13.9 GB/s | 10.9 GB/s | 8.7 GB/s | 4.3 GB/s | 4.3 GB/s | 4.3 GB/s | 5.0 GB/s | 8.5 GB/s | 0 / 0 / 0 / 0 / 17 (1319 KB) / 20 (1097 KB) / 16 (1318 KB) / 32 (640 KB) / 56 (2 KB) |
| 256 KiB | 2048 | 8.4 GB/s | 12.9 GB/s | 10.1 GB/s | 8.4 GB/s | 4.2 GB/s | 4.3 GB/s | 4.2 GB/s | 4.8 GB/s | 8.2 GB/s | 0 / 0 / 0 / 0 / 17 (1348 KB) / 21 (1115 KB) / 17 (1349 KB) / 33 (669 KB) / 56 (2 KB) |
| 2 MiB | 1 | 2.6 GB/s | 2.5 GB/s | 2.6 GB/s | 2.6 GB/s | 1.8 GB/s | 1.8 GB/s | 1.7 GB/s | 1.9 GB/s | 2.6 GB/s | 3 (7 KB) / 3 (4 KB) / 3 (6 KB) / 3 / 34 (12494 KB) / 39 (10084 KB) / 35 (12561 KB) / 68 (7628 KB) / 243 (21 KB) |
| 2 MiB | 32 | 10.5 GB/s | 9.3 GB/s | 20.7 GB/s | 10.3 GB/s | 3.9 GB/s | 4.4 GB/s | 3.9 GB/s | 6.9 GB/s | 18.9 GB/s | 3 (2 KB) / 3 (5 KB) / 3 (2 KB) / 3 (2 KB) / 28 (11646 KB) / 35 (9692 KB) / 28 (11606 KB) / 50 (5370 KB) / 243 (14 KB) |
| 2 MiB | 128 | 10.0 GB/s | 9.2 GB/s | 20.4 GB/s | 10.0 GB/s | 4.1 GB/s | 4.5 GB/s | 4.1 GB/s | 7.0 GB/s | 17.5 GB/s | 3 (2 KB) / 3 (4 KB) / 3 (1 KB) / 3 (2 KB) / 26 (11086 KB) / 31 (9001 KB) / 26 (10996 KB) / 47 (4950 KB) / 243 (12 KB) |
| 6 MiB | 1 | 3.3 GB/s | 3.0 GB/s | 2.6 GB/s | 3.3 GB/s | 2.0 GB/s | 2.0 GB/s | 2.0 GB/s | 2.1 GB/s | 3.0 GB/s | 3 (13 KB) / 3 (58 KB) / 3 (67 KB) / 3 (13 KB) / 41 (31288 KB) / 52 (24003 KB) / 41 (30996 KB) / 87 (19968 KB) / 639 (97 KB) |
| 6 MiB | 32 | 26.0 GB/s | 21.0 GB/s | 20.6 GB/s | 25.9 GB/s | 5.0 GB/s | 5.6 GB/s | 5.0 GB/s | 6.8 GB/s | 23.2 GB/s | 3 (7 KB) / 3 (20 KB) / 3 (9 KB) / 3 (8 KB) / 29 (25167 KB) / 39 (19973 KB) / 29 (25463 KB) / 70 (16991 KB) / 639 (39 KB) |
| 6 MiB | 128 | 26.1 GB/s | 21.1 GB/s | 20.6 GB/s | 25.9 GB/s | 5.1 GB/s | 5.9 GB/s | 5.2 GB/s | 7.3 GB/s | 23.2 GB/s | 3 (3 KB) / 3 (8 KB) / 3 (6 KB) / 3 (1 KB) / 28 (24753 KB) / 34 (18625 KB) / 27 (24589 KB) / 64 (15816 KB) / 639 (23 KB) |

## Compressed without context takeover

| Size | Conns | ews | ews-stream | ews-events | gws | gws-stream | gws-events | coder | coder-stream | gorilla | gorilla-stream | allocs/op ews / ews-stream / ews-events / gws / gws-stream / gws-events / coder / coder-stream / gorilla / gorilla-stream |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 64 B | 1 | 12 MB/s | 12 MB/s | 12 MB/s | 12 MB/s | 11 MB/s | 12 MB/s | 9 MB/s | 8 MB/s | 11 MB/s | 11 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (2 KB) / 9 (1 KB) / 8 |
| 64 B | 32 | 79 MB/s | 78 MB/s | 78 MB/s | 79 MB/s | 77 MB/s | 78 MB/s | 64 MB/s | 53 MB/s | 73 MB/s | 75 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) / 9 / 8 |
| 64 B | 128 | 80 MB/s | 78 MB/s | 80 MB/s | 80 MB/s | 77 MB/s | 78 MB/s | 63 MB/s | 53 MB/s | 73 MB/s | 75 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) / 9 / 8 |
| 64 B | 512 | 80 MB/s | 79 MB/s | 79 MB/s | 79 MB/s | 77 MB/s | 79 MB/s | 63 MB/s | 53 MB/s | 73 MB/s | 75 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) / 9 / 8 |
| 64 B | 1024 | 80 MB/s | 79 MB/s | 79 MB/s | 79 MB/s | 77 MB/s | 79 MB/s | 62 MB/s | 52 MB/s | 73 MB/s | 75 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) / 9 / 8 |
| 64 B | 2048 | 79 MB/s | 79 MB/s | 79 MB/s | 79 MB/s | 76 MB/s | 78 MB/s | 60 MB/s | 51 MB/s | 71 MB/s | 75 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) / 9 / 8 |
| 1 KiB | 1 | 132 MB/s | 129 MB/s | 131 MB/s | 132 MB/s | 129 MB/s | 131 MB/s | 103 MB/s | 103 MB/s | 116 MB/s | 124 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 16 (4 KB) / 20 (1 KB) / 12 (4 KB) / 8 |
| 1 KiB | 32 | 933 MB/s | 923 MB/s | 928 MB/s | 929 MB/s | 913 MB/s | 927 MB/s | 727 MB/s | 735 MB/s | 828 MB/s | 883 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 16 (3 KB) / 20 / 12 (2 KB) / 8 |
| 1 KiB | 128 | 929 MB/s | 916 MB/s | 929 MB/s | 916 MB/s | 908 MB/s | 914 MB/s | 724 MB/s | 733 MB/s | 821 MB/s | 882 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 16 (3 KB) / 20 / 12 (2 KB) / 8 |
| 1 KiB | 512 | 930 MB/s | 914 MB/s | 923 MB/s | 915 MB/s | 908 MB/s | 915 MB/s | 715 MB/s | 732 MB/s | 819 MB/s | 878 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 16 (3 KB) / 20 / 12 (2 KB) / 8 |
| 1 KiB | 1024 | 929 MB/s | 915 MB/s | 928 MB/s | 915 MB/s | 909 MB/s | 914 MB/s | 711 MB/s | 726 MB/s | 815 MB/s | 880 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 16 (2 KB) / 20 / 12 (2 KB) / 8 |
| 1 KiB | 2048 | 925 MB/s | 911 MB/s | 924 MB/s | 909 MB/s | 906 MB/s | 908 MB/s | 686 MB/s | 717 MB/s | 794 MB/s | 873 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 16 (2 KB) / 20 (1 KB) / 12 (2 KB) / 8 |
| 16 KiB | 1 | 1.1 GB/s | 1.0 GB/s | 1.1 GB/s | 1.1 GB/s | 1.0 GB/s | 1.0 GB/s | 695 MB/s | 906 MB/s | 749 MB/s | 1.0 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 26 (70 KB) / 20 (1 KB) / 22 (69 KB) / 8 |
| 16 KiB | 32 | 7.8 GB/s | 7.6 GB/s | 7.9 GB/s | 7.7 GB/s | 7.7 GB/s | 7.7 GB/s | 4.5 GB/s | 6.7 GB/s | 4.9 GB/s | 7.5 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 25 (44 KB) / 20 / 21 (43 KB) / 8 |
| 16 KiB | 128 | 7.8 GB/s | 7.6 GB/s | 7.8 GB/s | 7.7 GB/s | 7.6 GB/s | 7.7 GB/s | 4.6 GB/s | 6.7 GB/s | 4.9 GB/s | 7.4 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 25 (43 KB) / 20 / 21 (42 KB) / 8 |
| 16 KiB | 512 | 7.8 GB/s | 7.6 GB/s | 7.8 GB/s | 7.7 GB/s | 7.6 GB/s | 7.6 GB/s | 4.5 GB/s | 6.6 GB/s | 5.0 GB/s | 7.4 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 25 (42 KB) / 20 / 21 (41 KB) / 8 |
| 16 KiB | 1024 | 7.8 GB/s | 7.6 GB/s | 7.8 GB/s | 7.6 GB/s | 7.6 GB/s | 7.6 GB/s | 4.4 GB/s | 6.7 GB/s | 4.8 GB/s | 7.4 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 25 (41 KB) / 20 (1 KB) / 21 (40 KB) / 8 |
| 16 KiB | 2048 | 7.8 GB/s | 7.6 GB/s | 7.8 GB/s | 7.6 GB/s | 7.6 GB/s | 7.6 GB/s | 4.0 GB/s | 6.4 GB/s | 4.4 GB/s | 7.2 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 25 (40 KB) / 20 / 21 (40 KB) / 8 |
| 256 KiB | 1 | 3.0 GB/s | 2.5 GB/s | 3.0 GB/s | 1.9 GB/s | 1.9 GB/s | 1.9 GB/s | 1.5 GB/s | 2.5 GB/s | 1.5 GB/s | 2.8 GB/s | 0 / 0 / 0 / 20 (1460 KB) / 24 (1208 KB) / 20 (1456 KB) / 48 (1224 KB) / 56 (4 KB) / 43 (1210 KB) / 8 |
| 256 KiB | 32 | 23.3 GB/s | 19.4 GB/s | 23.2 GB/s | 8.1 GB/s | 8.9 GB/s | 8.0 GB/s | 9.9 GB/s | 20.0 GB/s | 10.1 GB/s | 21.3 GB/s | 0 / 0 / 0 / 18 (1360 KB) / 22 (1130 KB) / 18 (1362 KB) / 36 (779 KB) / 56 (2 KB) / 32 (775 KB) / 8 |
| 256 KiB | 128 | 23.4 GB/s | 19.4 GB/s | 23.4 GB/s | 7.9 GB/s | 7.8 GB/s | 7.8 GB/s | 10.8 GB/s | 20.0 GB/s | 10.9 GB/s | 21.4 GB/s | 0 / 0 / 0 / 18 (1361 KB) / 22 (1150 KB) / 18 (1365 KB) / 35 (715 KB) / 56 (3 KB) / 31 (722 KB) / 8 |
| 256 KiB | 512 | 23.5 GB/s | 19.6 GB/s | 23.5 GB/s | 6.5 GB/s | 5.4 GB/s | 6.5 GB/s | 10.2 GB/s | 20.2 GB/s | 10.5 GB/s | 21.5 GB/s | 0 / 0 / 0 / 17 (1334 KB) / 21 (1124 KB) / 18 (1348 KB) / 33 (676 KB) / 56 (2 KB) / 30 (684 KB) / 8 |
| 256 KiB | 1024 | 23.5 GB/s | 19.6 GB/s | 23.0 GB/s | 5.7 GB/s | 5.3 GB/s | 5.7 GB/s | 9.2 GB/s | 20.1 GB/s | 9.7 GB/s | 21.4 GB/s | 0 / 0 / 0 / 17 (1333 KB) / 21 (1131 KB) / 17 (1336 KB) / 34 (682 KB) / 56 (2 KB) / 29 (673 KB) / 8 |
| 256 KiB | 2048 | 23.5 GB/s | 19.4 GB/s | 23.2 GB/s | 5.3 GB/s | 4.8 GB/s | 5.2 GB/s | 8.1 GB/s | 19.7 GB/s | 8.5 GB/s | 21.1 GB/s | 0 / 0 / 0 / 18 (1351 KB) / 24 (1244 KB) / 18 (1356 KB) / 34 (689 KB) / 56 (2 KB) / 29 (688 KB) / 8 |
| 2 MiB | 1 | 2.6 GB/s | 2.6 GB/s | 2.6 GB/s | 1.8 GB/s | 1.8 GB/s | 1.8 GB/s | 1.8 GB/s | 2.7 GB/s | 1.8 GB/s | 2.9 GB/s | 3 (9 KB) / 3 (4 KB) / 3 (10 KB) / 42 (12717 KB) / 46 (10368 KB) / 42 (12756 KB) / 92 (9081 KB) / 243 (20 KB) / 78 (8755 KB) / 11 (3 KB) |
| 2 MiB | 32 | 10.8 GB/s | 20.6 GB/s | 10.6 GB/s | 4.3 GB/s | 4.8 GB/s | 4.3 GB/s | 7.3 GB/s | 19.4 GB/s | 7.3 GB/s | 19.9 GB/s | 3 (7 KB) / 3 (2 KB) / 3 (3 KB) / 32 (11701 KB) / 42 (10012 KB) / 33 (11740 KB) / 61 (6203 KB) / 243 (12 KB) / 53 (6310 KB) / 11 (5 KB) |
| 2 MiB | 128 | 11.2 GB/s | 21.0 GB/s | 11.1 GB/s | 4.4 GB/s | 4.9 GB/s | 4.4 GB/s | 7.3 GB/s | 19.5 GB/s | 7.3 GB/s | 20.2 GB/s | 3 (2 KB) / 3 / 3 (7 KB) / 29 (11247 KB) / 34 (9123 KB) / 29 (11242 KB) / 51 (5249 KB) / 243 (13 KB) / 44 (5289 KB) / 11 (2 KB) |
| 6 MiB | 1 | 3.3 GB/s | 2.7 GB/s | 3.3 GB/s | 2.1 GB/s | 2.1 GB/s | 2.1 GB/s | 2.1 GB/s | 3.1 GB/s | 2.2 GB/s | 3.2 GB/s | 3 (29 KB) / 3 (55 KB) / 3 (15 KB) / 56 (29280 KB) / 65 (22408 KB) / 54 (28608 KB) / 114 (21350 KB) / 639 (42 KB) / 95 (22354 KB) / 11 (3 KB) |
| 6 MiB | 32 | 26.4 GB/s | 20.8 GB/s | 26.0 GB/s | 5.6 GB/s | 6.5 GB/s | 5.6 GB/s | 6.8 GB/s | 24.0 GB/s | 6.9 GB/s | 25.3 GB/s | 3 (3 KB) / 3 (10 KB) / 3 (12 KB) / 34 (25037 KB) / 45 (19368 KB) / 34 (24764 KB) / 83 (17795 KB) / 639 (37 KB) / 63 (18023 KB) / 11 (12 KB) |
| 6 MiB | 128 | 26.3 GB/s | 21.0 GB/s | 26.4 GB/s | 5.8 GB/s | 6.8 GB/s | 5.8 GB/s | 7.2 GB/s | 24.1 GB/s | 7.3 GB/s | 25.5 GB/s | 3 (4 KB) / 3 (1 KB) / 3 (1 KB) / 30 (24293 KB) / 37 (18257 KB) / 31 (24503 KB) / 69 (16278 KB) / 639 (31 KB) / 49 (16287 KB) / 11 (2 KB) |

## Reading the numbers

- Small messages are bound by loopback round trips, so all servers tie uncompressed. Compressed with takeover, ews leads because its deflate path allocates nothing and reuses pooled or per-connection helpers.
- Without takeover ews, gws and the streaming paths tie from 64 bytes through 16 KiB; coder and gorilla's simple APIs trail on allocations. At 256 KiB ews leads the fastest streaming paths and is several times faster than the simple APIs. Comparing the compressed tables shows the cost of takeover: a 32 KB dictionary is primed per message and history is copied on both ends. Takeover buys compression ratio rather than raw speed on traffic that already repeats within each message, and its per-connection history becomes costly at high concurrency.
- 16 KiB frames exceed the 4 KiB read buffer. ews reads the remainder straight into the message buffer, so both libraries do two reads and one copy, and they tie.
- Large messages favor ews and the streaming variants. gws's and coder's simple read APIs allocate a buffer above their pool thresholds on every such message.
- With hundreds of connections and 256 KiB messages every library is bound by memory bandwidth, with a quarter-megabyte buffer per connection in flight on each side.
- coder's documented `Read` assembles messages through `io.ReadAll`, which dominates its large-message cells; piping `Reader` into `Writer` is several times faster there and is the fairer comparison for large messages, though slightly slower on small ones.

