"""Shared helpers for the benchmark and chaos harnesses."""

import http.client
import json
import os
import socket
import subprocess
import sys
import time

HERE = os.path.dirname(os.path.abspath(__file__))
SERVER = os.path.join(HERE, "server.py")


def free_port():
    sock = socket.socket()
    sock.bind(("127.0.0.1", 0))
    port = sock.getsockname()[1]
    sock.close()
    return port


def start_server(directory, port, mode="durable", segment_bytes=64 * 1024 * 1024,
                 linger_ms=2.0, log_path=None):
    log = open(log_path or os.path.join(directory, "server.stderr.log"), "ab")
    proc = subprocess.Popen(
        [
            sys.executable, SERVER,
            "--dir", directory,
            "--port", str(port),
            "--mode", mode,
            "--segment-bytes", str(segment_bytes),
            "--linger-ms", str(linger_ms),
        ],
        stdout=log,
        stderr=log,
    )
    proc._log_file = log
    return proc


def wait_ready(port, timeout=5.0):
    """Poll /healthz; returns seconds until the server first answers."""
    start = time.monotonic()
    deadline = start + timeout
    while True:
        try:
            conn = http.client.HTTPConnection("127.0.0.1", port, timeout=0.5)
            conn.request("GET", "/healthz")
            resp = conn.getresponse()
            resp.read()
            conn.close()
            if resp.status == 200:
                return time.monotonic() - start
        except OSError:
            pass
        if time.monotonic() > deadline:
            raise TimeoutError("server not ready within %.1fs" % timeout)
        time.sleep(0.005)


class Client:
    def __init__(self, port):
        self.port = port
        self.conn = self._connect()

    def _connect(self):
        return http.client.HTTPConnection("127.0.0.1", self.port, timeout=30)

    def reconnect(self):
        try:
            self.conn.close()
        except OSError:
            pass
        self.conn = self._connect()

    def post_batch(self, lines):
        body = "\n".join(lines).encode()
        self.conn.request("POST", "/events", body,
                          {"Content-Length": str(len(body))})
        resp = self.conn.getresponse()
        resp.read()
        if resp.status != 200:
            raise RuntimeError("POST /events -> %s" % resp.status)

    def dump_lines(self):
        conn = self._connect()
        conn.request("GET", "/events")
        resp = conn.getresponse()
        if resp.status != 200:
            raise RuntimeError("GET /events -> %s" % resp.status)
        data = resp.read()
        conn.close()
        return [line for line in data.split(b"\n") if line]

    def durable_state(self):
        conn = self._connect()
        conn.request("GET", "/debug/durable")
        resp = conn.getresponse()
        body = resp.read()
        conn.close()
        return json.loads(body)


def peak_rss_bytes(pid):
    """VmHWM (peak RSS) of a live process, or None once it exits."""
    try:
        with open("/proc/%d/status" % pid) as handle:
            for line in handle:
                if line.startswith("VmHWM:"):
                    return int(line.split()[1]) * 1024
    except (FileNotFoundError, ProcessLookupError):
        pass
    return None
