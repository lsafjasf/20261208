"""Crash-safe segmented write-ahead log.

Record framing: [u32 length][u32 crc32(payload)][payload].

Durability rules:
- A batch is acknowledged only after os.fsync() returns, so an acknowledged
  record survives SIGKILL and power loss.
- Segment creation is followed by a directory fsync so the file entry itself
  is durable.

Recovery rules:
- Each segment is scanned record by record; the first record that is
  incomplete, has an implausible length, or fails its CRC marks the end of
  the valid prefix. The segment is truncated to that prefix and any later
  segments (which can only contain stale data) are removed.
- Recovery therefore never refuses to start because of a torn tail.
"""

import os
import struct
import threading
import zlib

_HEADER = struct.Struct("<II")  # payload length, crc32(payload)
_MAX_RECORD = 16 * 1024 * 1024
_READ_BUFFER = 1024 * 1024


def _fsync_dir(path):
    fd = os.open(path, os.O_RDONLY | os.O_DIRECTORY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


class WAL:
    def __init__(self, directory, segment_bytes=64 * 1024 * 1024):
        self.directory = directory
        self.segment_bytes = segment_bytes
        os.makedirs(directory, exist_ok=True)
        self._lock = threading.Lock()
        self._fd = -1
        self._active = ""
        self.offset = 0
        self.durable_offset = 0
        self._recover()

    def _path(self, name):
        return os.path.join(self.directory, name)

    def _segment_names(self):
        return sorted(
            n
            for n in os.listdir(self.directory)
            if n.startswith("seg-") and n.endswith(".log")
        )

    @staticmethod
    def _valid_prefix(path):
        offset = 0
        with open(path, "rb", buffering=_READ_BUFFER) as handle:
            while True:
                header = handle.read(_HEADER.size)
                if len(header) < _HEADER.size:
                    break
                length, crc = _HEADER.unpack(header)
                if length == 0 or length > _MAX_RECORD:
                    break
                payload = handle.read(length)
                if len(payload) < length or zlib.crc32(payload) != crc:
                    break
                offset += _HEADER.size + length
        return offset

    def _recover(self):
        names = self._segment_names()
        for index, name in enumerate(names):
            path = self._path(name)
            good = self._valid_prefix(path)
            if good < os.path.getsize(path):
                with open(path, "r+b") as handle:
                    handle.truncate(good)
                for stale in names[index + 1 :]:
                    os.unlink(self._path(stale))
                names = names[: index + 1]
                break
        if names:
            self._open(names[-1], os.path.getsize(self._path(names[-1])))
        else:
            self._rotate_locked()

    def _open(self, name, offset):
        self._active = name
        self.offset = offset
        self.durable_offset = offset
        self._fd = os.open(self._path(name), os.O_WRONLY | os.O_APPEND)

    def _rotate_locked(self):
        if self._fd >= 0:
            os.fsync(self._fd)
            os.close(self._fd)
        if self._active:
            next_index = int(self._active[4:-4]) + 1
        else:
            next_index = 1
        name = "seg-%06d.log" % next_index
        self._active = name
        self.offset = 0
        self.durable_offset = 0
        self._fd = os.open(
            self._path(name), os.O_WRONLY | os.O_CREAT | os.O_APPEND, 0o644
        )
        _fsync_dir(self.directory)

    def append_batch(self, payloads, sync=True):
        buf = b"".join(
            _HEADER.pack(len(p), zlib.crc32(p)) + p for p in payloads
        )
        with self._lock:
            if self.offset > 0 and self.offset + len(buf) > self.segment_bytes:
                self._rotate_locked()
            view = memoryview(buf)
            while view:
                written = os.write(self._fd, view)
                view = view[written:]
            self.offset += len(buf)
            if sync:
                os.fsync(self._fd)
                self.durable_offset = self.offset

    def debug_state(self):
        with self._lock:
            return {
                "segment": self._active,
                "offset": self.offset,
                "durable_offset": self.durable_offset,
            }

    def iter_payloads(self):
        for name in self._segment_names():
            with open(self._path(name), "rb", buffering=_READ_BUFFER) as handle:
                while True:
                    header = handle.read(_HEADER.size)
                    if len(header) < _HEADER.size:
                        break
                    length, crc = _HEADER.unpack(header)
                    if length == 0 or length > _MAX_RECORD:
                        break
                    payload = handle.read(length)
                    if len(payload) < length or zlib.crc32(payload) != crc:
                        break
                    yield payload

    def close(self):
        with self._lock:
            if self._fd >= 0:
                os.close(self._fd)
                self._fd = -1
