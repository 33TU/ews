# Broadcast benchmark results

Run at ews commit `fdfc9a5` with `go test -run '^$' -bench Broadcast -benchtime 1s`; tables and charts generated from the saved output by `go run ../cmd/results` on 2026-12-16.

![broadcast-plain-simd](broadcast-plain-simd.svg)

![broadcast-compressed-simd](broadcast-compressed-simd.svg)

![broadcast-nocontext-simd](broadcast-nocontext-simd.svg)

## Setup

- CPU: AMD Ryzen 9 9950X3D 16-Core Processor
- Kernel: 7.3.8-1-cachyos
- Go: go1.27.5-X:simd, `GOEXPERIMENT=simd`: SIMD masking and, on amd64, SIMD UTF-8 validation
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
| 256 B | 128 | 1.72M msgs/s | 749k msgs/s | 1.70M msgs/s | 704k msgs/s | 2.4 µs / 2.9 µs / 2.4 µs / 3.0 µs | 2 / 2 / 259 (9 KB) / 15 (11 KB) |
| 256 B | 512 | 2.10M msgs/s | 774k msgs/s | 2.10M msgs/s | 733k msgs/s | 2.3 µs / 2.9 µs / 2.3 µs / 3.0 µs | 2 / 2 / 1027 (36 KB) / 15 (11 KB) |
| 256 B | 2048 | 2.19M msgs/s | 782k msgs/s | 2.23M msgs/s | 744k msgs/s | 2.4 µs / 2.9 µs / 2.3 µs / 3.0 µs | 2 / 2 / 4099 (144 KB) / 15 (11 KB) |
| 256 B | 8192 | 1.68M msgs/s | 657k msgs/s | 1.71M msgs/s | 616k msgs/s | 3.2 µs / 3.3 µs / 3.2 µs / 3.5 µs | 2 / 2 / 16389 (577 KB) / 15 (11 KB) |
| 4 KiB | 128 | 1.53M msgs/s | 690k msgs/s | 1.54M msgs/s | 648k msgs/s | 2.8 µs / 3.3 µs / 2.8 µs / 3.4 µs | 2 (4 KB) / 2 (4 KB) / 259 (9 KB) / 15 (20 KB) |
| 4 KiB | 512 | 1.86M msgs/s | 723k msgs/s | 1.87M msgs/s | 677k msgs/s | 2.7 µs / 3.2 µs / 2.7 µs / 3.4 µs | 2 (4 KB) / 2 (4 KB) / 1027 (36 KB) / 15 (20 KB) |
| 4 KiB | 2048 | 1.94M msgs/s | 720k msgs/s | 1.95M msgs/s | 676k msgs/s | 2.8 µs / 3.3 µs / 2.8 µs / 3.4 µs | 2 (4 KB) / 2 (4 KB) / 4099 (144 KB) / 15 (20 KB) |
| 4 KiB | 8192 | 1.15M msgs/s | 548k msgs/s | 1.14M msgs/s | 512k msgs/s | 5.0 µs / 4.1 µs / 5.0 µs / 4.3 µs | 2 (4 KB) / 2 (4 KB) / 16387 (576 KB) / 15 (20 KB) |
| 64 KiB | 128 | 734k msgs/s | 197k msgs/s | 739k msgs/s | 190k msgs/s | 6.6 µs / 6.7 µs / 6.5 µs / 7.2 µs | 2 (72 KB) / 2 (72 KB) / 259 (9 KB) / 21 (165 KB) |
| 64 KiB | 512 | 1.01M msgs/s | 200k msgs/s | 1.01M msgs/s | 196k msgs/s | 5.3 µs / 6.5 µs / 5.3 µs / 6.7 µs | 2 (72 KB) / 2 (72 KB) / 1027 (36 KB) / 21 (165 KB) |
| 64 KiB | 2048 | 397k msgs/s | 198k msgs/s | 399k msgs/s | 197k msgs/s | 15.7 µs / 6.5 µs / 15.7 µs / 6.6 µs | 2 (72 KB) / 2 (72 KB) / 4099 (148 KB) / 21 (164 KB) |
| 64 KiB | 8192 | 261k msgs/s | 177k msgs/s | 264k msgs/s | 181k msgs/s | 25.8 µs / 7.2 µs / 26.0 µs / 7.2 µs | 2 (72 KB) / 2 (72 KB) / 16390 (582 KB) / 21 (164 KB) |
| 256 KiB | 128 | 291k msgs/s | 73k msgs/s | 290k msgs/s | 72k msgs/s | 19.7 µs / 20.9 µs / 19.9 µs / 21.9 µs | 2 (266 KB) / 2 (272 KB) / 261 (276 KB) / 21 (580 KB) |
| 256 KiB | 512 | 179k msgs/s | 75k msgs/s | 184k msgs/s | 72k msgs/s | 36.9 µs / 19.6 µs / 35.8 µs / 20.5 µs | 2 (266 KB) / 2 (271 KB) / 1029 (305 KB) / 21 (567 KB) |
| 256 KiB | 2048 | 77k msgs/s | 72k msgs/s | 77k msgs/s | 72k msgs/s | 94.7 µs / 20.2 µs / 94.3 µs / 20.2 µs | 2 (281 KB) / 2 (275 KB) / 4101 (414 KB) / 21 (548 KB) |
| 256 KiB | 8192 | 70k msgs/s | 72k msgs/s | 70k msgs/s | 74k msgs/s | 101.3 µs / 20.5 µs / 99.7 µs / 19.9 µs | 2 (292 KB) / 2 (264 KB) / 16390 (840 KB) / 21 (548 KB) |
| 2 MiB | 128 | 33k msgs/s | 10k msgs/s | 33k msgs/s | 9k msgs/s | 203.2 µs / 165.8 µs / 199.4 µs / 168.3 µs | 3 (2285 KB) / 3 (2362 KB) / 262 (2284 KB) / 24 (5066 KB) |
| 6 MiB | 128 | 3k msgs/s | 3k msgs/s | 3k msgs/s | 3k msgs/s | 2543.1 µs / 530.8 µs / 2958.8 µs / 490.9 µs | 2 (6152 KB) / 5 (9370 KB) / 266 (10258 KB) / 21 (12324 KB) |

## Compressed with context takeover

| Size | Conns | ews | ews-sync | gws | CPU/msg ews / ews-sync / gws | allocs/op ews / ews-sync / gws |
|---|---|---|---|---|---|---|
| 256 B | 128 | 1.35M msgs/s | 751k msgs/s | 1.25M msgs/s | 3.3 µs / 3.6 µs / 3.7 µs | 4 (2 KB) / 4 (3 KB) / 259 (10 KB) |
| 256 B | 512 | 1.63M msgs/s | 777k msgs/s | 1.51M msgs/s | 3.2 µs / 3.6 µs / 3.6 µs | 4 (21 KB) / 5 (47 KB) / 1027 (44 KB) |
| 256 B | 2048 | 1.49M msgs/s | 699k msgs/s | 874k msgs/s | 4.0 µs / 4.0 µs / 7.4 µs | 17 (368 KB) / 22 (743 KB) / 4101 (279 KB) |
| 256 B | 8192 | 998k msgs/s | 464k msgs/s | 795k msgs/s | 6.3 µs / 5.3 µs / 8.1 µs | 168 (7886 KB) / 334 (15605 KB) / 16440 (4002 KB) |
| 4 KiB | 128 | 1.11M msgs/s | 747k msgs/s | 1.05M msgs/s | 4.5 µs / 4.7 µs / 4.9 µs | 4 (5 KB) / 4 (5 KB) / 259 (9 KB) |
| 4 KiB | 512 | 1.31M msgs/s | 783k msgs/s | 1.22M msgs/s | 4.4 µs / 4.7 µs / 4.8 µs | 4 (6 KB) / 4 (7 KB) / 1027 (36 KB) |
| 4 KiB | 2048 | 1.14M msgs/s | 719k msgs/s | 723k msgs/s | 5.7 µs / 5.4 µs / 9.2 µs | 4 (7 KB) / 4 (14 KB) / 4099 (144 KB) |
| 4 KiB | 8192 | 792k msgs/s | 435k msgs/s | 438k msgs/s | 8.5 µs / 7.1 µs / 15.3 µs | 4 (4 KB) / 4 (29 KB) / 16388 (585 KB) |
| 64 KiB | 128 | 652k msgs/s | 674k msgs/s | 644k msgs/s | 9.1 µs / 8.6 µs / 9.4 µs | 4 (75 KB) / 4 (72 KB) / 259 (9 KB) |
| 64 KiB | 512 | 757k msgs/s | 718k msgs/s | 724k msgs/s | 8.8 µs / 8.4 µs / 9.3 µs | 4 (72 KB) / 4 (74 KB) / 1027 (38 KB) |
| 64 KiB | 2048 | 733k msgs/s | 672k msgs/s | 488k msgs/s | 9.5 µs / 8.9 µs / 14.3 µs | 4 (74 KB) / 4 (78 KB) / 4099 (144 KB) |
| 64 KiB | 8192 | 533k msgs/s | 366k msgs/s | 349k msgs/s | 13.0 µs / 11.9 µs / 20.1 µs | 4 (72 KB) / 4 (103 KB) / 16387 (576 KB) |
| 256 KiB | 128 | 289k msgs/s | 284k msgs/s | 284k msgs/s | 23.5 µs / 23.4 µs / 24.0 µs | 4 (283 KB) / 4 (305 KB) / 261 (290 KB) |
| 256 KiB | 512 | 319k msgs/s | 323k msgs/s | 310k msgs/s | 23.2 µs / 22.7 µs / 23.8 µs | 4 (280 KB) / 4 (269 KB) / 1032 (465 KB) |
| 256 KiB | 2048 | 314k msgs/s | 324k msgs/s | 262k msgs/s | 23.9 µs / 23.3 µs / 28.3 µs | 4 (273 KB) / 4 (264 KB) / 4103 (537 KB) |
| 256 KiB | 8192 | 287k msgs/s | 296k msgs/s | 224k msgs/s | 26.0 µs / 25.2 µs / 33.0 µs | 4 (283 KB) / 4 (283 KB) / 16389 (840 KB) |
| 2 MiB | 128 | 12k msgs/s | 12k msgs/s | 12k msgs/s | 640.4 µs / 648.6 µs / 644.3 µs | 9 (2518 KB) / 6 (2637 KB) / 265 (2695 KB) |
| 6 MiB | 128 | 15k msgs/s | 15k msgs/s | 16k msgs/s | 460.1 µs / 460.5 µs / 460.7 µs | 11 (6829 KB) / 12 (7102 KB) / 265 (7370 KB) |

## Compressed without context takeover

| Size | Conns | ews | ews-sync | gws | gorilla | CPU/msg ews / ews-sync / gws / gorilla | allocs/op ews / ews-sync / gws / gorilla |
|---|---|---|---|---|---|---|---|
| 256 B | 128 | 1.52M msgs/s | 724k msgs/s | 1.50M msgs/s | 685k msgs/s | 2.7 µs / 3.1 µs / 2.8 µs / 3.3 µs | 4 / 4 (1 KB) / 259 (9 KB) / 18 (11 KB) |
| 256 B | 512 | 1.87M msgs/s | 766k msgs/s | 1.86M msgs/s | 724k msgs/s | 2.6 µs / 3.0 µs / 2.7 µs / 3.2 µs | 4 / 4 (3 KB) / 1027 (36 KB) / 18 (13 KB) |
| 256 B | 2048 | 2.02M msgs/s | 792k msgs/s | 2.04M msgs/s | 744k msgs/s | 2.7 µs / 3.0 µs / 2.7 µs / 3.1 µs | 4 / 4 (7 KB) / 4099 (144 KB) / 18 (18 KB) |
| 256 B | 8192 | 1.64M msgs/s | 648k msgs/s | 1.61M msgs/s | 634k msgs/s | 3.5 µs / 3.5 µs / 3.4 µs / 3.6 µs | 4 / 4 (8 KB) / 16387 (576 KB) / 18 (20 KB) |
| 4 KiB | 128 | 1.21M msgs/s | 706k msgs/s | 1.22M msgs/s | 673k msgs/s | 3.9 µs / 4.4 µs / 3.9 µs / 4.5 µs | 4 (5 KB) / 4 (5 KB) / 259 (9 KB) / 18 (16 KB) |
| 4 KiB | 512 | 1.45M msgs/s | 764k msgs/s | 1.45M msgs/s | 723k msgs/s | 3.8 µs / 4.2 µs / 3.8 µs / 4.3 µs | 4 (5 KB) / 4 (7 KB) / 1027 (36 KB) / 18 (21 KB) |
| 4 KiB | 2048 | 1.58M msgs/s | 789k msgs/s | 1.56M msgs/s | 739k msgs/s | 3.8 µs / 4.1 µs / 3.9 µs / 4.3 µs | 4 (4 KB) / 4 (11 KB) / 4099 (146 KB) / 18 (25 KB) |
| 4 KiB | 8192 | 1.32M msgs/s | 657k msgs/s | 1.28M msgs/s | 633k msgs/s | 4.7 µs / 4.7 µs / 4.6 µs / 4.7 µs | 4 (4 KB) / 4 (22 KB) / 16387 (576 KB) / 18 (42 KB) |
| 64 KiB | 128 | 696k msgs/s | 663k msgs/s | 715k msgs/s | 618k msgs/s | 8.3 µs / 8.2 µs / 8.2 µs / 8.5 µs | 4 (74 KB) / 4 (75 KB) / 259 (9 KB) / 21 (91 KB) |
| 64 KiB | 512 | 814k msgs/s | 740k msgs/s | 821k msgs/s | 685k msgs/s | 8.1 µs / 7.8 µs / 8.0 µs / 8.0 µs | 4 (77 KB) / 4 (76 KB) / 1027 (38 KB) / 21 (93 KB) |
| 64 KiB | 2048 | 853k msgs/s | 778k msgs/s | 854k msgs/s | 714k msgs/s | 8.0 µs / 7.6 µs / 8.0 µs / 7.7 µs | 4 (78 KB) / 4 (79 KB) / 4099 (151 KB) / 21 (93 KB) |
| 64 KiB | 8192 | 767k msgs/s | 592k msgs/s | 731k msgs/s | 560k msgs/s | 8.9 µs / 8.5 µs / 8.9 µs / 8.8 µs | 4 (80 KB) / 4 (72 KB) / 16387 (577 KB) / 21 (97 KB) |
| 256 KiB | 128 | 293k msgs/s | 291k msgs/s | 296k msgs/s | 285k msgs/s | 23.0 µs / 22.7 µs / 22.9 µs / 22.9 µs | 5 (316 KB) / 4 (298 KB) / 261 (298 KB) / 21 (317 KB) |
| 256 KiB | 512 | 327k msgs/s | 332k msgs/s | 329k msgs/s | 330k msgs/s | 22.4 µs / 22.0 µs / 22.4 µs / 22.0 µs | 6 (372 KB) / 4 (292 KB) / 1029 (315 KB) / 21 (295 KB) |
| 256 KiB | 2048 | 338k msgs/s | 346k msgs/s | 337k msgs/s | 344k msgs/s | 22.2 µs / 21.8 µs / 22.3 µs / 21.9 µs | 5 (337 KB) / 4 (268 KB) / 4101 (408 KB) / 22 (325 KB) |
| 256 KiB | 8192 | 321k msgs/s | 337k msgs/s | 319k msgs/s | 334k msgs/s | 23.4 µs / 22.5 µs / 23.3 µs / 22.7 µs | 4 (264 KB) / 4 (264 KB) / 16389 (840 KB) / 29 (710 KB) |
| 2 MiB | 128 | 13k msgs/s | 13k msgs/s | 13k msgs/s | 13k msgs/s | 585.4 µs / 590.9 µs / 582.3 µs / 593.2 µs | 14 (3148 KB) / 15 (3449 KB) / 266 (3088 KB) / 31 (2669 KB) |
| 6 MiB | 128 | 15k msgs/s | 15k msgs/s | 16k msgs/s | 15k msgs/s | 463.4 µs / 461.7 µs / 460.3 µs / 465.9 µs | 17 (8332 KB) / 14 (7285 KB) / 265 (7144 KB) / 38 (8449 KB) |

## Reading the numbers

- Uncompressed, a round is one write per connection and one read per client, and the kernel's cost for those dominates; the asynchronous paths tie at that floor, and only the allocation counts differ.
- A synchronous loop serializes every write on one goroutine, so it trails the queued paths by several times as connections grow.
- Compressed with takeover, the message is compressed once in both libraries and only the per-connection history update and the clients' decompression remain. gws copies the payload into each connection's window in its worker; ews defers that copy until the connection next compresses a message of its own, which a broadcast-only recipient never does, so the sender's loop stays short at every payload size.
- Without takeover there is no history to update, and ews and gws tie at the write floor again; gorilla's synchronous prepared write sits with ews-sync, a little behind it on allocations.
- The CPU column separates what the throughput tie hides. Below the bandwidth ceiling, up to 2048 clients, the asynchronous paths cost 15 to 20 percent less CPU per delivery than the synchronous ones; at 8192 that edge is gone. At the ceiling, 64 KiB to 2048 clients and up and 256 KiB from 512, they cost two to five times more for the same throughput: thousands of writers copying at once turn memory stalls into CPU time, where one goroutine writing in turn does not. With takeover, gws's per-recipient window copy shows from 2048 clients on: at 8192 gws delivers 55 to 80 percent of ews's messages per second on 1.3 to 1.8 times the CPU per message, widest at 4 KiB.

