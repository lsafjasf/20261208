"""Chaos test: continuous writes + SIGKILL + random truncation + restarts.

Acceptance:
- 0 acknowledged events lost across all cycles
- recovery (process start -> /healthz 200) <= 5s every cycle
- peak RSS (VmHWM) <= 256 MB

Truncation model: after SIGKILL the active segment is truncated to a random
offset in [durable_offset, file_size], where durable_offset is the fsynced
prefix reported by the server just before the kill. This faithfully
simulates power-loss torn writes: acknowledged (fsynced) data is never
removed by the fault injector, while any un-fsynced tail may be lost or
torn at any byte boundary.
"""

import argparse
import os
import random
import shutil
import signal
import struct
import tempfile
import threading
import time

from harness import (
    Client,
    free_port,
    peak_rss_bytes,
    start_server,
    wait_ready,
)

PAD = "y" * 160
RSS_LIMIT = 256 * 1024 * 1024
RECOVERY_LIMIT = 5.0


class WriterPool:
    def __init__(self, port, writers, batch_size):
        self.port = port
        self.writers = writers
        self.batch_size = batch_size
        self.acked = set()
        self.lock = threading.Lock()
        self.stop = threading.Event()
        self.threads = []

    def _run(self, index):
        client = Client(self.port)
        seq = 0
        while not self.stop.is_set():
            lines = []
            for _ in range(self.batch_size):
                seq += 1
                lines.append("w%d-%d|%s" % (index, seq, PAD))
            try:
                client.post_batch(lines)
            except Exception:  # noqa: BLE001
                time.sleep(0.05)
                try:
                    client.reconnect()
                except Exception:  # noqa: BLE001
                    time.sleep(0.1)
                continue
            with self.lock:
                self.acked.update(line.split("|", 1)[0] for line in lines)

    def start(self):
        self.stop.clear()
        self.threads = [
            threading.Thread(target=self._run, args=(i,), daemon=True)
            for i in range(self.writers)
        ]
        for thread in self.threads:
            thread.start()

    def snapshot_acked(self):
        with self.lock:
            return set(self.acked)

    def halt(self):
        self.stop.set()
        for thread in self.threads:
            thread.join()


def inject_torn_tail(path, min_offset):
    """Simulate a torn write beyond the fsynced prefix.

    Returns a description of the injected fault. Never touches bytes below
    min_offset (the fsynced, acknowledged region).
    """
    size = os.path.getsize(path)
    fault = random.choice(["truncate", "garbage", "partial", "badcrc", "none"])
    if fault == "truncate" and size > min_offset:
        target = random.randint(min_offset, size)
        with open(path, "r+b") as handle:
            handle.truncate(target)
        return "truncate@%d" % target
    if fault == "garbage":
        with open(path, "ab") as handle:
            handle.write(os.urandom(random.randint(1, 3000)))
        return "garbage"
    if fault == "partial":
        with open(path, "ab") as handle:
            handle.write(struct.pack("<II", 500, 12345))
            handle.write(os.urandom(random.randint(0, 200)))
        return "partial-record"
    if fault == "badcrc":
        payload = os.urandom(64)
        with open(path, "ab") as handle:
            handle.write(struct.pack("<II", len(payload), 0xDEADBEEF))
            handle.write(payload)
        return "bad-crc"
    return "none"


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--cycles", type=int, default=8)
    parser.add_argument("--writers", type=int, default=4)
    parser.add_argument("--batch", type=int, default=20)
    parser.add_argument("--segment-bytes", type=int, default=512 * 1024)
    parser.add_argument("--seed", type=int, default=None)
    args = parser.parse_args()
    if args.seed is not None:
        random.seed(args.seed)

    directory = tempfile.mkdtemp(prefix="chaos-")
    port = free_port()
    pool = WriterPool(port, args.writers, args.batch)
    required = set()
    peak_rss = 0
    max_recovery = 0.0
    rss_stop = threading.Event()

    proc = start_server(directory, port, mode="durable",
                        segment_bytes=args.segment_bytes)

    def rss_monitor():
        nonlocal peak_rss
        while not rss_stop.is_set():
            value = peak_rss_bytes(proc.pid)
            if value:
                peak_rss = max(peak_rss, value)
            time.sleep(0.05)

    monitor = threading.Thread(target=rss_monitor, daemon=True)
    monitor.start()

    try:
        wait_ready(port)
        pool.start()
        for cycle in range(1, args.cycles + 1):
            time.sleep(random.uniform(0.8, 1.6))
            # Order matters: snapshot acked ids first, then read the fsynced
            # offset; every id in the snapshot is then guaranteed to live at
            # or below durable_offset.
            snapshot = pool.snapshot_acked()
            state = Client(port).durable_state()
            required |= snapshot

            proc.send_signal(signal.SIGKILL)
            proc.wait()

            fault = "none"
            if random.random() < 0.9:
                seg_path = os.path.join(directory, state["segment"])
                fault = inject_torn_tail(seg_path, state["durable_offset"])

            started = time.monotonic()
            proc = start_server(directory, port, mode="durable",
                                segment_bytes=args.segment_bytes)
            try:
                wait_ready(port, timeout=RECOVERY_LIMIT)
            except TimeoutError:
                print("FAIL: cycle %d recovery exceeded %.1fs"
                      % (cycle, RECOVERY_LIMIT))
                raise SystemExit(1)
            recovery = time.monotonic() - started
            max_recovery = max(max_recovery, recovery)

            present = set(
                line.split(b"|", 1)[0].decode()
                for line in Client(port).dump_lines()
            )
            missing = required - present
            if missing:
                print("FAIL: cycle %d lost %d acknowledged events, e.g. %s"
                      % (cycle, len(missing), sorted(missing)[:5]))
                raise SystemExit(1)
            print("cycle %d: ok (acked=%d, fault=%s, recovery=%.3fs)"
                  % (cycle, len(required), fault, recovery))

        pool.halt()
        present = set(
            line.split(b"|", 1)[0].decode()
            for line in Client(port).dump_lines()
        )
        missing = required - present
        if missing:
            print("FAIL: final check lost %d acknowledged events" % len(missing))
            raise SystemExit(1)
    finally:
        rss_stop.set()
        pool.halt()
        if proc.poll() is None:
            proc.send_signal(signal.SIGKILL)
            proc.wait()
        proc._log_file.close()
        if os.environ.get("CHAOS_KEEP_DIR"):
            print("data dir kept at %s" % directory)
        else:
            shutil.rmtree(directory, ignore_errors=True)

    print("---")
    print("acknowledged events verified present: %d" % len(required))
    print("acknowledged loss: 0")
    print("max recovery time: %.3fs (limit %.1fs)" % (max_recovery, RECOVERY_LIMIT))
    print("peak RSS: %.1f MB (limit 256 MB)" % (peak_rss / 1024 / 1024))
    if max_recovery > RECOVERY_LIMIT:
        print("FAIL: recovery too slow")
        raise SystemExit(1)
    if peak_rss > RSS_LIMIT:
        print("FAIL: RSS limit exceeded")
        raise SystemExit(1)
    print("PASS")


if __name__ == "__main__":
    main()
