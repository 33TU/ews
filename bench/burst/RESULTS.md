# Burst broadcast benchmark results

Run at ews commit `2461624` with `go test -run '^$' -bench Burst -benchtime 1s`; tables and charts generated from the saved output by `go run ../cmd/results` on 2026-12-16.

## Setup

- CPU: AMD Ryzen 9 9950X3D 16-Core Processor
- Kernel: 7.3.8-1-cachyos
- Go: go1.27.5-X:nodwarf5, default build: SWAR masking and the shift-based UTF-8 validator
- GOMAXPROCS: 8
- gws: v1.10.2
- coder/websocket: v1.8.15
- gorilla/websocket: v1.5.3

A burst of 1, 4, 20 or 128 fresh messages delivered to every connected client, timed until all clients have received the whole burst. Every message is prepared inside the timed round, so compression is part of the cost. Servers run behind `httptest` on loopback TCP and every client is the same ews reader, as in the broadcast benchmark. Throughput is in messages delivered per second; CPU per message is process-wide, clients included, so differences between columns are the servers'. Allocations are process-wide per burst.

- `ews`: each message `Prepare`d and sent with `SendPrepared` on every connection's `Queue` before the next, as a hub that broadcasts messages as they arrive does.
- `ews-batch`: the burst prepared, grouped with `PrepareBatch` and sent with one `SendPreparedBatch` per queue. Each client still receives each message as its own WebSocket message.
- `ews-drain`: four publisher goroutines prepare single messages into a buffered channel; one goroutine takes a message, drains whatever else is already waiting, up to 128, and sends that group as a batch, or a lone message with `SendPrepared`. This is the shape for publishers whose bursts are not known in advance.
- `gws`: `NewBroadcaster` and `Broadcast` on each connection, per message.
- `gorilla`: `NewPreparedMessage` and `WritePreparedMessage` on each connection in a loop, per message, waiting for each write. Uncompressed and no-takeover tables only.

Neither gws nor gorilla has a batch send, so their columns show what a library without one does with the same burst. Compression is permessage-deflate at flate level 1 with 15-bit windows; ews servers use `CompressionShared`. Servers run in a seeded shuffled order within each cell and get twenty warm-up rounds before timing.

## Uncompressed

| Size | Conns | Burst | ews | ews-batch | ews-drain | gws | gorilla | CPU/msg ews / ews-batch / ews-drain / gws / gorilla | allocs/op ews / ews-batch / ews-drain / gws / gorilla |
|---|---|---|---|---|---|---|---|---|---|
| 64 B | 128 | 1 | 1.69M msgs/s | 1.69M msgs/s | 1.63M msgs/s | 1.67M msgs/s | 711k msgs/s | 2.4 µs / 2.4 µs / 2.4 µs / 2.5 µs / 3.0 µs | 2 / 4 / 2 / 259 (9 KB) / 15 (11 KB) |
| 64 B | 128 | 4 | 5.29M msgs/s | 6.54M msgs/s | 5.65M msgs/s | 3.07M msgs/s | 737k msgs/s | 809 ns / 628 ns / 722 ns / 1.4 µs / 3.0 µs | 8 / 11 / 11 / 671 (28 KB) / 60 (44 KB) |
| 64 B | 128 | 20 | 13.81M msgs/s | 30.06M msgs/s | 26.13M msgs/s | 4.40M msgs/s | 745k msgs/s | 357 ns / 142 ns / 159 ns / 1.1 µs / 3.0 µs | 40 (2 KB) / 43 (4 KB) / 47 (4 KB) / 2780 (127 KB) / 300 (221 KB) |
| 64 B | 128 | 128 | 19.38M msgs/s | 124.63M msgs/s | 110.48M msgs/s | 5.27M msgs/s | 752k msgs/s | 290 ns / 43 ns / 45 ns / 981 ns / 3.0 µs | 256 (18 KB) / 259 (28 KB) / 264 (28 KB) / 17010 (796 KB) / 1920 (1418 KB) |
| 64 B | 1000 | 1 | 2.21M msgs/s | 2.18M msgs/s | 2.16M msgs/s | 2.18M msgs/s | 746k msgs/s | 2.3 µs / 2.3 µs / 2.3 µs / 2.4 µs / 3.0 µs | 2 / 4 / 2 / 2003 (70 KB) / 15 (11 KB) |
| 64 B | 1000 | 4 | 3.80M msgs/s | 8.53M msgs/s | 5.94M msgs/s | 3.45M msgs/s | 750k msgs/s | 1.4 µs / 602 ns / 875 ns / 1.5 µs / 3.0 µs | 8 / 11 / 14 (1 KB) / 7818 (277 KB) / 60 (44 KB) |
| 64 B | 1000 | 20 | 5.84M msgs/s | 38.80M msgs/s | 28.78M msgs/s | 4.92M msgs/s | 755k msgs/s | 927 ns / 136 ns / 183 ns / 1.0 µs / 3.0 µs | 51 (8 KB) / 43 (4 KB) / 47 (4 KB) / 28378 (1136 KB) / 300 (221 KB) |
| 64 B | 1000 | 128 | 8.17M msgs/s | 153.11M msgs/s | 124.44M msgs/s | 5.21M msgs/s | 752k msgs/s | 693 ns / 41 ns / 48 ns / 1.0 µs / 3.0 µs | 284 (45 KB) / 259 (28 KB) / 265 (28 KB) / 136641 (6216 KB) / 1920 (1418 KB) |
| 1 KiB | 128 | 1 | 1.66M msgs/s | 1.62M msgs/s | 1.60M msgs/s | 1.62M msgs/s | 690k msgs/s | 2.5 µs / 2.5 µs / 2.5 µs / 2.5 µs / 3.1 µs | 2 (1 KB) / 4 (1 KB) / 2 (1 KB) / 259 (9 KB) / 15 (13 KB) |
| 1 KiB | 128 | 4 | 4.98M msgs/s | 5.85M msgs/s | 5.21M msgs/s | 2.92M msgs/s | 707k msgs/s | 887 ns / 734 ns / 821 ns / 1.5 µs / 3.1 µs | 8 (4 KB) / 11 (9 KB) / 10 (7 KB) / 670 (28 KB) / 60 (52 KB) |
| 1 KiB | 128 | 20 | 12.64M msgs/s | 21.19M msgs/s | 19.46M msgs/s | 4.21M msgs/s | 723k msgs/s | 410 ns / 232 ns / 248 ns / 1.2 µs / 3.0 µs | 40 (23 KB) / 43 (45 KB) / 48 (45 KB) / 2778 (127 KB) / 300 (263 KB) |
| 1 KiB | 128 | 128 | 20.00M msgs/s | 44.08M msgs/s | 43.05M msgs/s | 4.96M msgs/s | 724k msgs/s | 307 ns / 136 ns / 140 ns / 1.1 µs / 3.0 µs | 256 (153 KB) / 259 (289 KB) / 266 (302 KB) / 17002 (797 KB) / 1921 (1686 KB) |
| 1 KiB | 1000 | 1 | 2.17M msgs/s | 2.15M msgs/s | 2.14M msgs/s | 2.17M msgs/s | 728k msgs/s | 2.4 µs / 2.4 µs / 2.4 µs / 2.4 µs / 3.0 µs | 2 (1 KB) / 4 (1 KB) / 2 (1 KB) / 2003 (70 KB) / 15 (13 KB) |
| 1 KiB | 1000 | 4 | 3.91M msgs/s | 7.66M msgs/s | 5.47M msgs/s | 3.36M msgs/s | 735k msgs/s | 1.3 µs / 690 ns / 968 ns / 1.6 µs / 3.0 µs | 8 (4 KB) / 11 (9 KB) / 14 (8 KB) / 7849 (278 KB) / 60 (52 KB) |
| 1 KiB | 1000 | 20 | 7.46M msgs/s | 27.51M msgs/s | 22.02M msgs/s | 4.98M msgs/s | 732k msgs/s | 736 ns / 215 ns / 260 ns / 1.0 µs / 3.0 µs | 46 (27 KB) / 43 (45 KB) / 49 (45 KB) / 23658 (1025 KB) / 300 (263 KB) |
| 1 KiB | 1000 | 128 | 8.85M msgs/s | 27.96M msgs/s | 25.38M msgs/s | 4.98M msgs/s | 736k msgs/s | 663 ns / 247 ns / 272 ns / 1.1 µs / 3.0 µs | 281 (187 KB) / 259 (289 KB) / 272 (295 KB) / 132673 (6124 KB) / 1920 (1686 KB) |

## Compressed with context takeover

| Size | Conns | Burst | ews | ews-batch | ews-drain | gws | CPU/msg ews / ews-batch / ews-drain / gws | allocs/op ews / ews-batch / ews-drain / gws |
|---|---|---|---|---|---|---|---|---|
| 64 B | 128 | 1 | 1.38M msgs/s | 1.40M msgs/s | 1.35M msgs/s | 1.30M msgs/s | 3.2 µs / 3.1 µs / 3.2 µs / 3.5 µs | 4 (1 KB) / 8 (2 KB) / 4 (2 KB) / 259 (10 KB) |
| 64 B | 128 | 4 | 3.68M msgs/s | 4.28M msgs/s | 3.84M msgs/s | 2.31M msgs/s | 1.3 µs / 1.1 µs / 1.2 µs / 2.1 µs | 16 (4 KB) / 24 (3 KB) / 22 (3 KB) / 661 (29 KB) |
| 64 B | 128 | 20 | 7.65M msgs/s | 10.67M msgs/s | 10.00M msgs/s | 3.13M msgs/s | 790 ns / 559 ns / 602 ns / 1.8 µs | 80 (5 KB) / 91 (8 KB) / 105 (9 KB) / 2781 (127 KB) |
| 64 B | 128 | 128 | 11.78M msgs/s | 15.11M msgs/s | 15.37M msgs/s | 3.63M msgs/s | 603 ns / 445 ns / 457 ns / 1.6 µs | 512 (33 KB) / 525 (49 KB) / 534 (54 KB) / 16996 (797 KB) |
| 64 B | 1000 | 1 | 1.81M msgs/s | 1.82M msgs/s | 1.80M msgs/s | 1.56M msgs/s | 3.0 µs / 3.0 µs / 3.0 µs / 3.7 µs | 6 (72 KB) / 11 (77 KB) / 7 (79 KB) / 2005 (110 KB) |
| 64 B | 1000 | 4 | 2.86M msgs/s | 5.43M msgs/s | 4.02M msgs/s | 2.47M msgs/s | 2.0 µs / 1.1 µs / 1.4 µs / 2.3 µs | 23 (175 KB) / 26 (87 KB) / 31 (119 KB) / 6289 (325 KB) |
| 64 B | 1000 | 20 | 4.10M msgs/s | 12.44M msgs/s | 10.70M msgs/s | 3.56M msgs/s | 1.5 µs / 566 ns / 637 ns / 1.7 µs | 90 (19 KB) / 91 (12 KB) / 103 (11 KB) / 22525 (998 KB) |
| 64 B | 1000 | 128 | 4.56M msgs/s | 17.06M msgs/s | 16.25M msgs/s | 3.60M msgs/s | 1.4 µs / 447 ns / 470 ns / 1.7 µs | 555 (84 KB) / 525 (47 KB) / 541 (54 KB) / 130889 (6088 KB) |
| 1 KiB | 128 | 1 | 1.31M msgs/s | 1.30M msgs/s | 1.27M msgs/s | 1.24M msgs/s | 3.4 µs / 3.4 µs / 3.4 µs / 3.8 µs | 4 (2 KB) / 8 (2 KB) / 4 (2 KB) / 259 (9 KB) |
| 1 KiB | 128 | 4 | 3.08M msgs/s | 3.65M msgs/s | 3.18M msgs/s | 2.21M msgs/s | 1.6 µs / 1.4 µs / 1.6 µs / 2.3 µs | 16 (5 KB) / 24 (5 KB) / 22 (5 KB) / 662 (28 KB) |
| 1 KiB | 128 | 20 | 5.71M msgs/s | 7.75M msgs/s | 6.94M msgs/s | 3.03M msgs/s | 1.1 µs / 803 ns / 905 ns / 1.9 µs | 80 (28 KB) / 91 (32 KB) / 102 (29 KB) / 2789 (128 KB) |
| 1 KiB | 128 | 128 | 8.21M msgs/s | 9.97M msgs/s | 10.11M msgs/s | 3.34M msgs/s | 882 ns / 654 ns / 673 ns / 1.8 µs | 512 (167 KB) / 523 (192 KB) / 532 (199 KB) / 17014 (802 KB) |
| 1 KiB | 1000 | 1 | 1.54M msgs/s | 1.56M msgs/s | 1.53M msgs/s | 1.38M msgs/s | 3.5 µs / 3.5 µs / 3.5 µs / 4.4 µs | 4 (41 KB) / 8 (39 KB) / 4 (40 KB) / 2003 (70 KB) |
| 1 KiB | 1000 | 4 | 2.19M msgs/s | 3.98M msgs/s | 2.89M msgs/s | 2.24M msgs/s | 2.6 µs / 1.5 µs / 2.0 µs / 2.7 µs | 17 (5 KB) / 24 (6 KB) / 27 (5 KB) / 6015 (235 KB) |
| 1 KiB | 1000 | 20 | 3.23M msgs/s | 7.96M msgs/s | 6.43M msgs/s | 3.12M msgs/s | 1.9 µs / 911 ns / 1.1 µs / 2.0 µs | 86 (28 KB) / 91 (29 KB) / 102 (28 KB) / 22270 (992 KB) |
| 1 KiB | 1000 | 128 | 4.42M msgs/s | 11.49M msgs/s | 10.83M msgs/s | 3.26M msgs/s | 1.5 µs / 664 ns / 704 ns / 1.9 µs | 513 (164 KB) / 523 (184 KB) / 558 (178 KB) / 130898 (6104 KB) |

## Compressed without context takeover

| Size | Conns | Burst | ews | ews-batch | ews-drain | gws | gorilla | CPU/msg ews / ews-batch / ews-drain / gws / gorilla | allocs/op ews / ews-batch / ews-drain / gws / gorilla |
|---|---|---|---|---|---|---|---|---|---|
| 64 B | 128 | 1 | 1.54M msgs/s | 1.54M msgs/s | 1.50M msgs/s | 1.54M msgs/s | 691k msgs/s | 2.6 µs / 2.6 µs / 2.6 µs / 2.6 µs / 3.2 µs | 4 / 8 / 4 / 259 (9 KB) / 18 (12 KB) |
| 64 B | 128 | 4 | 4.58M msgs/s | 5.63M msgs/s | 4.90M msgs/s | 2.91M msgs/s | 723k msgs/s | 904 ns / 747 ns / 831 ns / 1.5 µs / 3.1 µs | 16 (1 KB) / 24 (1 KB) / 23 (1 KB) / 667 (28 KB) / 72 (45 KB) |
| 64 B | 128 | 20 | 10.35M msgs/s | 19.72M msgs/s | 17.93M msgs/s | 4.17M msgs/s | 730k msgs/s | 504 ns / 234 ns / 257 ns / 1.2 µs / 3.1 µs | 80 (5 KB) / 91 (8 KB) / 104 (8 KB) / 2789 (128 KB) / 361 (297 KB) |
| 64 B | 128 | 128 | 13.74M msgs/s | 40.19M msgs/s | 41.44M msgs/s | 4.74M msgs/s | 731k msgs/s | 437 ns / 133 ns / 145 ns / 1.1 µs / 3.1 µs | 513 (42 KB) / 525 (63 KB) / 539 (50 KB) / 17022 (801 KB) / 2320 (2204 KB) |
| 64 B | 1000 | 1 | 2.04M msgs/s | 2.05M msgs/s | 2.06M msgs/s | 2.04M msgs/s | 732k msgs/s | 2.5 µs / 2.5 µs / 2.5 µs / 2.5 µs / 3.1 µs | 4 / 8 / 4 / 2003 (70 KB) / 18 (20 KB) |
| 64 B | 1000 | 4 | 3.39M msgs/s | 7.57M msgs/s | 5.39M msgs/s | 3.30M msgs/s | 741k msgs/s | 1.6 µs / 712 ns / 997 ns / 1.6 µs / 3.1 µs | 17 (1 KB) / 24 (1 KB) / 28 (1 KB) / 7882 (279 KB) / 72 (77 KB) |
| 64 B | 1000 | 20 | 4.45M msgs/s | 27.05M msgs/s | 21.28M msgs/s | 4.64M msgs/s | 744k msgs/s | 1.3 µs / 223 ns / 277 ns / 1.1 µs / 3.1 µs | 105 (14 KB) / 91 (8 KB) / 103 (8 KB) / 28295 (1135 KB) / 360 (241 KB) |
| 64 B | 1000 | 128 | 6.15M msgs/s | 56.34M msgs/s | 52.68M msgs/s | 4.94M msgs/s | 745k msgs/s | 956 ns / 125 ns / 133 ns / 1.1 µs / 3.1 µs | 519 (42 KB) / 525 (48 KB) / 536 (51 KB) / 137916 (6259 KB) / 2304 (1431 KB) |
| 1 KiB | 128 | 1 | 1.47M msgs/s | 1.47M msgs/s | 1.43M msgs/s | 1.48M msgs/s | 684k msgs/s | 2.8 µs / 2.8 µs / 2.8 µs / 2.8 µs / 3.3 µs | 4 (1 KB) / 8 (1 KB) / 4 (1 KB) / 259 (9 KB) / 18 (13 KB) |
| 1 KiB | 128 | 4 | 4.07M msgs/s | 4.87M msgs/s | 4.29M msgs/s | 2.74M msgs/s | 712k msgs/s | 1.1 µs / 926 ns / 1.0 µs / 1.7 µs / 3.2 µs | 16 (5 KB) / 24 (5 KB) / 22 (6 KB) / 669 (28 KB) / 72 (50 KB) |
| 1 KiB | 128 | 20 | 8.57M msgs/s | 12.95M msgs/s | 11.95M msgs/s | 3.81M msgs/s | 721k msgs/s | 667 ns / 416 ns / 465 ns / 1.4 µs / 3.2 µs | 80 (28 KB) / 91 (28 KB) / 106 (30 KB) / 2804 (129 KB) / 360 (255 KB) |
| 1 KiB | 128 | 128 | 12.80M msgs/s | 18.46M msgs/s | 19.59M msgs/s | 4.25M msgs/s | 727k msgs/s | 523 ns / 310 ns / 325 ns / 1.3 µs / 3.2 µs | 513 (183 KB) / 523 (212 KB) / 534 (235 KB) / 17039 (812 KB) / 2323 (2393 KB) |
| 1 KiB | 1000 | 1 | 1.97M msgs/s | 1.98M msgs/s | 1.96M msgs/s | 1.97M msgs/s | 738k msgs/s | 2.7 µs / 2.7 µs / 2.7 µs / 2.7 µs / 3.2 µs | 4 (1 KB) / 8 (1 KB) / 4 (1 KB) / 2003 (70 KB) / 18 (22 KB) |
| 1 KiB | 1000 | 4 | 3.18M msgs/s | 6.42M msgs/s | 4.80M msgs/s | 3.10M msgs/s | 746k msgs/s | 1.8 µs / 900 ns / 1.2 µs / 1.8 µs / 3.1 µs | 17 (5 KB) / 24 (6 KB) / 26 (6 KB) / 7884 (280 KB) / 72 (66 KB) |
| 1 KiB | 1000 | 20 | 4.30M msgs/s | 16.82M msgs/s | 14.32M msgs/s | 4.31M msgs/s | 748k msgs/s | 1.4 µs / 401 ns / 458 ns / 1.3 µs / 3.1 µs | 109 (43 KB) / 91 (28 KB) / 103 (29 KB) / 26800 (1117 KB) / 360 (244 KB) |
| 1 KiB | 1000 | 128 | 5.50M msgs/s | 24.93M msgs/s | 23.65M msgs/s | 4.49M msgs/s | 752k msgs/s | 1.1 µs / 296 ns / 308 ns / 1.3 µs / 3.1 µs | 554 (211 KB) / 523 (176 KB) / 545 (203 KB) / 138203 (6253 KB) / 2304 (1563 KB) |

## Reading the numbers

- A burst of one is a plain broadcast, and the asynchronous servers tie there uncompressed and without takeover; the batch costs nothing over `SendPrepared`, and the drain loop's channel hop costs a few percent.
- Sent per message, a queue's writer has usually sent one message before the next reaches it, so most messages are a write of their own and a read on the client; the more connections the publisher walks between messages, the less of a burst each writer finds waiting, which is why per-message sends get slower from 128 to 1000 connections. A batch is one queue operation and one write per client for the whole burst, so its lead grows with both the burst and the connection count: uncompressed it is 1.2 to 6.4 times at 128 connections and 2 to 19 times at 1000. 1 KiB bursts to 1000 clients level off near 28M messages per second, about 28 GB/s, from a burst of 20 on, with six to seven of the eight threads busy.
- Compressed, each message is still compressed once and inflated by every client, and that work does not shrink with batching, so the lead narrows: 1.2 to 3.7 times with takeover and up to 9 times without. With takeover a batch of 20 or more costs 2 to 4 times less CPU per message than gws.
- `ews-drain` builds its batches from what has already arrived, so with four publishers racing one sender its batches come out smaller than the burst, about two messages for a burst of four and ten for a burst of twenty, and it trails a batch of the whole burst by up to 30 percent there. It still beats sending per message at every burst above one, by up to 15 times, and it is the shape for a hub whose bursts are not known in advance; `examples/broadcast` uses it.
- gws has no batch send; a longer burst only shares the wait for the clients, and it levels off near 5M messages per second uncompressed. gorilla's synchronous loop is flat at about 0.75M throughout.

