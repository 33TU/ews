# Echo benchmark results

Run at ews commit `fdfc9a5` with `go test -run '^$' -bench Echo -benchtime 1s`; tables and charts generated from the saved output by `go run ../cmd/results` on 2026-12-16.

![echo-sizes-compressed-simd](echo-sizes-compressed-simd.svg)

![echo-sizes-nocontext-simd](echo-sizes-nocontext-simd.svg)

![echo-sizes-simd](echo-sizes-simd.svg)

![echo-plain-simd](echo-plain-simd.svg)

![echo-compressed-simd](echo-compressed-simd.svg)

![echo-nocontext-simd](echo-nocontext-simd.svg)

## Setup

- CPU: AMD Ryzen 9 9950X3D 16-Core Processor
- Kernel: 7.3.8-1-cachyos
- Go: go1.27.5-X:simd, `GOEXPERIMENT=simd`: SIMD masking and, on amd64, SIMD UTF-8 validation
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
| 64 B | 1 | 19 MB/s | 20 MB/s | 20 MB/s | 20 MB/s | 19 MB/s | 19 MB/s | 14 MB/s | 13 MB/s | 19 MB/s | 19 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 / 16 / 2 / 2 |
| 64 B | 32 | 110 MB/s | 111 MB/s | 110 MB/s | 111 MB/s | 108 MB/s | 110 MB/s | 84 MB/s | 84 MB/s | 107 MB/s | 108 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 / 16 / 2 / 2 |
| 64 B | 128 | 121 MB/s | 122 MB/s | 122 MB/s | 122 MB/s | 119 MB/s | 120 MB/s | 89 MB/s | 87 MB/s | 114 MB/s | 120 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 / 16 / 2 / 2 |
| 64 B | 512 | 124 MB/s | 123 MB/s | 123 MB/s | 124 MB/s | 120 MB/s | 123 MB/s | 92 MB/s | 89 MB/s | 117 MB/s | 122 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 / 16 / 2 / 2 |
| 64 B | 1024 | 124 MB/s | 123 MB/s | 124 MB/s | 124 MB/s | 120 MB/s | 123 MB/s | 92 MB/s | 88 MB/s | 117 MB/s | 122 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 / 16 / 2 / 2 |
| 64 B | 2048 | 122 MB/s | 121 MB/s | 121 MB/s | 122 MB/s | 118 MB/s | 121 MB/s | 89 MB/s | 86 MB/s | 116 MB/s | 119 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 / 16 / 2 / 2 |
| 1 KiB | 1 | 303 MB/s | 299 MB/s | 297 MB/s | 299 MB/s | 289 MB/s | 293 MB/s | 182 MB/s | 204 MB/s | 257 MB/s | 293 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 24 (2 KB) / 16 / 5 (2 KB) / 2 |
| 1 KiB | 32 | 1.7 GB/s | 1.7 GB/s | 1.7 GB/s | 1.7 GB/s | 1.7 GB/s | 1.7 GB/s | 1.0 GB/s | 1.3 GB/s | 1.4 GB/s | 1.7 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 24 (2 KB) / 16 / 5 (2 KB) / 2 |
| 1 KiB | 128 | 1.9 GB/s | 1.8 GB/s | 1.9 GB/s | 1.8 GB/s | 1.8 GB/s | 1.9 GB/s | 1.1 GB/s | 1.3 GB/s | 1.5 GB/s | 1.8 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 24 (2 KB) / 16 / 5 (2 KB) / 2 |
| 1 KiB | 512 | 1.9 GB/s | 1.9 GB/s | 1.9 GB/s | 1.9 GB/s | 1.8 GB/s | 1.9 GB/s | 1.1 GB/s | 1.4 GB/s | 1.6 GB/s | 1.9 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 24 (2 KB) / 16 / 5 (2 KB) / 2 |
| 1 KiB | 1024 | 1.9 GB/s | 1.9 GB/s | 1.9 GB/s | 1.9 GB/s | 1.8 GB/s | 1.9 GB/s | 1.1 GB/s | 1.3 GB/s | 1.6 GB/s | 1.9 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 24 (2 KB) / 16 / 5 (2 KB) / 2 |
| 1 KiB | 2048 | 1.9 GB/s | 1.9 GB/s | 1.9 GB/s | 1.9 GB/s | 1.8 GB/s | 1.9 GB/s | 1.1 GB/s | 1.3 GB/s | 1.5 GB/s | 1.8 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 24 (2 KB) / 16 / 5 (2 KB) / 2 |
| 16 KiB | 1 | 3.1 GB/s | 3.1 GB/s | 3.1 GB/s | 3.1 GB/s | 3.0 GB/s | 3.0 GB/s | 1.0 GB/s | 1.7 GB/s | 1.5 GB/s | 1.4 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 61 (40 KB) / 16 / 16 (38 KB) / 2 |
| 16 KiB | 32 | 19.0 GB/s | 19.2 GB/s | 19.0 GB/s | 18.8 GB/s | 18.8 GB/s | 18.4 GB/s | 4.1 GB/s | 10.6 GB/s | 5.2 GB/s | 8.9 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 61 (39 KB) / 16 / 16 (37 KB) / 2 |
| 16 KiB | 128 | 20.0 GB/s | 20.1 GB/s | 20.0 GB/s | 19.9 GB/s | 19.6 GB/s | 19.7 GB/s | 5.0 GB/s | 11.2 GB/s | 6.4 GB/s | 9.3 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 61 (38 KB) / 16 / 16 (37 KB) / 2 |
| 16 KiB | 512 | 20.3 GB/s | 20.4 GB/s | 20.4 GB/s | 20.0 GB/s | 19.9 GB/s | 20.0 GB/s | 5.5 GB/s | 11.2 GB/s | 7.2 GB/s | 9.5 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 61 (38 KB) / 16 / 16 (37 KB) / 2 |
| 16 KiB | 1024 | 19.7 GB/s | 19.6 GB/s | 19.4 GB/s | 19.4 GB/s | 19.2 GB/s | 19.2 GB/s | 5.0 GB/s | 10.1 GB/s | 6.3 GB/s | 9.2 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 61 (38 KB) / 16 / 16 (37 KB) / 2 |
| 16 KiB | 2048 | 13.6 GB/s | 13.5 GB/s | 13.4 GB/s | 13.8 GB/s | 13.4 GB/s | 13.6 GB/s | 3.8 GB/s | 7.0 GB/s | 4.7 GB/s | 7.5 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 61 (38 KB) / 16 / 16 (37 KB) / 2 |
| 256 KiB | 1 | 7.6 GB/s | 6.3 GB/s | 7.6 GB/s | 3.6 GB/s | 6.5 GB/s | 3.6 GB/s | 2.6 GB/s | 4.1 GB/s | 2.7 GB/s | 1.8 GB/s | 0 / 0 / 0 / 5 (605 KB) / 12 / 5 (605 KB) / 97 (727 KB) / 72 (3 KB) / 24 (725 KB) / 2 |
| 256 KiB | 32 | 40.5 GB/s | 35.8 GB/s | 40.4 GB/s | 13.4 GB/s | 37.1 GB/s | 13.5 GB/s | 12.4 GB/s | 26.2 GB/s | 12.9 GB/s | 13.4 GB/s | 0 / 0 / 0 / 5 (535 KB) / 12 / 5 (535 KB) / 96 (630 KB) / 72 (2 KB) / 23 (624 KB) / 2 |
| 256 KiB | 128 | 39.6 GB/s | 35.0 GB/s | 39.6 GB/s | 10.3 GB/s | 36.4 GB/s | 10.4 GB/s | 9.9 GB/s | 25.0 GB/s | 10.0 GB/s | 13.0 GB/s | 0 / 0 / 0 / 5 (532 KB) / 12 / 5 (533 KB) / 96 (623 KB) / 72 (3 KB) / 23 (620 KB) / 2 |
| 256 KiB | 512 | 11.4 GB/s | 10.5 GB/s | 11.4 GB/s | 6.3 GB/s | 11.3 GB/s | 6.9 GB/s | 5.4 GB/s | 10.1 GB/s | 5.4 GB/s | 8.2 GB/s | 0 / 0 / 0 / 5 (534 KB) / 12 / 5 (534 KB) / 96 (625 KB) / 72 (2 KB) / 23 (622 KB) / 2 |
| 256 KiB | 1024 | 8.5 GB/s | 8.4 GB/s | 8.5 GB/s | 5.1 GB/s | 8.5 GB/s | 5.1 GB/s | 4.9 GB/s | 7.8 GB/s | 4.9 GB/s | 6.8 GB/s | 0 / 0 / 0 / 5 (540 KB) / 12 / 5 (540 KB) / 96 (630 KB) / 72 (2 KB) / 23 (628 KB) / 2 |
| 256 KiB | 2048 | 8.3 GB/s | 8.2 GB/s | 8.2 GB/s | 5.0 GB/s | 8.3 GB/s | 5.0 GB/s | 4.8 GB/s | 7.6 GB/s | 4.8 GB/s | 6.4 GB/s | 0 / 0 / 0 / 5 (552 KB) / 12 / 5 (552 KB) / 96 (643 KB) / 72 (2 KB) / 23 (639 KB) / 2 |
| 2 MiB | 1 | 9.8 GB/s | 6.5 GB/s | 9.7 GB/s | 4.5 GB/s | 6.8 GB/s | 4.3 GB/s | 4.2 GB/s | 4.3 GB/s | 4.1 GB/s | 1.8 GB/s | 3 / 3 (10 KB) / 3 (1 KB) / 12 (5053 KB) / 57 (11 KB) / 12 (5022 KB) / 128 (5665 KB) / 523 (59 KB) / 35 (5761 KB) / 5 (15 KB) |
| 2 MiB | 32 | 14.6 GB/s | 12.2 GB/s | 14.5 GB/s | 4.9 GB/s | 12.4 GB/s | 4.8 GB/s | 5.1 GB/s | 11.6 GB/s | 5.2 GB/s | 8.6 GB/s | 3 (1 KB) / 3 (5 KB) / 3 (1 KB) / 9 (4340 KB) / 57 (4 KB) / 9 (4340 KB) / 126 (4860 KB) / 523 (21 KB) / 33 (4849 KB) / 5 (1 KB) |
| 2 MiB | 128 | 9.1 GB/s | 7.4 GB/s | 9.0 GB/s | 4.3 GB/s | 7.9 GB/s | 4.3 GB/s | 4.8 GB/s | 7.2 GB/s | 5.0 GB/s | 6.9 GB/s | 3 (1 KB) / 3 (2 KB) / 3 (1 KB) / 8 (4250 KB) / 57 (2 KB) / 8 (4250 KB) / 125 (4728 KB) / 523 (19 KB) / 32 (4725 KB) / 5 (1 KB) |
| 6 MiB | 1 | 9.8 GB/s | 6.6 GB/s | 9.9 GB/s | 4.6 GB/s | 7.6 GB/s | 4.5 GB/s | 4.1 GB/s | 4.5 GB/s | 4.0 GB/s | 1.8 GB/s | 3 (22 KB) / 3 (36 KB) / 3 (13 KB) / 16 (19395 KB) / 153 (42 KB) / 15 (19083 KB) / 144 (18996 KB) / 1547 (166 KB) / 39 (19168 KB) / 5 (138 KB) |
| 6 MiB | 32 | 5.9 GB/s | 8.2 GB/s | 5.9 GB/s | 3.7 GB/s | 8.2 GB/s | 3.6 GB/s | 3.9 GB/s | 8.4 GB/s | 4.0 GB/s | 7.0 GB/s | 3 (73 KB) / 3 (3 KB) / 3 (85 KB) / 10 (15196 KB) / 153 (19 KB) / 10 (15151 KB) / 141 (15572 KB) / 1547 (58 KB) / 36 (15377 KB) / 5 (8 KB) |
| 6 MiB | 128 | 4.9 GB/s | 6.4 GB/s | 4.9 GB/s | 3.4 GB/s | 6.4 GB/s | 3.3 GB/s | 3.6 GB/s | 6.4 GB/s | 3.6 GB/s | 5.9 GB/s | 3 (135 KB) / 3 (10 KB) / 3 (132 KB) / 10 (15365 KB) / 153 (12 KB) / 10 (15229 KB) / 141 (15458 KB) / 1547 (57 KB) / 36 (15623 KB) / 5 |

## Compressed with context takeover

| Size | Conns | ews | ews-shared | ews-stream | ews-events | gws | gws-stream | gws-events | coder | coder-stream | allocs/op ews / ews-shared / ews-stream / ews-events / gws / gws-stream / gws-events / coder / coder-stream |
|---|---|---|---|---|---|---|---|---|---|---|---|
| 64 B | 1 | 10 MB/s | 8 MB/s | 10 MB/s | 10 MB/s | 8 MB/s | 8 MB/s | 8 MB/s | 8 MB/s | 7 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) |
| 64 B | 32 | 68 MB/s | 55 MB/s | 67 MB/s | 68 MB/s | 50 MB/s | 51 MB/s | 50 MB/s | 55 MB/s | 48 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 13 / 32 (1 KB) |
| 64 B | 128 | 69 MB/s | 56 MB/s | 68 MB/s | 68 MB/s | 51 MB/s | 52 MB/s | 52 MB/s | 55 MB/s | 48 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 13 / 32 (1 KB) |
| 64 B | 512 | 69 MB/s | 56 MB/s | 68 MB/s | 69 MB/s | 52 MB/s | 52 MB/s | 52 MB/s | 56 MB/s | 48 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) |
| 64 B | 1024 | 62 MB/s | 49 MB/s | 62 MB/s | 62 MB/s | 45 MB/s | 45 MB/s | 45 MB/s | 49 MB/s | 43 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) |
| 64 B | 2048 | 54 MB/s | 46 MB/s | 53 MB/s | 54 MB/s | 45 MB/s | 45 MB/s | 45 MB/s | 43 MB/s | 39 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) |
| 1 KiB | 1 | 159 MB/s | 126 MB/s | 154 MB/s | 159 MB/s | 121 MB/s | 117 MB/s | 120 MB/s | 117 MB/s | 122 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 16 (2 KB) / 20 |
| 1 KiB | 32 | 1.0 GB/s | 845 MB/s | 1.0 GB/s | 1.0 GB/s | 771 MB/s | 781 MB/s | 766 MB/s | 798 MB/s | 818 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 16 (2 KB) / 20 |
| 1 KiB | 128 | 1.0 GB/s | 848 MB/s | 1.0 GB/s | 1.0 GB/s | 789 MB/s | 794 MB/s | 789 MB/s | 788 MB/s | 814 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 16 (2 KB) / 20 |
| 1 KiB | 512 | 977 MB/s | 783 MB/s | 969 MB/s | 969 MB/s | 742 MB/s | 750 MB/s | 740 MB/s | 738 MB/s | 765 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 16 (2 KB) / 20 |
| 1 KiB | 1024 | 730 MB/s | 598 MB/s | 720 MB/s | 726 MB/s | 537 MB/s | 544 MB/s | 536 MB/s | 559 MB/s | 572 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 16 (2 KB) / 20 |
| 1 KiB | 2048 | 543 MB/s | 470 MB/s | 538 MB/s | 539 MB/s | 391 MB/s | 388 MB/s | 388 MB/s | 406 MB/s | 418 MB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 16 (2 KB) / 20 (1 KB) |
| 16 KiB | 1 | 1.3 GB/s | 1.2 GB/s | 1.3 GB/s | 1.3 GB/s | 1.2 GB/s | 1.1 GB/s | 1.2 GB/s | 782 MB/s | 1.1 GB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 25 (41 KB) / 20 |
| 16 KiB | 32 | 9.0 GB/s | 8.0 GB/s | 8.8 GB/s | 9.0 GB/s | 7.8 GB/s | 7.7 GB/s | 7.8 GB/s | 5.8 GB/s | 7.8 GB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 25 (37 KB) / 20 |
| 16 KiB | 128 | 8.3 GB/s | 8.0 GB/s | 8.2 GB/s | 8.3 GB/s | 7.7 GB/s | 7.7 GB/s | 7.7 GB/s | 4.7 GB/s | 7.2 GB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 25 (37 KB) / 20 |
| 16 KiB | 512 | 3.7 GB/s | 4.5 GB/s | 3.6 GB/s | 3.7 GB/s | 5.2 GB/s | 5.2 GB/s | 5.2 GB/s | 3.1 GB/s | 4.0 GB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 25 (37 KB) / 20 |
| 16 KiB | 1024 | 2.7 GB/s | 3.3 GB/s | 2.7 GB/s | 2.7 GB/s | 3.6 GB/s | 3.6 GB/s | 3.6 GB/s | 2.3 GB/s | 2.9 GB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 25 (38 KB) / 20 |
| 16 KiB | 2048 | 2.4 GB/s | 2.8 GB/s | 2.4 GB/s | 2.4 GB/s | 2.9 GB/s | 2.9 GB/s | 2.9 GB/s | 2.0 GB/s | 2.4 GB/s | 0 / 0 / 0 / 0 / 1 / 6 / 1 / 25 (37 KB) / 20 |
| 256 KiB | 1 | 2.8 GB/s | 2.9 GB/s | 2.4 GB/s | 2.9 GB/s | 1.9 GB/s | 1.9 GB/s | 1.9 GB/s | 1.6 GB/s | 2.5 GB/s | 0 / 0 / 0 / 0 / 18 (1372 KB) / 22 (1141 KB) / 18 (1376 KB) / 39 (826 KB) / 56 (2 KB) |
| 256 KiB | 32 | 21.6 GB/s | 21.8 GB/s | 18.3 GB/s | 21.5 GB/s | 7.3 GB/s | 9.1 GB/s | 7.4 GB/s | 12.7 GB/s | 18.9 GB/s | 0 / 0 / 0 / 0 / 17 (1312 KB) / 21 (1077 KB) / 17 (1314 KB) / 32 (635 KB) / 56 (2 KB) |
| 256 KiB | 128 | 20.3 GB/s | 21.8 GB/s | 18.1 GB/s | 20.2 GB/s | 5.3 GB/s | 5.6 GB/s | 5.4 GB/s | 7.3 GB/s | 17.6 GB/s | 0 / 0 / 0 / 0 / 16 (1305 KB) / 20 (1067 KB) / 16 (1306 KB) / 32 (623 KB) / 56 (2 KB) |
| 256 KiB | 512 | 9.9 GB/s | 16.8 GB/s | 12.5 GB/s | 10.0 GB/s | 4.5 GB/s | 4.4 GB/s | 4.5 GB/s | 5.3 GB/s | 9.6 GB/s | 0 / 0 / 0 / 0 / 16 (1306 KB) / 20 (1085 KB) / 16 (1306 KB) / 32 (627 KB) / 56 (2 KB) |
| 256 KiB | 1024 | 8.8 GB/s | 14.3 GB/s | 10.8 GB/s | 8.8 GB/s | 4.3 GB/s | 4.4 GB/s | 4.4 GB/s | 5.0 GB/s | 8.5 GB/s | 0 / 0 / 0 / 0 / 17 (1319 KB) / 20 (1092 KB) / 16 (1318 KB) / 32 (640 KB) / 56 (2 KB) |
| 256 KiB | 2048 | 8.4 GB/s | 13.1 GB/s | 10.2 GB/s | 8.4 GB/s | 4.2 GB/s | 4.3 GB/s | 4.2 GB/s | 4.9 GB/s | 8.2 GB/s | 0 / 0 / 0 / 0 / 17 (1350 KB) / 21 (1124 KB) / 17 (1349 KB) / 33 (668 KB) / 56 (2 KB) |
| 2 MiB | 1 | 2.6 GB/s | 2.5 GB/s | 2.6 GB/s | 2.6 GB/s | 1.8 GB/s | 1.8 GB/s | 1.8 GB/s | 1.9 GB/s | 2.7 GB/s | 3 (9 KB) / 3 (5 KB) / 3 (12 KB) / 3 (8 KB) / 35 (12703 KB) / 39 (10149 KB) / 34 (12526 KB) / 67 (7542 KB) / 243 (13 KB) |
| 2 MiB | 32 | 10.5 GB/s | 9.2 GB/s | 20.6 GB/s | 10.4 GB/s | 4.0 GB/s | 4.4 GB/s | 4.0 GB/s | 6.8 GB/s | 18.8 GB/s | 3 (2 KB) / 3 (6 KB) / 3 (1 KB) / 3 (3 KB) / 28 (11542 KB) / 35 (9596 KB) / 28 (11585 KB) / 50 (5424 KB) / 243 (14 KB) |
| 2 MiB | 128 | 10.0 GB/s | 9.2 GB/s | 20.5 GB/s | 10.0 GB/s | 4.1 GB/s | 4.5 GB/s | 4.1 GB/s | 6.9 GB/s | 17.6 GB/s | 3 (2 KB) / 3 (4 KB) / 3 / 3 (2 KB) / 26 (11025 KB) / 31 (8985 KB) / 26 (11024 KB) / 47 (4982 KB) / 243 (11 KB) |
| 6 MiB | 1 | 3.3 GB/s | 3.0 GB/s | 2.6 GB/s | 3.2 GB/s | 2.0 GB/s | 2.0 GB/s | 2.0 GB/s | 2.1 GB/s | 3.1 GB/s | 3 / 3 (23 KB) / 3 (17 KB) / 3 (27 KB) / 40 (30195 KB) / 51 (23619 KB) / 40 (30455 KB) / 88 (19942 KB) / 639 (67 KB) |
| 6 MiB | 32 | 26.2 GB/s | 20.6 GB/s | 20.6 GB/s | 25.5 GB/s | 5.0 GB/s | 5.7 GB/s | 5.1 GB/s | 6.8 GB/s | 23.1 GB/s | 3 (4 KB) / 3 (12 KB) / 3 (9 KB) / 3 (7 KB) / 29 (25252 KB) / 38 (19752 KB) / 29 (25116 KB) / 70 (16910 KB) / 639 (32 KB) |
| 6 MiB | 128 | 25.9 GB/s | 20.7 GB/s | 20.6 GB/s | 26.1 GB/s | 5.2 GB/s | 5.9 GB/s | 5.2 GB/s | 7.2 GB/s | 23.2 GB/s | 3 (1 KB) / 3 (6 KB) / 3 (2 KB) / 3 / 28 (24862 KB) / 34 (18791 KB) / 27 (24651 KB) / 64 (15878 KB) / 639 (25 KB) |

## Compressed without context takeover

| Size | Conns | ews | ews-stream | ews-events | gws | gws-stream | gws-events | coder | coder-stream | gorilla | gorilla-stream | allocs/op ews / ews-stream / ews-events / gws / gws-stream / gws-events / coder / coder-stream / gorilla / gorilla-stream |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 64 B | 1 | 12 MB/s | 12 MB/s | 12 MB/s | 12 MB/s | 11 MB/s | 12 MB/s | 9 MB/s | 8 MB/s | 11 MB/s | 11 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (2 KB) / 9 (1 KB) / 8 |
| 64 B | 32 | 78 MB/s | 78 MB/s | 77 MB/s | 79 MB/s | 77 MB/s | 78 MB/s | 62 MB/s | 52 MB/s | 73 MB/s | 73 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) / 9 / 8 |
| 64 B | 128 | 79 MB/s | 78 MB/s | 79 MB/s | 79 MB/s | 77 MB/s | 78 MB/s | 62 MB/s | 53 MB/s | 72 MB/s | 74 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) / 9 / 8 |
| 64 B | 512 | 79 MB/s | 79 MB/s | 79 MB/s | 79 MB/s | 76 MB/s | 79 MB/s | 62 MB/s | 53 MB/s | 72 MB/s | 74 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) / 9 / 8 |
| 64 B | 1024 | 80 MB/s | 79 MB/s | 79 MB/s | 79 MB/s | 76 MB/s | 78 MB/s | 61 MB/s | 52 MB/s | 72 MB/s | 74 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) / 9 / 8 |
| 64 B | 2048 | 78 MB/s | 78 MB/s | 78 MB/s | 78 MB/s | 76 MB/s | 77 MB/s | 60 MB/s | 51 MB/s | 70 MB/s | 73 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 13 (1 KB) / 32 (1 KB) / 9 / 8 |
| 1 KiB | 1 | 133 MB/s | 130 MB/s | 130 MB/s | 132 MB/s | 130 MB/s | 133 MB/s | 101 MB/s | 101 MB/s | 115 MB/s | 123 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 16 (4 KB) / 20 (1 KB) / 12 (4 KB) / 8 |
| 1 KiB | 32 | 932 MB/s | 924 MB/s | 929 MB/s | 913 MB/s | 912 MB/s | 923 MB/s | 720 MB/s | 730 MB/s | 817 MB/s | 878 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 16 (3 KB) / 20 / 12 (2 KB) / 8 |
| 1 KiB | 128 | 919 MB/s | 911 MB/s | 922 MB/s | 914 MB/s | 904 MB/s | 914 MB/s | 715 MB/s | 727 MB/s | 813 MB/s | 870 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 16 (3 KB) / 20 / 12 (2 KB) / 8 |
| 1 KiB | 512 | 927 MB/s | 914 MB/s | 927 MB/s | 913 MB/s | 907 MB/s | 912 MB/s | 712 MB/s | 726 MB/s | 809 MB/s | 869 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 16 (2 KB) / 20 / 12 (2 KB) / 8 |
| 1 KiB | 1024 | 929 MB/s | 917 MB/s | 929 MB/s | 914 MB/s | 907 MB/s | 909 MB/s | 700 MB/s | 721 MB/s | 805 MB/s | 875 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 16 (3 KB) / 20 / 12 (2 KB) / 8 |
| 1 KiB | 2048 | 922 MB/s | 909 MB/s | 916 MB/s | 905 MB/s | 902 MB/s | 904 MB/s | 687 MB/s | 710 MB/s | 787 MB/s | 866 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 16 (2 KB) / 20 (1 KB) / 12 (2 KB) / 8 |
| 16 KiB | 1 | 1.1 GB/s | 1.0 GB/s | 1.1 GB/s | 1.1 GB/s | 1.0 GB/s | 1.0 GB/s | 683 MB/s | 907 MB/s | 739 MB/s | 994 MB/s | 0 / 0 / 0 / 1 / 6 / 1 / 26 (70 KB) / 20 (1 KB) / 21 (66 KB) / 8 |
| 16 KiB | 32 | 7.8 GB/s | 7.6 GB/s | 7.9 GB/s | 7.7 GB/s | 7.7 GB/s | 7.7 GB/s | 4.4 GB/s | 6.7 GB/s | 4.7 GB/s | 7.4 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 25 (45 KB) / 20 / 21 (43 KB) / 8 |
| 16 KiB | 128 | 7.8 GB/s | 7.6 GB/s | 7.8 GB/s | 7.6 GB/s | 7.6 GB/s | 7.6 GB/s | 4.6 GB/s | 6.7 GB/s | 4.8 GB/s | 7.4 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 25 (43 KB) / 20 / 21 (42 KB) / 8 |
| 16 KiB | 512 | 7.8 GB/s | 7.6 GB/s | 7.8 GB/s | 7.6 GB/s | 7.6 GB/s | 7.6 GB/s | 4.5 GB/s | 6.7 GB/s | 4.9 GB/s | 7.4 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 25 (42 KB) / 20 / 21 (41 KB) / 8 |
| 16 KiB | 1024 | 7.9 GB/s | 7.6 GB/s | 7.8 GB/s | 7.6 GB/s | 7.6 GB/s | 7.6 GB/s | 4.3 GB/s | 6.6 GB/s | 4.7 GB/s | 7.4 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 25 (41 KB) / 20 (1 KB) / 21 (40 KB) / 8 |
| 16 KiB | 2048 | 7.8 GB/s | 7.5 GB/s | 7.8 GB/s | 7.6 GB/s | 7.6 GB/s | 7.6 GB/s | 3.9 GB/s | 6.4 GB/s | 4.4 GB/s | 7.2 GB/s | 0 / 0 / 0 / 1 / 6 / 1 / 25 (40 KB) / 20 / 21 (39 KB) / 8 |
| 256 KiB | 1 | 3.0 GB/s | 2.5 GB/s | 3.0 GB/s | 1.8 GB/s | 1.8 GB/s | 1.8 GB/s | 1.4 GB/s | 2.6 GB/s | 1.4 GB/s | 2.8 GB/s | 0 / 0 / 0 / 20 (1462 KB) / 24 (1210 KB) / 20 (1451 KB) / 49 (1245 KB) / 56 (3 KB) / 43 (1209 KB) / 8 |
| 256 KiB | 32 | 23.2 GB/s | 19.2 GB/s | 23.1 GB/s | 7.7 GB/s | 9.0 GB/s | 7.6 GB/s | 9.6 GB/s | 19.9 GB/s | 9.7 GB/s | 21.3 GB/s | 0 / 0 / 0 / 18 (1360 KB) / 22 (1131 KB) / 18 (1360 KB) / 36 (779 KB) / 56 (2 KB) / 32 (774 KB) / 8 |
| 256 KiB | 128 | 23.2 GB/s | 19.4 GB/s | 23.3 GB/s | 7.8 GB/s | 7.8 GB/s | 7.5 GB/s | 10.5 GB/s | 20.0 GB/s | 10.6 GB/s | 21.5 GB/s | 0 / 0 / 0 / 18 (1360 KB) / 22 (1148 KB) / 18 (1369 KB) / 35 (717 KB) / 56 (3 KB) / 31 (726 KB) / 8 |
| 256 KiB | 512 | 23.2 GB/s | 19.4 GB/s | 23.4 GB/s | 6.4 GB/s | 5.4 GB/s | 6.5 GB/s | 10.2 GB/s | 20.1 GB/s | 10.7 GB/s | 21.4 GB/s | 0 / 0 / 0 / 17 (1340 KB) / 21 (1122 KB) / 18 (1349 KB) / 34 (679 KB) / 56 (2 KB) / 29 (675 KB) / 8 |
| 256 KiB | 1024 | 23.4 GB/s | 19.2 GB/s | 23.3 GB/s | 5.7 GB/s | 5.2 GB/s | 5.6 GB/s | 9.0 GB/s | 20.1 GB/s | 9.6 GB/s | 21.4 GB/s | 0 / 0 / 0 / 17 (1331 KB) / 21 (1144 KB) / 17 (1337 KB) / 34 (690 KB) / 56 (2 KB) / 29 (675 KB) / 8 |
| 256 KiB | 2048 | 23.2 GB/s | 19.2 GB/s | 23.0 GB/s | 5.2 GB/s | 4.8 GB/s | 5.3 GB/s | 8.1 GB/s | 19.5 GB/s | 8.5 GB/s | 20.8 GB/s | 0 / 0 / 0 / 18 (1350 KB) / 23 (1239 KB) / 18 (1358 KB) / 33 (682 KB) / 56 (2 KB) / 29 (690 KB) / 8 |
| 2 MiB | 1 | 2.6 GB/s | 2.6 GB/s | 2.6 GB/s | 1.8 GB/s | 1.8 GB/s | 1.8 GB/s | 1.8 GB/s | 2.8 GB/s | 1.7 GB/s | 2.9 GB/s | 3 (12 KB) / 3 (1 KB) / 3 (11 KB) / 40 (12477 KB) / 45 (10198 KB) / 41 (12607 KB) / 90 (8745 KB) / 243 (24 KB) / 79 (8907 KB) / 11 |
| 2 MiB | 32 | 10.9 GB/s | 20.8 GB/s | 10.8 GB/s | 4.2 GB/s | 4.9 GB/s | 4.3 GB/s | 7.3 GB/s | 19.5 GB/s | 7.4 GB/s | 20.2 GB/s | 3 (3 KB) / 3 (5 KB) / 3 (2 KB) / 33 (11796 KB) / 41 (9871 KB) / 32 (11694 KB) / 60 (6152 KB) / 243 (15 KB) / 52 (6326 KB) / 11 (3 KB) |
| 2 MiB | 128 | 11.3 GB/s | 20.9 GB/s | 11.4 GB/s | 4.4 GB/s | 5.0 GB/s | 4.5 GB/s | 7.3 GB/s | 19.5 GB/s | 7.4 GB/s | 20.3 GB/s | 3 (2 KB) / 3 (2 KB) / 3 (7 KB) / 29 (11203 KB) / 34 (9219 KB) / 29 (11254 KB) / 52 (5401 KB) / 243 (13 KB) / 43 (5295 KB) / 11 (3 KB) |
| 6 MiB | 1 | 3.3 GB/s | 2.7 GB/s | 3.3 GB/s | 2.1 GB/s | 2.1 GB/s | 2.1 GB/s | 2.0 GB/s | 3.1 GB/s | 2.1 GB/s | 3.3 GB/s | 3 (28 KB) / 3 (53 KB) / 3 (15 KB) / 55 (29006 KB) / 67 (22811 KB) / 54 (28541 KB) / 115 (21311 KB) / 639 (41 KB) / 95 (22375 KB) / 11 (16 KB) |
| 6 MiB | 32 | 26.1 GB/s | 20.7 GB/s | 26.1 GB/s | 5.6 GB/s | 6.5 GB/s | 5.7 GB/s | 6.8 GB/s | 24.2 GB/s | 6.8 GB/s | 25.5 GB/s | 3 (9 KB) / 3 (13 KB) / 3 (3 KB) / 34 (24703 KB) / 45 (19054 KB) / 34 (24948 KB) / 85 (18164 KB) / 639 (35 KB) / 63 (18020 KB) / 11 (6 KB) |
| 6 MiB | 128 | 26.1 GB/s | 21.0 GB/s | 26.1 GB/s | 5.8 GB/s | 6.8 GB/s | 5.8 GB/s | 7.2 GB/s | 24.1 GB/s | 7.3 GB/s | 25.5 GB/s | 3 (2 KB) / 3 (1 KB) / 3 (1 KB) / 31 (24589 KB) / 37 (18312 KB) / 31 (24775 KB) / 70 (16408 KB) / 639 (25 KB) / 49 (16282 KB) / 11 (3 KB) |

## Reading the numbers

- Small messages are bound by loopback round trips, so all servers tie uncompressed. Compressed with takeover, ews leads because its deflate path allocates nothing and reuses pooled or per-connection helpers.
- Without takeover ews, gws and the streaming paths tie from 64 bytes through 16 KiB; coder and gorilla's simple APIs trail on allocations. At 256 KiB ews leads the fastest streaming paths and is several times faster than the simple APIs. Comparing the compressed tables shows the cost of takeover: a 32 KB dictionary is primed per message and history is copied on both ends. Takeover buys compression ratio rather than raw speed on traffic that already repeats within each message, and its per-connection history becomes costly at high concurrency.
- 16 KiB frames exceed the 4 KiB read buffer. ews reads the remainder straight into the message buffer, so both libraries do two reads and one copy, and they tie.
- Large messages favor ews and the streaming variants. gws's and coder's simple read APIs allocate a buffer above their pool thresholds on every such message.
- With hundreds of connections and 256 KiB messages every library is bound by memory bandwidth, with a quarter-megabyte buffer per connection in flight on each side.
- coder's documented `Read` assembles messages through `io.ReadAll`, which dominates its large-message cells; piping `Reader` into `Writer` is several times faster there and is the fairer comparison for large messages, though slightly slower on small ones.

