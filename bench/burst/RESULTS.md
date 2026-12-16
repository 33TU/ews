# Burst broadcast benchmark results

Run at ews commit `fdfc9a5` with `go test -run '^$' -bench Burst -benchtime 1s`; tables and charts generated from the saved output by `go run ../cmd/results` on 2026-12-16.

## Setup

- CPU: AMD Ryzen 9 9950X3D 16-Core Processor
- Kernel: 7.3.8-1-cachyos
- Go: go1.27.5-X:nodwarf5, default build: SWAR masking and the shift-based UTF-8 validator
- GOMAXPROCS: 8
- gws: v1.10.3
- coder/websocket: v1.8.16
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
| 64 B | 128 | 1 | 1.70M msgs/s | 1.71M msgs/s | 1.63M msgs/s | 1.68M msgs/s | 713k msgs/s | 2.4 µs / 2.4 µs / 2.4 µs / 2.4 µs / 3.0 µs | 2 / 4 / 2 / 259 (9 KB) / 15 (11 KB) |
| 64 B | 128 | 4 | 5.34M msgs/s | 6.63M msgs/s | 5.70M msgs/s | 3.06M msgs/s | 740k msgs/s | 802 ns / 625 ns / 718 ns / 1.4 µs / 3.0 µs | 8 / 11 / 11 / 670 (28 KB) / 60 (44 KB) |
| 64 B | 128 | 20 | 13.82M msgs/s | 30.21M msgs/s | 26.47M msgs/s | 4.42M msgs/s | 747k msgs/s | 357 ns / 141 ns / 158 ns / 1.1 µs / 3.0 µs | 40 (2 KB) / 43 (4 KB) / 47 (4 KB) / 2782 (127 KB) / 300 (221 KB) |
| 64 B | 128 | 128 | 19.52M msgs/s | 125.01M msgs/s | 110.72M msgs/s | 5.32M msgs/s | 750k msgs/s | 289 ns / 43 ns / 45 ns / 979 ns / 3.0 µs | 256 (20 KB) / 259 (28 KB) / 264 (28 KB) / 17006 (796 KB) / 1920 (1418 KB) |
| 64 B | 1000 | 1 | 2.25M msgs/s | 2.20M msgs/s | 2.18M msgs/s | 2.21M msgs/s | 746k msgs/s | 2.3 µs / 2.3 µs / 2.3 µs / 2.4 µs / 3.0 µs | 2 / 4 / 2 / 2003 (70 KB) / 15 (11 KB) |
| 64 B | 1000 | 4 | 3.80M msgs/s | 8.50M msgs/s | 5.96M msgs/s | 3.47M msgs/s | 751k msgs/s | 1.4 µs / 603 ns / 873 ns / 1.5 µs / 3.0 µs | 8 / 11 / 13 (1 KB) / 7809 (277 KB) / 60 (44 KB) |
| 64 B | 1000 | 20 | 5.86M msgs/s | 38.78M msgs/s | 28.80M msgs/s | 4.98M msgs/s | 755k msgs/s | 922 ns / 136 ns / 184 ns / 1.0 µs / 3.0 µs | 51 (9 KB) / 43 (4 KB) / 48 (4 KB) / 28563 (1140 KB) / 300 (221 KB) |
| 64 B | 1000 | 128 | 8.24M msgs/s | 152.41M msgs/s | 125.86M msgs/s | 5.31M msgs/s | 752k msgs/s | 689 ns / 41 ns / 48 ns / 1.0 µs / 3.0 µs | 286 (45 KB) / 259 (28 KB) / 264 (28 KB) / 136492 (6212 KB) / 1920 (1418 KB) |
| 1 KiB | 128 | 1 | 1.66M msgs/s | 1.66M msgs/s | 1.60M msgs/s | 1.64M msgs/s | 690k msgs/s | 2.5 µs / 2.5 µs / 2.5 µs / 2.5 µs / 3.1 µs | 2 (1 KB) / 4 (1 KB) / 2 (1 KB) / 259 (9 KB) / 15 (13 KB) |
| 1 KiB | 128 | 4 | 5.02M msgs/s | 5.90M msgs/s | 5.24M msgs/s | 2.95M msgs/s | 719k msgs/s | 879 ns / 729 ns / 816 ns / 1.5 µs / 3.0 µs | 8 (4 KB) / 11 (9 KB) / 10 (7 KB) / 669 (28 KB) / 60 (52 KB) |
| 1 KiB | 128 | 20 | 12.68M msgs/s | 21.33M msgs/s | 19.54M msgs/s | 4.18M msgs/s | 727k msgs/s | 410 ns / 232 ns / 247 ns / 1.2 µs / 3.0 µs | 40 (23 KB) / 43 (45 KB) / 48 (45 KB) / 2778 (127 KB) / 300 (263 KB) |
| 1 KiB | 128 | 128 | 19.98M msgs/s | 44.27M msgs/s | 43.17M msgs/s | 4.94M msgs/s | 730k msgs/s | 306 ns / 136 ns / 139 ns / 1.1 µs / 3.0 µs | 256 (153 KB) / 259 (289 KB) / 266 (302 KB) / 16997 (797 KB) / 1922 (1687 KB) |
| 1 KiB | 1000 | 1 | 2.17M msgs/s | 2.15M msgs/s | 2.14M msgs/s | 2.17M msgs/s | 731k msgs/s | 2.4 µs / 2.4 µs / 2.4 µs / 2.4 µs / 3.0 µs | 2 (1 KB) / 4 (1 KB) / 2 (1 KB) / 2003 (70 KB) / 15 (13 KB) |
| 1 KiB | 1000 | 4 | 3.90M msgs/s | 7.69M msgs/s | 5.47M msgs/s | 3.37M msgs/s | 732k msgs/s | 1.3 µs / 691 ns / 966 ns / 1.6 µs / 3.0 µs | 8 (4 KB) / 11 (9 KB) / 14 (8 KB) / 7902 (279 KB) / 60 (52 KB) |
| 1 KiB | 1000 | 20 | 7.34M msgs/s | 27.68M msgs/s | 21.72M msgs/s | 5.00M msgs/s | 736k msgs/s | 750 ns / 214 ns / 263 ns / 1.0 µs / 3.0 µs | 50 (31 KB) / 43 (45 KB) / 49 (45 KB) / 23318 (1017 KB) / 300 (263 KB) |
| 1 KiB | 1000 | 128 | 8.85M msgs/s | 27.79M msgs/s | 25.65M msgs/s | 4.76M msgs/s | 741k msgs/s | 658 ns / 249 ns / 268 ns / 1.1 µs / 3.0 µs | 330 (264 KB) / 259 (289 KB) / 283 (296 KB) / 132288 (6115 KB) / 1920 (1686 KB) |

## Compressed with context takeover

| Size | Conns | Burst | ews | ews-batch | ews-drain | gws | CPU/msg ews / ews-batch / ews-drain / gws | allocs/op ews / ews-batch / ews-drain / gws |
|---|---|---|---|---|---|---|---|---|
| 64 B | 128 | 1 | 1.41M msgs/s | 1.40M msgs/s | 1.37M msgs/s | 1.30M msgs/s | 3.1 µs / 3.1 µs / 3.1 µs / 3.5 µs | 4 (1 KB) / 8 (2 KB) / 4 (1 KB) / 259 (10 KB) |
| 64 B | 128 | 4 | 3.70M msgs/s | 4.34M msgs/s | 3.87M msgs/s | 2.33M msgs/s | 1.3 µs / 1.1 µs / 1.2 µs / 2.1 µs | 16 (3 KB) / 24 (4 KB) / 22 (3 KB) / 662 (29 KB) |
| 64 B | 128 | 20 | 7.64M msgs/s | 10.56M msgs/s | 9.91M msgs/s | 3.14M msgs/s | 792 ns / 568 ns / 610 ns / 1.8 µs | 80 (5 KB) / 91 (8 KB) / 105 (9 KB) / 2781 (127 KB) |
| 64 B | 128 | 128 | 11.69M msgs/s | 14.94M msgs/s | 15.11M msgs/s | 3.64M msgs/s | 612 ns / 454 ns / 467 ns / 1.6 µs | 512 (37 KB) / 525 (52 KB) / 534 (50 KB) / 17001 (798 KB) |
| 64 B | 1000 | 1 | 1.82M msgs/s | 1.82M msgs/s | 1.80M msgs/s | 1.53M msgs/s | 3.0 µs / 3.0 µs / 3.0 µs / 3.8 µs | 9 (89 KB) / 12 (84 KB) / 7 (79 KB) / 2006 (112 KB) |
| 64 B | 1000 | 4 | 2.90M msgs/s | 5.47M msgs/s | 4.01M msgs/s | 2.48M msgs/s | 2.0 µs / 1.1 µs / 1.4 µs / 2.3 µs | 22 (163 KB) / 26 (85 KB) / 34 (119 KB) / 6273 (328 KB) |
| 64 B | 1000 | 20 | 4.03M msgs/s | 12.39M msgs/s | 10.51M msgs/s | 3.52M msgs/s | 1.5 µs / 571 ns / 647 ns / 1.7 µs | 93 (17 KB) / 91 (12 KB) / 112 (11 KB) / 22405 (995 KB) |
| 64 B | 1000 | 128 | 4.77M msgs/s | 16.62M msgs/s | 15.98M msgs/s | 3.59M msgs/s | 1.3 µs / 461 ns / 478 ns / 1.7 µs | 522 (47 KB) / 525 (47 KB) / 554 (49 KB) / 130850 (6079 KB) |
| 1 KiB | 128 | 1 | 1.31M msgs/s | 1.32M msgs/s | 1.28M msgs/s | 1.23M msgs/s | 3.4 µs / 3.4 µs / 3.4 µs / 3.8 µs | 4 (1 KB) / 8 (2 KB) / 4 (2 KB) / 259 (9 KB) |
| 1 KiB | 128 | 4 | 3.09M msgs/s | 3.65M msgs/s | 3.20M msgs/s | 2.21M msgs/s | 1.6 µs / 1.4 µs / 1.5 µs / 2.3 µs | 16 (5 KB) / 24 (6 KB) / 22 (5 KB) / 663 (27 KB) |
| 1 KiB | 128 | 20 | 5.68M msgs/s | 7.75M msgs/s | 7.00M msgs/s | 2.97M msgs/s | 1.1 µs / 807 ns / 909 ns / 1.9 µs | 80 (26 KB) / 91 (30 KB) / 102 (29 KB) / 2791 (129 KB) |
| 1 KiB | 128 | 128 | 8.18M msgs/s | 9.84M msgs/s | 10.06M msgs/s | 3.31M msgs/s | 888 ns / 666 ns / 681 ns / 1.8 µs | 514 (184 KB) / 523 (197 KB) / 532 (194 KB) / 17015 (806 KB) |
| 1 KiB | 1000 | 1 | 1.56M msgs/s | 1.57M msgs/s | 1.56M msgs/s | 1.39M msgs/s | 3.5 µs / 3.5 µs / 3.5 µs / 4.3 µs | 4 (37 KB) / 8 (38 KB) / 4 (40 KB) / 2003 (70 KB) |
| 1 KiB | 1000 | 4 | 2.20M msgs/s | 3.99M msgs/s | 2.91M msgs/s | 2.25M msgs/s | 2.6 µs / 1.5 µs / 2.0 µs / 2.7 µs | 19 (6 KB) / 24 (6 KB) / 34 (8 KB) / 6017 (235 KB) |
| 1 KiB | 1000 | 20 | 3.26M msgs/s | 7.91M msgs/s | 6.40M msgs/s | 3.12M msgs/s | 1.9 µs / 920 ns / 1.1 µs / 2.0 µs | 80 (25 KB) / 91 (31 KB) / 104 (28 KB) / 22241 (991 KB) |
| 1 KiB | 1000 | 128 | 4.49M msgs/s | 11.28M msgs/s | 10.61M msgs/s | 3.25M msgs/s | 1.5 µs / 677 ns / 720 ns / 1.9 µs | 512 (164 KB) / 523 (176 KB) / 540 (178 KB) / 130859 (6109 KB) |

## Compressed without context takeover

| Size | Conns | Burst | ews | ews-batch | ews-drain | gws | gorilla | CPU/msg ews / ews-batch / ews-drain / gws / gorilla | allocs/op ews / ews-batch / ews-drain / gws / gorilla |
|---|---|---|---|---|---|---|---|---|---|
| 64 B | 128 | 1 | 1.55M msgs/s | 1.55M msgs/s | 1.51M msgs/s | 1.55M msgs/s | 695k msgs/s | 2.6 µs / 2.6 µs / 2.6 µs / 2.6 µs / 3.2 µs | 4 / 8 / 4 / 259 (9 KB) / 18 (12 KB) |
| 64 B | 128 | 4 | 4.61M msgs/s | 5.66M msgs/s | 4.93M msgs/s | 2.90M msgs/s | 725k msgs/s | 904 ns / 744 ns / 824 ns / 1.5 µs / 3.1 µs | 16 (1 KB) / 24 (2 KB) / 23 (1 KB) / 668 (28 KB) / 72 (46 KB) |
| 64 B | 128 | 20 | 10.39M msgs/s | 19.81M msgs/s | 17.98M msgs/s | 4.19M msgs/s | 734k msgs/s | 502 ns / 234 ns / 256 ns / 1.2 µs / 3.1 µs | 80 (5 KB) / 91 (11 KB) / 104 (9 KB) / 2790 (128 KB) / 361 (306 KB) |
| 64 B | 128 | 128 | 13.94M msgs/s | 40.59M msgs/s | 41.59M msgs/s | 4.95M msgs/s | 734k msgs/s | 432 ns / 132 ns / 144 ns / 1.1 µs / 3.1 µs | 513 (36 KB) / 525 (60 KB) / 540 (56 KB) / 17025 (800 KB) / 2318 (2096 KB) |
| 64 B | 1000 | 1 | 2.10M msgs/s | 2.10M msgs/s | 2.06M msgs/s | 2.08M msgs/s | 739k msgs/s | 2.5 µs / 2.5 µs / 2.5 µs / 2.5 µs / 3.1 µs | 4 / 8 (1 KB) / 4 / 2003 (70 KB) / 18 (19 KB) |
| 64 B | 1000 | 4 | 3.42M msgs/s | 7.68M msgs/s | 5.48M msgs/s | 3.31M msgs/s | 745k msgs/s | 1.6 µs / 703 ns / 984 ns / 1.6 µs / 3.1 µs | 17 (1 KB) / 24 (2 KB) / 29 (2 KB) / 7854 (278 KB) / 72 (76 KB) |
| 64 B | 1000 | 20 | 4.51M msgs/s | 27.47M msgs/s | 21.66M msgs/s | 4.75M msgs/s | 746k msgs/s | 1.2 µs / 221 ns / 274 ns / 1.1 µs / 3.1 µs | 91 (8 KB) / 91 (8 KB) / 101 (8 KB) / 27911 (1127 KB) / 360 (223 KB) |
| 64 B | 1000 | 128 | 6.09M msgs/s | 56.68M msgs/s | 53.02M msgs/s | 5.02M msgs/s | 747k msgs/s | 954 ns / 124 ns / 132 ns / 1.1 µs / 3.1 µs | 545 (66 KB) / 525 (51 KB) / 550 (57 KB) / 137078 (6231 KB) / 2304 (1431 KB) |
| 1 KiB | 128 | 1 | 1.48M msgs/s | 1.48M msgs/s | 1.44M msgs/s | 1.49M msgs/s | 682k msgs/s | 2.8 µs / 2.8 µs / 2.8 µs / 2.8 µs / 3.3 µs | 4 (1 KB) / 8 (1 KB) / 4 (1 KB) / 259 (9 KB) / 18 (15 KB) |
| 1 KiB | 128 | 4 | 4.08M msgs/s | 4.91M msgs/s | 4.32M msgs/s | 2.73M msgs/s | 714k msgs/s | 1.1 µs / 921 ns / 1.0 µs / 1.7 µs / 3.2 µs | 16 (5 KB) / 24 (7 KB) / 22 (5 KB) / 668 (28 KB) / 72 (61 KB) |
| 1 KiB | 128 | 20 | 8.59M msgs/s | 12.91M msgs/s | 11.97M msgs/s | 3.78M msgs/s | 724k msgs/s | 666 ns / 418 ns / 464 ns / 1.4 µs / 3.2 µs | 80 (29 KB) / 91 (34 KB) / 105 (29 KB) / 2802 (129 KB) / 361 (305 KB) |
| 1 KiB | 128 | 128 | 12.81M msgs/s | 18.38M msgs/s | 19.38M msgs/s | 4.33M msgs/s | 730k msgs/s | 525 ns / 313 ns / 328 ns / 1.3 µs / 3.2 µs | 514 (183 KB) / 523 (217 KB) / 534 (241 KB) / 17039 (814 KB) / 2315 (2114 KB) |
| 1 KiB | 1000 | 1 | 1.99M msgs/s | 1.99M msgs/s | 1.98M msgs/s | 1.99M msgs/s | 743k msgs/s | 2.7 µs / 2.7 µs / 2.7 µs / 2.7 µs / 3.1 µs | 4 (1 KB) / 8 (2 KB) / 4 (1 KB) / 2003 (71 KB) / 18 (21 KB) |
| 1 KiB | 1000 | 4 | 3.18M msgs/s | 6.47M msgs/s | 4.80M msgs/s | 3.10M msgs/s | 745k msgs/s | 1.8 µs / 896 ns / 1.2 µs / 1.8 µs / 3.1 µs | 16 (6 KB) / 24 (6 KB) / 27 (6 KB) / 7877 (280 KB) / 72 (55 KB) |
| 1 KiB | 1000 | 20 | 4.30M msgs/s | 16.93M msgs/s | 14.27M msgs/s | 4.31M msgs/s | 746k msgs/s | 1.4 µs / 400 ns / 462 ns / 1.3 µs / 3.1 µs | 89 (29 KB) / 91 (28 KB) / 109 (29 KB) / 27123 (1114 KB) / 361 (316 KB) |
| 1 KiB | 1000 | 128 | 5.53M msgs/s | 24.53M msgs/s | 24.03M msgs/s | 4.52M msgs/s | 748k msgs/s | 1.1 µs / 301 ns / 308 ns / 1.3 µs / 3.1 µs | 525 (183 KB) / 523 (176 KB) / 543 (186 KB) / 135916 (6218 KB) / 2304 (1563 KB) |

## Reading the numbers

- A burst of one is a plain broadcast, and the asynchronous servers tie there uncompressed and without takeover; the batch costs nothing over `SendPrepared`, and the drain loop's channel hop costs a few percent.
- Sent per message, a queue's writer has usually sent one message before the next reaches it, so most messages are a write of their own and a read on the client; the more connections the publisher walks between messages, the less of a burst each writer finds waiting, which is why per-message sends get slower from 128 to 1000 connections. A batch is one queue operation and one write per client for the whole burst, so its lead grows with both the burst and the connection count: uncompressed it is 1.2 to 6.4 times at 128 connections and 2 to 19 times at 1000. 1 KiB bursts to 1000 clients level off near 28M messages per second, about 28 GB/s, from a burst of 20 on, with six to seven of the eight threads busy.
- Compressed, each message is still compressed once and inflated by every client, and that work does not shrink with batching, so the lead narrows: 1.2 to 3.7 times with takeover and up to 9 times without. With takeover a batch of 20 or more costs 2 to 4 times less CPU per message than gws.
- `ews-drain` builds its batches from what has already arrived, so with four publishers racing one sender its batches come out smaller than the burst, about two messages for a burst of four and ten for a burst of twenty, and it trails a batch of the whole burst by up to 30 percent there. It still beats sending per message at every burst above one, by up to 15 times, and it is the shape for a hub whose bursts are not known in advance; `examples/broadcast` uses it.
- gws has no batch send; a longer burst only shares the wait for the clients, and it levels off near 5M messages per second uncompressed. gorilla's synchronous loop is flat at about 0.75M throughout.

