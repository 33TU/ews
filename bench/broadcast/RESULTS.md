# Broadcast benchmark results

Run at ews commit `fdfc9a5` with `go test -run '^$' -bench Broadcast -benchtime 1s`; tables and charts generated from the saved output by `go run ../cmd/results` on 2026-12-16.

![broadcast-plain](broadcast-plain.svg)

![broadcast-compressed](broadcast-compressed.svg)

![broadcast-nocontext](broadcast-nocontext.svg)

## Setup

- CPU: AMD Ryzen 9 9950X3D 16-Core Processor
- Kernel: 7.3.8-1-cachyos
- Go: go1.27.5-X:nodwarf5, default build: SWAR masking and the shift-based UTF-8 validator
- GOMAXPROCS: 8
- gws: v1.10.3
- coder/websocket: v1.8.16
- gorilla/websocket: v1.5.3

One message of 256 bytes, 4 KiB, 64 KiB or 256 KiB delivered to every connected client, timed until all clients have received it. Servers run behind `httptest` on loopback TCP and every client is the same ews reader, so the read side costs the same for all servers and differences come from the broadcast path. Throughput is in messages delivered per second. CPU per message is the process's user and system time over the timed rounds divided by messages delivered; it includes the clients' reads, which are the same for every server, so differences between columns are the servers'. Allocations are process-wide per round, so ews's few are the `Prepared` made once per round, not per recipient.

- `ews`: `Prepare` once, then `SendPrepared` on each connection's `Queue`, returning before the writes complete.
- `ews-sync`: `Prepare` once, then `WritePrepared` on each connection in a loop, waiting for each write.
- `gws`: `NewBroadcaster` once, then `Broadcast` on each connection through its per-connection worker.
- `gorilla`: `NewPreparedMessage` once, then `WritePreparedMessage` on each connection in a loop, waiting for each write; gorilla has no asynchronous send, so compare it with `ews-sync`. Uncompressed and no-takeover tables only, the modes gorilla supports.

Compression is permessage-deflate at flate level 1 with 15-bit windows, with and without context takeover as separate tables since they are different work; ews servers use `CompressionShared`, the mode meant for many connections. Every server reads through its own `ReadMessage`. Servers run in a seeded shuffled order within each cell and get twenty warm-up rounds before timing, since a server measured right after connecting thousands of clients read 10 to 20 percent low.

## Uncompressed

| Size | Conns | ews | ews-sync | gws | gorilla | CPU/msg ews / ews-sync / gws / gorilla | allocs/op ews / ews-sync / gws / gorilla |
|---|---|---|---|---|---|---|---|
| 256 B | 128 | 1.72M msgs/s | 744k msgs/s | 1.69M msgs/s | 697k msgs/s | 2.4 µs / 2.9 µs / 2.5 µs / 3.1 µs | 2 / 2 / 259 (9 KB) / 15 (11 KB) |
| 256 B | 512 | 2.09M msgs/s | 775k msgs/s | 2.08M msgs/s | 732k msgs/s | 2.3 µs / 2.9 µs / 2.3 µs / 3.0 µs | 2 / 2 / 1027 (36 KB) / 15 (11 KB) |
| 256 B | 2048 | 2.22M msgs/s | 784k msgs/s | 2.23M msgs/s | 744k msgs/s | 2.3 µs / 2.9 µs / 2.3 µs / 3.0 µs | 2 / 2 / 4099 (144 KB) / 15 (11 KB) |
| 256 B | 8192 | 1.69M msgs/s | 660k msgs/s | 1.72M msgs/s | 621k msgs/s | 3.2 µs / 3.3 µs / 3.1 µs / 3.4 µs | 3 / 2 / 16387 (576 KB) / 15 (11 KB) |
| 4 KiB | 128 | 1.54M msgs/s | 684k msgs/s | 1.53M msgs/s | 645k msgs/s | 2.8 µs / 3.3 µs / 2.9 µs / 3.5 µs | 2 (4 KB) / 2 (4 KB) / 259 (9 KB) / 15 (20 KB) |
| 4 KiB | 512 | 1.86M msgs/s | 715k msgs/s | 1.86M msgs/s | 670k msgs/s | 2.7 µs / 3.3 µs / 2.7 µs / 3.4 µs | 2 (4 KB) / 2 (4 KB) / 1027 (36 KB) / 15 (20 KB) |
| 4 KiB | 2048 | 1.95M msgs/s | 715k msgs/s | 1.97M msgs/s | 672k msgs/s | 2.8 µs / 3.3 µs / 2.8 µs / 3.4 µs | 2 (4 KB) / 2 (4 KB) / 4099 (144 KB) / 15 (20 KB) |
| 4 KiB | 8192 | 1.16M msgs/s | 547k msgs/s | 1.15M msgs/s | 519k msgs/s | 5.0 µs / 4.1 µs / 5.0 µs / 4.2 µs | 2 (4 KB) / 2 (4 KB) / 16387 (576 KB) / 15 (20 KB) |
| 64 KiB | 128 | 734k msgs/s | 197k msgs/s | 742k msgs/s | 191k msgs/s | 6.7 µs / 6.7 µs / 6.5 µs / 7.2 µs | 2 (72 KB) / 2 (72 KB) / 259 (9 KB) / 21 (165 KB) |
| 64 KiB | 512 | 1.02M msgs/s | 200k msgs/s | 1.01M msgs/s | 197k msgs/s | 5.3 µs / 6.5 µs / 5.3 µs / 6.6 µs | 2 (72 KB) / 2 (72 KB) / 1027 (36 KB) / 21 (165 KB) |
| 64 KiB | 2048 | 401k msgs/s | 201k msgs/s | 400k msgs/s | 197k msgs/s | 15.6 µs / 6.5 µs / 15.6 µs / 6.6 µs | 2 (72 KB) / 2 (73 KB) / 4099 (148 KB) / 21 (165 KB) |
| 64 KiB | 8192 | 261k msgs/s | 181k msgs/s | 262k msgs/s | 183k msgs/s | 25.8 µs / 7.1 µs / 26.0 µs / 7.2 µs | 2 (72 KB) / 2 (72 KB) / 16389 (577 KB) / 21 (164 KB) |
| 256 KiB | 128 | 293k msgs/s | 73k msgs/s | 292k msgs/s | 72k msgs/s | 19.6 µs / 20.9 µs / 19.8 µs / 21.9 µs | 2 (268 KB) / 2 (271 KB) / 261 (277 KB) / 21 (571 KB) |
| 256 KiB | 512 | 182k msgs/s | 76k msgs/s | 187k msgs/s | 73k msgs/s | 36.5 µs / 19.3 µs / 35.1 µs / 20.4 µs | 2 (265 KB) / 2 (264 KB) / 1029 (301 KB) / 21 (562 KB) |
| 256 KiB | 2048 | 77k msgs/s | 73k msgs/s | 77k msgs/s | 73k msgs/s | 93.9 µs / 19.8 µs / 94.5 µs / 20.1 µs | 2 (269 KB) / 2 (264 KB) / 4101 (420 KB) / 21 (586 KB) |
| 256 KiB | 8192 | 70k msgs/s | 72k msgs/s | 70k msgs/s | 71k msgs/s | 99.5 µs / 20.4 µs / 100.9 µs / 20.7 µs | 2 (264 KB) / 2 (264 KB) / 16389 (840 KB) / 21 (548 KB) |
| 2 MiB | 128 | 33k msgs/s | 9k msgs/s | 33k msgs/s | 9k msgs/s | 203.5 µs / 171.0 µs / 202.7 µs / 174.8 µs | 3 (2162 KB) / 3 (2160 KB) / 262 (2249 KB) / 24 (5088 KB) |
| 6 MiB | 128 | 3k msgs/s | 3k msgs/s | 3k msgs/s | 2k msgs/s | 2620.2 µs / 498.3 µs / 2573.8 µs / 611.6 µs | 2 (6152 KB) / 4 (7669 KB) / 265 (6162 KB) / 21 (12324 KB) |

## Compressed with context takeover

| Size | Conns | ews | ews-sync | gws | CPU/msg ews / ews-sync / gws | allocs/op ews / ews-sync / gws |
|---|---|---|---|---|---|---|
| 256 B | 128 | 1.35M msgs/s | 747k msgs/s | 1.24M msgs/s | 3.3 µs / 3.7 µs / 3.8 µs | 4 (1 KB) / 4 (4 KB) / 259 (9 KB) |
| 256 B | 512 | 1.62M msgs/s | 777k msgs/s | 1.51M msgs/s | 3.2 µs / 3.6 µs / 3.6 µs | 4 (24 KB) / 5 (47 KB) / 1027 (44 KB) |
| 256 B | 2048 | 1.49M msgs/s | 700k msgs/s | 875k msgs/s | 4.0 µs / 3.9 µs / 7.4 µs | 14 (359 KB) / 20 (732 KB) / 4101 (281 KB) |
| 256 B | 8192 | 1.01M msgs/s | 476k msgs/s | 792k msgs/s | 6.2 µs / 5.2 µs / 7.9 µs | 168 (7867 KB) / 325 (15206 KB) / 16441 (4048 KB) |
| 4 KiB | 128 | 1.10M msgs/s | 742k msgs/s | 1.04M msgs/s | 4.5 µs / 4.8 µs / 5.0 µs | 4 (5 KB) / 4 (5 KB) / 259 (9 KB) |
| 4 KiB | 512 | 1.31M msgs/s | 781k msgs/s | 1.22M msgs/s | 4.4 µs / 4.8 µs / 4.8 µs | 4 (5 KB) / 4 (7 KB) / 1027 (36 KB) |
| 4 KiB | 2048 | 1.14M msgs/s | 720k msgs/s | 719k msgs/s | 5.7 µs / 5.5 µs / 9.1 µs | 4 (4 KB) / 4 (14 KB) / 4099 (144 KB) |
| 4 KiB | 8192 | 792k msgs/s | 440k msgs/s | 439k msgs/s | 8.4 µs / 7.0 µs / 15.3 µs | 4 (12 KB) / 4 (16 KB) / 16387 (576 KB) |
| 64 KiB | 128 | 651k msgs/s | 673k msgs/s | 640k msgs/s | 9.1 µs / 8.6 µs / 9.5 µs | 4 (74 KB) / 4 (72 KB) / 259 (9 KB) |
| 64 KiB | 512 | 755k msgs/s | 719k msgs/s | 724k msgs/s | 8.8 µs / 8.4 µs / 9.3 µs | 4 (72 KB) / 4 (75 KB) / 1027 (37 KB) |
| 64 KiB | 2048 | 731k msgs/s | 684k msgs/s | 485k msgs/s | 9.6 µs / 8.8 µs / 14.3 µs | 4 (72 KB) / 4 (76 KB) / 4099 (144 KB) |
| 64 KiB | 8192 | 534k msgs/s | 366k msgs/s | 347k msgs/s | 12.8 µs / 11.9 µs / 19.8 µs | 4 (82 KB) / 4 (102 KB) / 16387 (581 KB) |
| 256 KiB | 128 | 288k msgs/s | 285k msgs/s | 284k msgs/s | 23.5 µs / 23.4 µs / 24.1 µs | 4 (281 KB) / 4 (291 KB) / 261 (288 KB) |
| 256 KiB | 512 | 318k msgs/s | 321k msgs/s | 313k msgs/s | 23.1 µs / 22.8 µs / 23.7 µs | 4 (268 KB) / 5 (315 KB) / 1029 (314 KB) |
| 256 KiB | 2048 | 315k msgs/s | 322k msgs/s | 260k msgs/s | 23.8 µs / 23.3 µs / 28.4 µs | 4 (269 KB) / 4 (269 KB) / 4102 (455 KB) |
| 256 KiB | 8192 | 287k msgs/s | 294k msgs/s | 223k msgs/s | 26.0 µs / 25.4 µs / 33.2 µs | 4 (283 KB) / 4 (302 KB) / 16389 (840 KB) |
| 2 MiB | 128 | 12k msgs/s | 12k msgs/s | 12k msgs/s | 633.6 µs / 650.1 µs / 636.9 µs | 10 (3023 KB) / 18 (5509 KB) / 267 (2986 KB) |
| 6 MiB | 128 | 15k msgs/s | 15k msgs/s | 15k msgs/s | 459.7 µs / 464.2 µs / 462.8 µs | 10 (6735 KB) / 17 (8714 KB) / 269 (8715 KB) |

## Compressed without context takeover

| Size | Conns | ews | ews-sync | gws | gorilla | CPU/msg ews / ews-sync / gws / gorilla | allocs/op ews / ews-sync / gws / gorilla |
|---|---|---|---|---|---|---|---|
| 256 B | 128 | 1.51M msgs/s | 724k msgs/s | 1.48M msgs/s | 683k msgs/s | 2.8 µs / 3.1 µs / 2.8 µs / 3.2 µs | 4 / 4 / 259 (9 KB) / 18 (12 KB) |
| 256 B | 512 | 1.86M msgs/s | 769k msgs/s | 1.85M msgs/s | 724k msgs/s | 2.6 µs / 3.0 µs / 2.7 µs / 3.1 µs | 4 / 4 (2 KB) / 1027 (36 KB) / 18 (13 KB) |
| 256 B | 2048 | 2.01M msgs/s | 792k msgs/s | 2.03M msgs/s | 742k msgs/s | 2.7 µs / 2.9 µs / 2.7 µs / 3.1 µs | 4 / 4 (9 KB) / 4099 (144 KB) / 18 (20 KB) |
| 256 B | 8192 | 1.66M msgs/s | 660k msgs/s | 1.62M msgs/s | 635k msgs/s | 3.4 µs / 3.5 µs / 3.4 µs / 3.6 µs | 4 / 4 (8 KB) / 16387 (576 KB) / 18 (20 KB) |
| 4 KiB | 128 | 1.21M msgs/s | 706k msgs/s | 1.21M msgs/s | 669k msgs/s | 4.0 µs / 4.4 µs / 3.9 µs / 4.5 µs | 4 (5 KB) / 4 (5 KB) / 259 (9 KB) / 18 (16 KB) |
| 4 KiB | 512 | 1.45M msgs/s | 766k msgs/s | 1.44M msgs/s | 719k msgs/s | 3.8 µs / 4.2 µs / 3.8 µs / 4.3 µs | 4 (5 KB) / 4 (7 KB) / 1027 (36 KB) / 18 (20 KB) |
| 4 KiB | 2048 | 1.56M msgs/s | 789k msgs/s | 1.55M msgs/s | 734k msgs/s | 3.8 µs / 4.1 µs / 3.9 µs / 4.3 µs | 4 (4 KB) / 4 (13 KB) / 4099 (145 KB) / 18 (25 KB) |
| 4 KiB | 8192 | 1.30M msgs/s | 657k msgs/s | 1.30M msgs/s | 628k msgs/s | 4.7 µs / 4.7 µs / 4.6 µs / 4.8 µs | 4 (4 KB) / 4 (22 KB) / 16387 (576 KB) / 18 (24 KB) |
| 64 KiB | 128 | 696k msgs/s | 664k msgs/s | 715k msgs/s | 621k msgs/s | 8.3 µs / 8.2 µs / 8.2 µs / 8.5 µs | 4 (74 KB) / 4 (74 KB) / 259 (9 KB) / 21 (91 KB) |
| 64 KiB | 512 | 812k msgs/s | 738k msgs/s | 814k msgs/s | 684k msgs/s | 8.1 µs / 7.8 µs / 8.1 µs / 8.0 µs | 4 (73 KB) / 4 (76 KB) / 1027 (37 KB) / 21 (93 KB) |
| 64 KiB | 2048 | 853k msgs/s | 778k msgs/s | 852k msgs/s | 704k msgs/s | 8.0 µs / 7.6 µs / 8.0 µs / 7.8 µs | 4 (76 KB) / 4 (75 KB) / 4099 (155 KB) / 21 (91 KB) |
| 64 KiB | 8192 | 772k msgs/s | 587k msgs/s | 733k msgs/s | 553k msgs/s | 8.9 µs / 8.5 µs / 8.9 µs / 8.8 µs | 4 (72 KB) / 4 (72 KB) / 16387 (578 KB) / 21 (107 KB) |
| 256 KiB | 128 | 293k msgs/s | 291k msgs/s | 296k msgs/s | 284k msgs/s | 23.0 µs / 22.7 µs / 22.8 µs / 22.9 µs | 4 (293 KB) / 4 (297 KB) / 261 (295 KB) / 21 (314 KB) |
| 256 KiB | 512 | 322k msgs/s | 330k msgs/s | 328k msgs/s | 330k msgs/s | 22.6 µs / 22.1 µs / 22.4 µs / 22.1 µs | 10 (582 KB) / 6 (378 KB) / 1031 (437 KB) / 21 (303 KB) |
| 256 KiB | 2048 | 336k msgs/s | 347k msgs/s | 337k msgs/s | 344k msgs/s | 22.2 µs / 21.8 µs / 22.3 µs / 21.9 µs | 5 (337 KB) / 5 (335 KB) / 4103 (520 KB) / 24 (430 KB) |
| 256 KiB | 8192 | 320k msgs/s | 337k msgs/s | 317k msgs/s | 334k msgs/s | 23.3 µs / 22.5 µs / 23.4 µs / 22.7 µs | 4 (264 KB) / 4 (281 KB) / 16389 (840 KB) / 28 (628 KB) |
| 2 MiB | 128 | 13k msgs/s | 13k msgs/s | 13k msgs/s | 13k msgs/s | 581.6 µs / 589.2 µs / 581.5 µs / 592.5 µs | 15 (3314 KB) / 11 (3051 KB) / 267 (2947 KB) / 31 (3091 KB) |
| 6 MiB | 128 | 15k msgs/s | 15k msgs/s | 16k msgs/s | 15k msgs/s | 460.0 µs / 466.1 µs / 463.5 µs / 466.1 µs | 15 (7203 KB) / 14 (8513 KB) / 268 (8341 KB) / 35 (9023 KB) |

## Reading the numbers

- Uncompressed, a round is one write per connection and one read per client, and the kernel's cost for those dominates; the asynchronous paths tie at that floor, and only the allocation counts differ.
- A synchronous loop serializes every write on one goroutine, so it trails the queued paths by several times as connections grow.
- Compressed with takeover, the message is compressed once in both libraries and only the per-connection history update and the clients' decompression remain. gws copies the payload into each connection's window in its worker; ews defers that copy until the connection next compresses a message of its own, which a broadcast-only recipient never does, so the sender's loop stays short at every payload size.
- Without takeover there is no history to update, and ews and gws tie at the write floor again; gorilla's synchronous prepared write sits with ews-sync, a little behind it on allocations.
- The CPU column separates what the throughput tie hides. Below the bandwidth ceiling, up to 2048 clients, the asynchronous paths cost 15 to 20 percent less CPU per delivery than the synchronous ones; at 8192 that edge is gone. At the ceiling, 64 KiB to 2048 clients and up and 256 KiB from 512, they cost two to five times more for the same throughput: thousands of writers copying at once turn memory stalls into CPU time, where one goroutine writing in turn does not. With takeover, gws's per-recipient window copy shows from 2048 clients on: at 8192 gws delivers 55 to 80 percent of ews's messages per second on 1.3 to 1.8 times the CPU per message, widest at 4 KiB.

