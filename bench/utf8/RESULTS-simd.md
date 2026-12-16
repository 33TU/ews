# Text validation benchmark results

Run at ews commit `fdfc9a5` with `go test -run '^$' -bench UTF8 -benchtime 2s`; tables and charts generated from the saved output by `go run ../cmd/results` on 2026-12-16.

![utf8-1conn-simd](utf8-1conn-simd.svg)

![utf8-128conn-simd](utf8-128conn-simd.svg)

## Setup

- CPU: AMD Ryzen 9 9950X3D 16-Core Processor
- Kernel: 7.3.8-1-cachyos
- Go: go1.27.5-X:simd, `GOEXPERIMENT=simd`: SIMD masking and, on amd64, SIMD UTF-8 validation
- GOMAXPROCS: 8
- gws: v1.10.3
- coder/websocket: v1.8.16
- gorilla/websocket: v1.5.3

Text echo across payload kinds, timed like the echo benchmark: one ping-pong at a time per connection, throughput in payload bytes one way. Servers validate UTF-8 where the library offers it, so the difference between columns is the validation pass.

- `ews`: `ReadMessage` and `Write` with `ValidateUTF8` on: one pass over each received text message, a shift-based DFA by default or SIMD lookups under `GOEXPERIMENT=simd`, after skipping the ASCII prefix with word loads.
- `gws`: `ReadMessage` and `WriteMessage` with `CheckUtf8Enabled`, which runs the standard library's `utf8.Valid` on received text and on outgoing text as well, so an echo validates twice.
- `coder`: `Read` and `Write`; coder/websocket has no UTF-8 validation to enable, so this column is the no-validation baseline.

Payloads are JSON-like ASCII, JSON with Japanese values (mixed), and Japanese prose (multibyte), cut on rune boundaries. Clients are ews connections without validation, so the client side costs the same for every server.

## Results

| Kind | Size | Conns | ews | gws | coder | allocs/op ews / gws / coder |
|---|---|---|---|---|---|---|
| ascii | 1 KiB | 1 | 306 MB/s | 297 MB/s | 191 MB/s | 0 / 1 / 24 (2 KB) |
| ascii | 1 KiB | 128 | 1.9 GB/s | 1.9 GB/s | 1.0 GB/s | 0 / 1 / 24 (2 KB) |
| ascii | 16 KiB | 1 | 3.0 GB/s | 2.9 GB/s | 1.2 GB/s | 0 / 1 / 61 (40 KB) |
| ascii | 16 KiB | 128 | 19.6 GB/s | 18.7 GB/s | 4.8 GB/s | 0 / 1 / 61 (39 KB) |
| mixed | 1 KiB | 1 | 297 MB/s | 260 MB/s | 188 MB/s | 0 / 1 / 24 (2 KB) |
| mixed | 1 KiB | 128 | 1.9 GB/s | 1.7 GB/s | 1.0 GB/s | 0 / 1 / 24 (2 KB) |
| mixed | 16 KiB | 1 | 2.7 GB/s | 1.3 GB/s | 1.1 GB/s | 0 / 1 / 61 (40 KB) |
| mixed | 16 KiB | 128 | 17.9 GB/s | 9.1 GB/s | 4.8 GB/s | 0 / 1 / 61 (39 KB) |
| multibyte | 1 KiB | 1 | 297 MB/s | 244 MB/s | 188 MB/s | 0 / 1 / 24 (2 KB) |
| multibyte | 1 KiB | 128 | 1.9 GB/s | 1.6 GB/s | 1.0 GB/s | 0 / 1 / 24 (2 KB) |
| multibyte | 16 KiB | 1 | 2.7 GB/s | 966 MB/s | 1.1 GB/s | 0 / 1 / 61 (40 KB) |
| multibyte | 16 KiB | 128 | 17.9 GB/s | 7.1 GB/s | 4.9 GB/s | 0 / 1 / 61 (39 KB) |

## Reading the numbers

- ASCII payloads cost almost nothing to validate in any library: the standard library and ews both skip ASCII in word-sized steps, so these cells match the plain echo results.
- Non-ASCII payloads are where the validators differ. Ews's DFA outpaces the standard library's rune-by-rune path, and the SIMD kernel widens the gap; gws also pays the validation pass twice per echo.
- A validation pass matters most on large messages over few connections, where it is a visible fraction of the round trip; at many connections the syscalls dominate again.

