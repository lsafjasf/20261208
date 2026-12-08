package storage

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
)

// On-disk frame layout:
//
//	magic   [4]byte  = "OCW1"
//	type    uint8
//	plen    uint32   (length of payload)
//	crc     uint32   (CRC-32/IEEE over type||payload)
//	payload [plen]byte
//
// A torn or corrupt frame at the tail of the WAL is treated as end-of-log
// during replay and truncated away: the matching client request either reached
// the disk (and is covered by its idempotency key) or did not (and is safely
// re-executed on retry).
const frameMagic = "OCW1"

const (
	frameRecord     = 1
	frameDedup      = 2
	frameCheckpoint = 3
)

var errCorruptFrame = errors.New("corrupt WAL frame")

func appendU16(b []byte, s string) []byte {
	var l [2]byte
	binary.BigEndian.PutUint16(l[:], uint16(len(s)))
	b = append(b, l[:]...)
	return append(b, s...)
}

func appendU32Bytes(b, p []byte) []byte {
	var l [4]byte
	binary.BigEndian.PutUint32(l[:], uint32(len(p)))
	b = append(b, l[:]...)
	return append(b, p...)
}

func readU16(b []byte) (string, []byte, error) {
	if len(b) < 2 {
		return "", nil, errCorruptFrame
	}
	n := int(binary.BigEndian.Uint16(b))
	b = b[2:]
	if len(b) < n {
		return "", nil, errCorruptFrame
	}
	return string(b[:n]), b[n:], nil
}

func readU32Bytes(b []byte) ([]byte, []byte, error) {
	if len(b) < 4 {
		return nil, nil, errCorruptFrame
	}
	n := int(binary.BigEndian.Uint32(b))
	b = b[4:]
	if len(b) < n {
		return nil, nil, errCorruptFrame
	}
	return b[:n], b[n:], nil
}

func encodeFrame(typ uint8, payload []byte) []byte {
	var hdr [4 + 1 + 4 + 4]byte
	copy(hdr[0:4], frameMagic)
	hdr[4] = typ
	binary.BigEndian.PutUint32(hdr[5:9], uint32(len(payload)))
	crcInput := append([]byte{typ}, payload...)
	binary.BigEndian.PutUint32(hdr[9:13], crc32.ChecksumIEEE(crcInput))
	out := make([]byte, 0, len(hdr)+len(payload))
	out = append(out, hdr[:]...)
	return append(out, payload...)
}

// wal is a single append-only, fsync-durable log. Only one goroutine (the
// store's writer) may call appendBatch; reads happen only at Open time.
type wal struct {
	f   *os.File
	dir string
}

func openWAL(dir string) (*wal, error) {
	path := filepath.Join(dir, "wal.log")
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	return &wal{f: f, dir: dir}, nil
}

func (w *wal) path() string { return w.f.Name() }

// appendBatch writes several already-encoded frames with one write + one fsync.
func (w *wal) appendBatch(frames [][]byte) error {
	buf := make([]byte, 0)
	for _, fr := range frames {
		buf = append(buf, fr...)
	}
	if _, err := w.f.Write(buf); err != nil {
		return err
	}
	return w.f.Sync()
}

// fsyncDir durably records file creation/rename/truncation metadata.
func fsyncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// frame is one decoded WAL entry.
type frame struct {
	typ     uint8
	payload []byte
}

// replayFrames reads every valid frame from the start of the log and returns
// the offset immediately after the last good frame. Everything at or after a
// torn/corrupt tail frame is discarded by the caller.
func (w *wal) replayFrames() (frames []frame, lastGood int64, err error) {
	if _, err = w.f.Seek(0, io.SeekStart); err != nil {
		return nil, 0, err
	}
	off := int64(0)
	hdr := make([]byte, 13)
	for {
		_, readErr := io.ReadFull(w.f, hdr)
		if readErr == io.EOF || readErr == io.ErrUnexpectedEOF {
			break
		}
		if readErr != nil {
			return nil, 0, readErr
		}
		if string(hdr[0:4]) != frameMagic {
			break
		}
		plen := int(binary.BigEndian.Uint32(hdr[5:9]))
		wantCRC := binary.BigEndian.Uint32(hdr[9:13])
		payload := make([]byte, plen)
		if _, perr := io.ReadFull(w.f, payload); perr != nil {
			break
		}
		crcInput := append([]byte{hdr[4]}, payload...)
		if crc32.ChecksumIEEE(crcInput) != wantCRC {
			break
		}
		frames = append(frames, frame{typ: hdr[4], payload: payload})
		off += int64(13 + plen)
	}
	if _, err = w.f.Seek(0, io.SeekEnd); err != nil {
		return nil, 0, err
	}
	return frames, off, nil
}

// truncateTail drops bytes beyond lastGood (torn tail after a crash).
func (w *wal) truncateTail(lastGood int64) error {
	if err := w.f.Truncate(lastGood); err != nil {
		return err
	}
	if _, err := w.f.Seek(0, io.SeekEnd); err != nil {
		return err
	}
	return w.f.Sync()
}

// rewrite empties the log after a snapshot has been durably persisted, leaving
// a checkpoint frame describing the sequence number captured by the snapshot.
func (w *wal) rewrite(checkpointSeq uint64) error {
	if err := w.f.Truncate(0); err != nil {
		return err
	}
	if _, err := w.f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	var p [8]byte
	binary.BigEndian.PutUint64(p[:], checkpointSeq)
	if _, err := w.f.Write(encodeFrame(frameCheckpoint, p[:])); err != nil {
		return err
	}
	if err := w.f.Sync(); err != nil {
		return err
	}
	_, err := w.f.Seek(0, io.SeekEnd)
	return err
}

func (w *wal) close() error { return w.f.Close() }
