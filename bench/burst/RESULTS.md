# Burst broadcast benchmark results

Run at ews commit `2b3657e` with `go test -run '^$' -bench Burst -benchtime 1s`; tables and charts generated from the saved output by `go run ../cmd/results` on 2026-12-17.

![burst-plain](burst-plain.svg)

![burst-compressed](burst-compressed.svg)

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
- `ews-hub`: the same four publishers calling `Publish` on a `hub.Hub` with its default config, which drains the same way and also ends a batch at 64 KiB of payload.
- `gws`: `NewBroadcaster` and `Broadcast` on each connection, per message.
- `gorilla`: `NewPreparedMessage` and `WritePreparedMessage` on each connection in a loop, per message, waiting for each write. Uncompressed and no-takeover tables only.

Neither gws nor gorilla has a batch send, so their columns show what a library without one does with the same burst. Compression is permessage-deflate at flate level 1 with 15-bit windows; ews servers use `CompressionShared`. Servers run in a seeded shuffled order within each cell and get twenty warm-up rounds before timing.

## Uncompressed

| Size | Conns | Burst | ews | ews-batch | ews-drain | ews-hub | gws | gorilla | CPU/msg ews / ews-batch / ews-drain / ews-hub / gws / gorilla | allocs/op ews / ews-batch / ews-drain / ews-hub / gws / gorilla |
|---|---|---|---|---|---|---|---|---|---|---|
| 64 B | 128 | 1 | 1.73M msgs/s | 1.71M msgs/s | 1.64M msgs/s | 1.64M msgs/s | 1.69M msgs/s | 708k msgs/s | 2.4 µs / 2.4 µs / 2.4 µs / 2.4 µs / 2.4 µs / 3.0 µs | 2 / 4 / 2 / 2 / 259 (9 KB) / 15 (11 KB) |
| 64 B | 128 | 4 | 5.39M msgs/s | 6.62M msgs/s | 5.74M msgs/s | 5.68M msgs/s | 3.08M msgs/s | 739k msgs/s | 804 ns / 625 ns / 713 ns / 721 ns / 1.4 µs / 3.0 µs | 8 / 11 / 11 / 11 / 671 (28 KB) / 60 (44 KB) |
| 64 B | 128 | 20 | 14.11M msgs/s | 30.44M msgs/s | 26.65M msgs/s | 26.51M msgs/s | 4.43M msgs/s | 750k msgs/s | 351 ns / 141 ns / 157 ns / 156 ns / 1.1 µs / 2.9 µs | 40 (2 KB) / 43 (4 KB) / 47 (4 KB) / 47 (4 KB) / 2781 (127 KB) / 300 (221 KB) |
| 64 B | 128 | 128 | 20.25M msgs/s | 124.90M msgs/s | 110.61M msgs/s | 110.48M msgs/s | 5.34M msgs/s | 754k msgs/s | 279 ns / 42 ns / 46 ns / 45 ns / 975 ns / 2.9 µs | 256 (20 KB) / 259 (28 KB) / 264 (28 KB) / 264 (28 KB) / 17011 (796 KB) / 1920 (1418 KB) |
| 64 B | 1000 | 1 | 2.24M msgs/s | 2.19M msgs/s | 2.17M msgs/s | 2.18M msgs/s | 2.20M msgs/s | 746k msgs/s | 2.3 µs / 2.3 µs / 2.3 µs / 2.3 µs / 2.4 µs / 3.0 µs | 2 / 4 / 2 / 2 / 2003 (70 KB) / 15 (11 KB) |
| 64 B | 1000 | 4 | 4.42M msgs/s | 8.43M msgs/s | 6.08M msgs/s | 6.01M msgs/s | 3.53M msgs/s | 753k msgs/s | 1.2 µs / 596 ns / 830 ns / 837 ns / 1.4 µs / 2.9 µs | 8 / 11 / 14 (1 KB) / 12 (1 KB) / 7353 (266 KB) / 60 (44 KB) |
| 64 B | 1000 | 20 | 7.74M msgs/s | 38.93M msgs/s | 29.59M msgs/s | 29.48M msgs/s | 5.31M msgs/s | 752k msgs/s | 696 ns / 135 ns / 175 ns / 177 ns / 949 ns / 2.9 µs | 50 (9 KB) / 43 (4 KB) / 47 (4 KB) / 48 (4 KB) / 25534 (1069 KB) / 300 (221 KB) |
| 64 B | 1000 | 128 | 10.37M msgs/s | 153.86M msgs/s | 127.21M msgs/s | 126.19M msgs/s | 5.28M msgs/s | 754k msgs/s | 547 ns / 41 ns / 47 ns / 47 ns / 1.0 µs / 2.9 µs | 298 (55 KB) / 259 (28 KB) / 265 (28 KB) / 264 (28 KB) / 133450 (6141 KB) / 1920 (1418 KB) |
| 1 KiB | 128 | 1 | 1.69M msgs/s | 1.67M msgs/s | 1.60M msgs/s | 1.60M msgs/s | 1.66M msgs/s | 687k msgs/s | 2.5 µs / 2.5 µs / 2.5 µs / 2.5 µs / 2.5 µs / 3.1 µs | 2 (1 KB) / 4 (1 KB) / 2 (1 KB) / 2 (1 KB) / 259 (9 KB) / 15 (13 KB) |
| 1 KiB | 128 | 4 | 5.05M msgs/s | 5.94M msgs/s | 5.30M msgs/s | 5.27M msgs/s | 2.95M msgs/s | 714k msgs/s | 876 ns / 722 ns / 808 ns / 812 ns / 1.5 µs / 3.0 µs | 8 (4 KB) / 11 (9 KB) / 10 (7 KB) / 10 (7 KB) / 669 (28 KB) / 60 (52 KB) |
| 1 KiB | 128 | 20 | 12.81M msgs/s | 21.53M msgs/s | 19.57M msgs/s | 19.48M msgs/s | 4.25M msgs/s | 726k msgs/s | 404 ns / 229 ns / 245 ns / 245 ns / 1.2 µs / 3.0 µs | 40 (23 KB) / 43 (45 KB) / 48 (45 KB) / 48 (45 KB) / 2779 (127 KB) / 300 (263 KB) |
| 1 KiB | 128 | 128 | 20.55M msgs/s | 44.37M msgs/s | 43.33M msgs/s | 43.06M msgs/s | 4.95M msgs/s | 726k msgs/s | 298 ns / 135 ns / 138 ns / 138 ns / 1.1 µs / 3.0 µs | 256 (152 KB) / 259 (289 KB) / 265 (301 KB) / 266 (305 KB) / 16999 (797 KB) / 1921 (1686 KB) |
| 1 KiB | 1000 | 1 | 2.14M msgs/s | 2.13M msgs/s | 2.11M msgs/s | 2.11M msgs/s | 2.16M msgs/s | 728k msgs/s | 2.4 µs / 2.4 µs / 2.4 µs / 2.4 µs / 2.4 µs / 3.0 µs | 2 (1 KB) / 4 (1 KB) / 2 (1 KB) / 2 (1 KB) / 2003 (70 KB) / 15 (13 KB) |
| 1 KiB | 1000 | 4 | 4.41M msgs/s | 7.61M msgs/s | 5.67M msgs/s | 5.56M msgs/s | 3.41M msgs/s | 736k msgs/s | 1.2 µs / 684 ns / 918 ns / 934 ns / 1.5 µs / 3.0 µs | 8 (4 KB) / 11 (9 KB) / 14 (8 KB) / 14 (8 KB) / 7193 (262 KB) / 60 (52 KB) |
| 1 KiB | 1000 | 20 | 8.78M msgs/s | 27.71M msgs/s | 22.60M msgs/s | 22.61M msgs/s | 5.01M msgs/s | 732k msgs/s | 621 ns / 213 ns / 252 ns / 252 ns / 1.0 µs / 3.0 µs | 42 (25 KB) / 43 (45 KB) / 48 (45 KB) / 48 (45 KB) / 22968 (1009 KB) / 300 (263 KB) |
| 1 KiB | 1000 | 128 | 9.91M msgs/s | 27.60M msgs/s | 25.31M msgs/s | 24.94M msgs/s | 4.90M msgs/s | 736k msgs/s | 591 ns / 251 ns / 271 ns / 273 ns / 1.1 µs / 3.0 µs | 280 (190 KB) / 259 (289 KB) / 265 (294 KB) / 275 (304 KB) / 131924 (6107 KB) / 1920 (1686 KB) |

## Compressed with context takeover

| Size | Conns | Burst | ews | ews-batch | ews-drain | ews-hub | gws | CPU/msg ews / ews-batch / ews-drain / ews-hub / gws | allocs/op ews / ews-batch / ews-drain / ews-hub / gws |
|---|---|---|---|---|---|---|---|---|---|
| 64 B | 128 | 1 | 1.40M msgs/s | 1.40M msgs/s | 1.38M msgs/s | 1.37M msgs/s | 1.30M msgs/s | 3.1 µs / 3.1 µs / 3.1 µs / 3.1 µs / 3.5 µs | 4 (1 KB) / 8 (2 KB) / 4 (2 KB) / 4 (2 KB) / 259 (10 KB) |
| 64 B | 128 | 4 | 3.72M msgs/s | 4.35M msgs/s | 3.89M msgs/s | 3.89M msgs/s | 2.33M msgs/s | 1.3 µs / 1.1 µs / 1.2 µs / 1.2 µs / 2.1 µs | 16 (3 KB) / 24 (3 KB) / 22 (3 KB) / 22 (3 KB) / 661 (29 KB) |
| 64 B | 128 | 20 | 7.77M msgs/s | 10.79M msgs/s | 10.15M msgs/s | 10.04M msgs/s | 3.16M msgs/s | 776 ns / 553 ns / 592 ns / 600 ns / 1.7 µs | 80 (6 KB) / 91 (8 KB) / 104 (9 KB) / 105 (8 KB) / 2779 (127 KB) |
| 64 B | 128 | 128 | 11.98M msgs/s | 15.28M msgs/s | 15.52M msgs/s | 15.57M msgs/s | 3.63M msgs/s | 595 ns / 439 ns / 452 ns / 449 ns / 1.6 µs | 512 (36 KB) / 525 (49 KB) / 534 (50 KB) / 534 (49 KB) / 16990 (798 KB) |
| 64 B | 1000 | 1 | 1.81M msgs/s | 1.82M msgs/s | 1.81M msgs/s | 1.80M msgs/s | 1.55M msgs/s | 3.0 µs / 3.0 µs / 3.0 µs / 3.0 µs / 3.7 µs | 6 (70 KB) / 12 (83 KB) / 6 (74 KB) / 6 (79 KB) / 2004 (106 KB) |
| 64 B | 1000 | 4 | 2.96M msgs/s | 5.44M msgs/s | 4.13M msgs/s | 4.14M msgs/s | 2.49M msgs/s | 1.9 µs / 1.1 µs / 1.4 µs / 1.4 µs / 2.3 µs | 22 (163 KB) / 29 (98 KB) / 33 (120 KB) / 33 (116 KB) / 6012 (322 KB) |
| 64 B | 1000 | 20 | 4.08M msgs/s | 12.57M msgs/s | 10.55M msgs/s | 10.67M msgs/s | 3.58M msgs/s | 1.5 µs / 559 ns / 645 ns / 636 ns / 1.7 µs | 103 (24 KB) / 91 (10 KB) / 103 (13 KB) / 101 (15 KB) / 22193 (990 KB) |
| 64 B | 1000 | 128 | 5.06M msgs/s | 17.17M msgs/s | 16.69M msgs/s | 16.67M msgs/s | 3.64M msgs/s | 1.2 µs / 445 ns / 458 ns / 458 ns / 1.7 µs | 541 (67 KB) / 525 (47 KB) / 551 (54 KB) / 558 (54 KB) / 130833 (6086 KB) |
| 1 KiB | 128 | 1 | 1.32M msgs/s | 1.31M msgs/s | 1.28M msgs/s | 1.28M msgs/s | 1.24M msgs/s | 3.4 µs / 3.4 µs / 3.4 µs / 3.4 µs / 3.8 µs | 4 (2 KB) / 8 (2 KB) / 4 (2 KB) / 4 (1 KB) / 259 (9 KB) |
| 1 KiB | 128 | 4 | 3.12M msgs/s | 3.66M msgs/s | 3.22M msgs/s | 3.21M msgs/s | 2.21M msgs/s | 1.6 µs / 1.4 µs / 1.5 µs / 1.5 µs / 2.3 µs | 16 (5 KB) / 24 (5 KB) / 22 (5 KB) / 22 (6 KB) / 662 (28 KB) |
| 1 KiB | 128 | 20 | 5.76M msgs/s | 7.79M msgs/s | 7.09M msgs/s | 7.09M msgs/s | 2.97M msgs/s | 1.1 µs / 801 ns / 893 ns / 893 ns / 1.9 µs | 80 (26 KB) / 91 (31 KB) / 102 (29 KB) / 102 (30 KB) / 2792 (128 KB) |
| 1 KiB | 128 | 128 | 8.30M msgs/s | 10.02M msgs/s | 10.22M msgs/s | 10.29M msgs/s | 3.33M msgs/s | 875 ns / 652 ns / 668 ns / 685 ns / 1.8 µs | 513 (175 KB) / 523 (200 KB) / 532 (184 KB) / 537 (192 KB) / 17015 (803 KB) |
| 1 KiB | 1000 | 1 | 1.55M msgs/s | 1.56M msgs/s | 1.54M msgs/s | 1.53M msgs/s | 1.37M msgs/s | 3.5 µs / 3.5 µs / 3.5 µs / 3.5 µs / 4.4 µs | 4 (39 KB) / 8 (38 KB) / 4 (42 KB) / 4 (39 KB) / 2003 (70 KB) |
| 1 KiB | 1000 | 4 | 2.23M msgs/s | 4.00M msgs/s | 2.88M msgs/s | 2.87M msgs/s | 2.24M msgs/s | 2.5 µs / 1.5 µs / 2.0 µs / 2.0 µs / 2.7 µs | 17 (6 KB) / 24 (7 KB) / 30 (6 KB) / 32 (7 KB) / 5793 (229 KB) |
| 1 KiB | 1000 | 20 | 3.53M msgs/s | 8.04M msgs/s | 6.46M msgs/s | 6.46M msgs/s | 3.16M msgs/s | 1.8 µs / 905 ns / 1.0 µs / 1.1 µs / 2.0 µs | 91 (31 KB) / 91 (28 KB) / 101 (32 KB) / 100 (28 KB) / 22053 (987 KB) |
| 1 KiB | 1000 | 128 | 4.75M msgs/s | 11.49M msgs/s | 10.73M msgs/s | 10.39M msgs/s | 3.29M msgs/s | 1.4 µs / 662 ns / 714 ns / 736 ns / 1.9 µs | 534 (183 KB) / 523 (176 KB) / 534 (177 KB) / 572 (184 KB) / 130840 (6104 KB) |

## Compressed without context takeover

| Size | Conns | Burst | ews | ews-batch | ews-drain | ews-hub | gws | gorilla | CPU/msg ews / ews-batch / ews-drain / ews-hub / gws / gorilla | allocs/op ews / ews-batch / ews-drain / ews-hub / gws / gorilla |
|---|---|---|---|---|---|---|---|---|---|---|
| 64 B | 128 | 1 | 1.55M msgs/s | 1.56M msgs/s | 1.51M msgs/s | 1.52M msgs/s | 1.56M msgs/s | 697k msgs/s | 2.6 µs / 2.6 µs / 2.6 µs / 2.6 µs / 2.6 µs / 3.1 µs | 4 / 8 / 4 / 4 / 259 (9 KB) / 18 (11 KB) |
| 64 B | 128 | 4 | 4.63M msgs/s | 5.67M msgs/s | 4.96M msgs/s | 4.91M msgs/s | 2.92M msgs/s | 725k msgs/s | 895 ns / 738 ns / 817 ns / 825 ns / 1.5 µs / 3.1 µs | 16 (1 KB) / 24 (1 KB) / 23 (1 KB) / 23 (1 KB) / 667 (28 KB) / 72 (45 KB) |
| 64 B | 128 | 20 | 10.53M msgs/s | 19.75M msgs/s | 18.09M msgs/s | 18.04M msgs/s | 4.21M msgs/s | 734k msgs/s | 495 ns / 234 ns / 254 ns / 254 ns / 1.2 µs / 3.1 µs | 80 (5 KB) / 91 (7 KB) / 104 (8 KB) / 104 (9 KB) / 2789 (128 KB) / 360 (248 KB) |
| 64 B | 128 | 128 | 14.40M msgs/s | 40.48M msgs/s | 41.35M msgs/s | 41.28M msgs/s | 4.94M msgs/s | 737k msgs/s | 419 ns / 131 ns / 145 ns / 145 ns / 1.1 µs / 3.1 µs | 512 (34 KB) / 525 (62 KB) / 540 (61 KB) / 540 (56 KB) / 17018 (801 KB) / 2312 (1819 KB) |
| 64 B | 1000 | 1 | 2.08M msgs/s | 2.08M msgs/s | 2.08M msgs/s | 2.08M msgs/s | 2.08M msgs/s | 741k msgs/s | 2.5 µs / 2.5 µs / 2.5 µs / 2.5 µs / 2.5 µs / 3.1 µs | 4 / 8 / 4 / 4 / 2003 (70 KB) / 18 (16 KB) |
| 64 B | 1000 | 4 | 3.70M msgs/s | 7.72M msgs/s | 5.46M msgs/s | 5.44M msgs/s | 3.36M msgs/s | 744k msgs/s | 1.4 µs / 700 ns / 977 ns / 975 ns / 1.6 µs / 3.1 µs | 16 (1 KB) / 24 (2 KB) / 29 (1 KB) / 28 (1 KB) / 7569 (272 KB) / 72 (73 KB) |
| 64 B | 1000 | 20 | 5.80M msgs/s | 27.24M msgs/s | 21.77M msgs/s | 21.75M msgs/s | 5.02M msgs/s | 746k msgs/s | 963 ns / 222 ns / 271 ns / 271 ns / 1.0 µs / 3.0 µs | 89 (8 KB) / 91 (9 KB) / 100 (7 KB) / 101 (8 KB) / 25131 (1060 KB) / 360 (241 KB) |
| 64 B | 1000 | 128 | 7.44M msgs/s | 55.97M msgs/s | 53.07M msgs/s | 52.92M msgs/s | 5.07M msgs/s | 748k msgs/s | 781 ns / 126 ns / 133 ns / 133 ns / 1.1 µs / 3.0 µs | 561 (88 KB) / 525 (47 KB) / 537 (50 KB) / 546 (52 KB) / 133429 (6153 KB) / 2304 (1431 KB) |
| 1 KiB | 128 | 1 | 1.48M msgs/s | 1.47M msgs/s | 1.45M msgs/s | 1.44M msgs/s | 1.48M msgs/s | 682k msgs/s | 2.8 µs / 2.8 µs / 2.8 µs / 2.8 µs / 2.8 µs / 3.3 µs | 4 (1 KB) / 8 (1 KB) / 4 (1 KB) / 4 (1 KB) / 259 (9 KB) / 18 (13 KB) |
| 1 KiB | 128 | 4 | 4.11M msgs/s | 4.87M msgs/s | 4.32M msgs/s | 4.29M msgs/s | 2.73M msgs/s | 713k msgs/s | 1.1 µs / 922 ns / 1.0 µs / 1.0 µs / 1.7 µs / 3.2 µs | 16 (5 KB) / 24 (5 KB) / 22 (6 KB) / 22 (5 KB) / 668 (28 KB) / 72 (50 KB) |
| 1 KiB | 128 | 20 | 8.71M msgs/s | 13.01M msgs/s | 12.01M msgs/s | 11.98M msgs/s | 3.80M msgs/s | 722k msgs/s | 656 ns / 415 ns / 461 ns / 463 ns / 1.4 µs / 3.2 µs | 80 (27 KB) / 91 (33 KB) / 106 (34 KB) / 105 (30 KB) / 2801 (129 KB) / 360 (269 KB) |
| 1 KiB | 128 | 128 | 12.98M msgs/s | 18.66M msgs/s | 19.54M msgs/s | 20.21M msgs/s | 4.31M msgs/s | 726k msgs/s | 518 ns / 308 ns / 324 ns / 328 ns / 1.3 µs / 3.2 µs | 513 (185 KB) / 524 (225 KB) / 533 (225 KB) / 541 (227 KB) / 17032 (816 KB) / 2317 (2209 KB) |
| 1 KiB | 1000 | 1 | 1.99M msgs/s | 1.98M msgs/s | 1.97M msgs/s | 1.97M msgs/s | 1.98M msgs/s | 736k msgs/s | 2.7 µs / 2.7 µs / 2.7 µs / 2.7 µs / 2.7 µs / 3.1 µs | 4 (1 KB) / 8 (1 KB) / 4 (1 KB) / 4 (2 KB) / 2003 (70 KB) / 18 (23 KB) |
| 1 KiB | 1000 | 4 | 3.30M msgs/s | 6.50M msgs/s | 4.80M msgs/s | 4.82M msgs/s | 3.16M msgs/s | 740k msgs/s | 1.7 µs / 885 ns / 1.2 µs / 1.2 µs / 1.7 µs / 3.1 µs | 16 (5 KB) / 24 (5 KB) / 28 (6 KB) / 29 (6 KB) / 7683 (275 KB) / 72 (60 KB) |
| 1 KiB | 1000 | 20 | 5.04M msgs/s | 16.82M msgs/s | 14.43M msgs/s | 14.44M msgs/s | 4.40M msgs/s | 749k msgs/s | 1.2 µs / 402 ns / 454 ns / 452 ns / 1.3 µs / 3.1 µs | 107 (41 KB) / 91 (31 KB) / 106 (30 KB) / 102 (29 KB) / 26487 (1105 KB) / 360 (244 KB) |
| 1 KiB | 1000 | 128 | 6.27M msgs/s | 24.69M msgs/s | 24.15M msgs/s | 23.84M msgs/s | 4.54M msgs/s | 748k msgs/s | 978 ns / 298 ns / 305 ns / 314 ns / 1.3 µs / 3.1 µs | 529 (187 KB) / 524 (211 KB) / 542 (186 KB) / 540 (182 KB) / 133433 (6192 KB) / 2304 (1563 KB) |

## Reading the numbers

- A burst of one is a plain broadcast, and the asynchronous servers tie there uncompressed and without takeover; the batch costs nothing over `SendPrepared`, and the drain loop's channel hop costs a few percent.
- Sent per message, a queue's writer has usually sent one message before the next reaches it, so most messages are a write of their own and a read on the client; the more connections the publisher walks between messages, the less of a burst each writer finds waiting, which is why per-message sends get slower from 128 to 1000 connections. A batch is one queue operation and one write per client for the whole burst, so its lead grows with both the burst and the connection count: uncompressed it is 1.2 to 6.2 times at 128 connections and 1.7 to 15 times at 1000. Per-message sends to 1000 connections are the timing-sensitive column: in the previous run, with the servers in a different order, they read 8 to 32 percent slower and the lead reached 19 times, while the batch columns moved under 5 percent. 1 KiB bursts to 1000 clients level off near 28M messages per second, about 28 GB/s, from a burst of 20 on, with six to seven of the eight threads busy.
- Compressed, each message is still compressed once and inflated by every client, and that work does not shrink with batching, so the lead narrows: 1.2 to 3.4 times with takeover and up to 7.5 times without. With takeover a batch of 20 or more costs 2 to 4 times less CPU per message than gws.
- `ews-drain` builds its batches from what has already arrived, so with four publishers racing one sender its batches come out smaller than the burst, about two messages for a burst of four and ten for a burst of twenty, and it trails a batch of the whole burst by up to 30 percent there. It still beats sending per message at every burst above one, by up to 12 times, and it is the shape for a hub whose bursts are not known in advance.
- `ews-hub` packages that loop, and `examples/broadcast` uses it. It reads within 3 percent of `ews-drain` in every cell, a median of 0.3 percent below it, on the same CPU per message.
- gws has no batch send; a longer burst only shares the wait for the clients, and it levels off near 5M messages per second uncompressed. gorilla's synchronous loop is flat at 0.7M to 0.75M throughout.

