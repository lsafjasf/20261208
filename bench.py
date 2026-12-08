"""Steady-state throughput benchmark: durable mode vs naive baseline.

Acceptance: durable events/sec >= 85% of naive events/sec.
"""

import argparse
import shutil
import signal
import tempfile
import threading
import time

from harness import Client, free_port, start_server, wait_ready

PAYLOAD_PAD = "x" * 128


def run_load(port, clients, batch_size, duration):
    counters = [0] * clients

    def worker(index):
        client = Client(port)
        seq = 0
        end = time.monotonic() + duration
        while time.monotonic() < end:
            lines = []
            for _ in range(batch_size):
                seq += 1
                lines.append("w%d-%d|%s" % (index, seq, PAYLOAD_PAD))
            client.post_batch(lines)
            counters[index] += batch_size
        client.conn.close()

    threads = [
        threading.Thread(target=worker, args=(i,)) for i in range(clients)
    ]
    start = time.monotonic()
    for thread in threads:
        thread.start()
    for thread in threads:
        thread.join()
    elapsed = time.monotonic() - start
    return sum(counters) / elapsed


def measure(mode, clients, batch_size, duration, warmup):
    directory = tempfile.mkdtemp(prefix="bench-%s-" % mode)
    port = free_port()
    proc = start_server(directory, port, mode=mode)
    try:
        wait_ready(port)
        run_load(port, clients, batch_size, warmup)
        return run_load(port, clients, batch_size, duration)
    finally:
        proc.send_signal(signal.SIGKILL)
        proc.wait()
        proc._log_file.close()
        shutil.rmtree(directory, ignore_errors=True)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--clients", type=int, default=8)
    parser.add_argument("--batch", type=int, default=50)
    parser.add_argument("--duration", type=float, default=8.0)
    parser.add_argument("--warmup", type=float, default=2.0)
    parser.add_argument("--threshold", type=float, default=0.85)
    args = parser.parse_args()
    naive = measure("naive", args.clients, args.batch, args.duration, args.warmup)
    print("naive  (baseline): %10.0f events/s" % naive)
    durable = measure("durable", args.clients, args.batch, args.duration, args.warmup)
    print("durable (patched): %10.0f events/s" % durable)
    ratio = durable / naive if naive else 0.0
    print("ratio: %.1f%% (required >= %.0f%%)" % (ratio * 100, args.threshold * 100))
    if ratio < args.threshold:
        print("FAIL: durable throughput below threshold")
        raise SystemExit(1)
    print("PASS")


if __name__ == "__main__":
    main()
