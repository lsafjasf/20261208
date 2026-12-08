"""Event service with group-commit durability.

Modes:
- durable: a batch is acknowledged only after it is fsynced to the WAL.
- naive:   batches are written to the OS but never fsynced before the ack
           (reproduces the original "acknowledged but lost" behaviour and
           serves as the throughput baseline).

Endpoints:
- POST /events          newline-delimited events; 200 means durable (durable mode)
- GET  /events          streams all stored events as NDJSON, connection-close delimited
- GET  /healthz         liveness/readiness probe (only up after recovery)
- GET  /debug/durable   active segment + fsynced offset, used by the chaos harness
"""

import argparse
import json
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from wal import WAL


class _Ticket:
    __slots__ = ("event", "error")

    def __init__(self):
        self.event = threading.Event()
        self.error = None


class Batcher:
    """Group-commit flusher with bounded memory and backpressure."""

    def __init__(
        self,
        wal,
        sync=True,
        linger_s=0.002,
        max_batch_bytes=4 * 1024 * 1024,
        max_pending_bytes=32 * 1024 * 1024,
    ):
        self._wal = wal
        self._sync = sync
        self._linger = linger_s
        self._max_batch = max_batch_bytes
        self._max_pending = max_pending_bytes
        self._cond = threading.Condition()
        self._pending = []
        self._pending_bytes = 0
        threading.Thread(target=self._run, name="flusher", daemon=True).start()

    def submit(self, payload):
        ticket = _Ticket()
        with self._cond:
            while self._pending_bytes >= self._max_pending:
                self._cond.wait()
            was_empty = not self._pending
            self._pending.append((payload, ticket))
            self._pending_bytes += len(payload)
            if was_empty or self._pending_bytes >= self._max_batch:
                self._cond.notify_all()
        ticket.event.wait()
        if ticket.error is not None:
            raise ticket.error

    def _run(self):
        while True:
            with self._cond:
                while not self._pending:
                    self._cond.wait()
                self._cond.wait(timeout=self._linger)
                batch = self._pending
                self._pending = []
                self._pending_bytes = 0
                self._cond.notify_all()
            error = None
            try:
                self._wal.append_batch([p for p, _ in batch], sync=self._sync)
            except Exception as exc:  # noqa: BLE001
                error = exc
            for _, ticket in batch:
                ticket.error = error
                ticket.event.set()


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    server_version = "wal-server/1.0"

    def log_message(self, *args):
        pass

    def _respond(self, code, body=b"", content_type="text/plain"):
        self.send_response(code)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        if body:
            self.wfile.write(body)

    def do_GET(self):
        if self.path == "/healthz":
            self._respond(200, b"ok\n")
        elif self.path == "/events":
            self.send_response(200)
            self.send_header("Content-Type", "application/x-ndjson")
            self.send_header("Connection", "close")
            self.end_headers()
            self.close_connection = True
            for payload in self.server.wal.iter_payloads():
                self.wfile.write(payload + b"\n")
        elif self.path == "/debug/durable":
            body = json.dumps(self.server.wal.debug_state()).encode()
            self._respond(200, body, "application/json")
        else:
            self._respond(404, b"not found\n")

    def do_POST(self):
        if self.path != "/events":
            self._respond(404, b"not found\n")
            return
        try:
            length = int(self.headers.get("Content-Length", ""))
        except ValueError:
            self._respond(411, b"missing length\n")
            return
        body = self.rfile.read(length)
        try:
            for line in body.split(b"\n"):
                if line:
                    self.server.batcher.submit(line)
        except Exception as exc:  # noqa: BLE001
            self._respond(500, ("error: %s\n" % exc).encode())
            return
        self._respond(200, b"ok\n")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--port", type=int, default=8734)
    parser.add_argument("--dir", required=True)
    parser.add_argument("--mode", choices=["durable", "naive"], default="durable")
    parser.add_argument("--segment-bytes", type=int, default=64 * 1024 * 1024)
    parser.add_argument("--linger-ms", type=float, default=2.0)
    args = parser.parse_args()

    wal = WAL(args.dir, segment_bytes=args.segment_bytes)
    server = ThreadingHTTPServer(("127.0.0.1", args.port), Handler)
    server.daemon_threads = True
    server.wal = wal
    server.batcher = Batcher(
        wal,
        sync=(args.mode == "durable"),
        linger_s=args.linger_ms / 1000.0,
    )
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass


if __name__ == "__main__":
    main()
