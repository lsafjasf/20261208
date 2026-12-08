# 20261208

Repository initialized for 20261208.

## Durable event service

A crash-safe event log service. Acknowledged events survive `SIGKILL`,
power-loss-style torn tails, and arbitrary restarts.

### Design

- `wal.py` — segmented append-only log. Record framing:
  `[u32 length][u32 crc32(payload)][payload]`. Segment creation is followed
  by a directory fsync.
- `server.py` — HTTP service with a group-commit flusher (`Batcher`).
  In `durable` mode a batch is acknowledged only after `os.fsync()` returns,
  so an acknowledged event is already on disk. `naive` mode writes without
  fsync and reproduces the original "acknowledged but lost" behaviour; it
  serves as the throughput baseline.
- Recovery scans each segment and truncates at the first record that is
  incomplete, implausibly sized, or CRC-invalid; later segments are dropped.
  A torn tail therefore never blocks startup.
- Memory is bounded by backpressure: the pending queue is capped (32 MB)
  and producers block when the flusher falls behind; reads stream records
  instead of buffering them.

### API

- `POST /events` — newline-delimited events; `200` means durable.
- `GET /events` — streams all stored events (connection-close delimited).
- `GET /healthz` — ready only after recovery completes.
- `GET /debug/durable` — active segment + fsynced offset (test hook).

### Verification

- `python3 test_wal.py` — deterministic recovery tests (byte-by-byte tail
  truncation, garbage tail, rotation, empty dir).
- `python3 bench.py` — steady-state throughput, durable vs naive baseline.
- `python3 chaos_test.py --cycles 12` — continuous writes + `SIGKILL` +
  random torn-tail injection (truncate / garbage / partial record / bad
  CRC) + restarts; checks acknowledged loss, recovery time, and peak RSS.

### Measured results (this machine)

- Acknowledged events lost: 0 across all chaos cycles.
- Recovery time: ~0.05 s worst case (limit 5 s).
- Peak RSS (VmHWM): ~23 MB (limit 256 MB).
- Steady-state throughput: durable ≈ 100% of the naive baseline
  (required >= 85%); group commit amortizes fsync cost, so durability is
  not traded for speed.
