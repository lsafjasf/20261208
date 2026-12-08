"""Deterministic recovery tests for the WAL."""

import os
import shutil
import tempfile

from wal import WAL


def fresh_dir():
    return tempfile.mkdtemp(prefix="wal-test-")


def payloads(wal):
    return list(wal.iter_payloads())


def test_truncate_every_byte_of_tail_record():
    directory = fresh_dir()
    try:
        wal = WAL(directory)
        records = [b"rec-%03d" % i for i in range(5)]
        wal.append_batch(records)
        size = os.path.getsize(os.path.join(directory, "seg-000001.log"))
        last_len = 8 + len(records[-1])
        wal.close()
        path = os.path.join(directory, "seg-000001.log")
        for cut in range(size - last_len + 1, size):
            with open(path, "r+b") as handle:
                handle.truncate(cut)
            wal = WAL(directory)
            got = payloads(wal)
            assert got == records[:4], "cut=%d got=%r" % (cut, got)
            wal.append_batch([b"rec-004"])
            assert payloads(wal) == records
            wal.close()
    finally:
        shutil.rmtree(directory, ignore_errors=True)
    print("ok: truncate every byte of tail record")


def test_garbage_tail_is_dropped():
    directory = fresh_dir()
    try:
        wal = WAL(directory)
        wal.append_batch([b"a", b"b", b"c"])
        wal.close()
        path = os.path.join(directory, "seg-000001.log")
        with open(path, "ab") as handle:
            handle.write(os.urandom(257))
        wal = WAL(directory)
        assert payloads(wal) == [b"a", b"b", b"c"]
        assert os.path.getsize(path) == 3 * (8 + 1)
        wal.append_batch([b"d"])
        assert payloads(wal) == [b"a", b"b", b"c", b"d"]
        wal.close()
    finally:
        shutil.rmtree(directory, ignore_errors=True)
    print("ok: garbage tail dropped")


def test_rotation_and_multi_segment_recovery():
    directory = fresh_dir()
    try:
        wal = WAL(directory, segment_bytes=256)
        expected = []
        for i in range(40):
            record = b"r%03d" % i
            wal.append_batch([record])
            expected.append(record)
        wal.close()
        assert len([n for n in os.listdir(directory) if n.startswith("seg-")]) > 1
        wal = WAL(directory, segment_bytes=256)
        assert payloads(wal) == expected
        wal.close()
    finally:
        shutil.rmtree(directory, ignore_errors=True)
    print("ok: rotation + multi-segment recovery")


def test_empty_directory_starts_clean():
    directory = fresh_dir()
    try:
        wal = WAL(directory)
        assert payloads(wal) == []
        wal.append_batch([b"x"])
        wal.close()
        wal = WAL(directory)
        assert payloads(wal) == [b"x"]
        wal.close()
    finally:
        shutil.rmtree(directory, ignore_errors=True)
    print("ok: empty directory starts clean")


if __name__ == "__main__":
    test_truncate_every_byte_of_tail_record()
    test_garbage_tail_is_dropped()
    test_rotation_and_multi_segment_recovery()
    test_empty_directory_starts_clean()
    print("ALL WAL TESTS PASS")
