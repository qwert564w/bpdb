# bpdb

Embedded, crash-safe key-value storage engine in Go: **B+ tree + write-ahead log + MVCC**.

> Status: early development. Milestone M0 (slotted page) is done.

## Why

A from-scratch storage engine built to explore the hard parts of databases:
on-disk formats, crash recovery, concurrent tree access, and buffer management.
Design tradeoffs are documented in [docs/DESIGN.md](docs/DESIGN.md).

## Architecture

```
API: Get / Put / Delete / Scan / Txn
        |
   Transaction layer (MVCC snapshots)
        |
   B+ tree  <->  Buffer pool (LRU-K, pin/unpin)
        |              |
        |         Pager (4KB pages, CRC32C)
        |              |
   WAL (append-only, group commit)
        |
   Data file + double-buffered meta page
```

## Roadmap

- [x] M0 Slotted page with checksums, model-based tests
- [ ] M1 In-memory B+ tree, property tests vs. `map`
- [ ] M2 Pager, buffer pool, persistent file, meta pages
- [ ] M3 WAL, checkpoint, ARIES-lite recovery, kill -9 crash tests
- [ ] M4 Latch crabbing, stress tests under `-race`
- [ ] M5 MVCC snapshot isolation, version GC
- [ ] M6 Benchmarks vs. BoltDB / BadgerDB / SQLite, fuzzing, Prometheus metrics

## Development

```
make test    # unit tests with -race
make bench   # benchmarks
```

## License

MIT
