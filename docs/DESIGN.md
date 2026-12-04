# Design

## Disk format
- 4 KiB pages. Header: `checksum(CRC32C) | LSN | type | nslots | freeEnd`.
- Slotted pages: slot array grows from the front, cells from the back.
- Leaves linked via next/prev pointers for range scans.
- Two alternating meta pages hold root pointer and version; the newer valid one wins.

## WAL
Record: `LSN | txID | type | pageID | payload | CRC`.
Rule: log is durable before the dirty page it describes. Group commit batches fsyncs.

## Concurrency
Latch crabbing on the tree; release the parent once the child is "safe" (cannot split/merge).
Future: optimistic latching / B-link tree. Readers use MVCC snapshots and never block writers.

## Recovery
ARIES-lite: analysis, redo (skip if page LSN >= record LSN), undo of uncommitted transactions.
Torn writes are detected by page checksum and repaired from full-page images in the WAL.

## Failure policy
Any I/O error moves the engine into a failed state; no silent continuation.
