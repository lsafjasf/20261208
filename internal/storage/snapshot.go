package storage

import (
	"encoding/binary"
	"os"
	"path/filepath"
)

// Snapshot file layout (all integers big-endian):
//
//	magic      [4]byte = "OCS1"
//	seq        uint64  (last WAL sequence included)
//	nRecords   uint32
//	  per record: keyLen u16, key, version u64, deleted u8,
//	             dataLen u32, data
//	nDedup     uint32
//	  per entry: keyLen u16, key, expiresAtMs int64,
//	             outcomeLen u32, outcome JSON
const snapshotMagic = "OCS1"

func encodeRecordPayload(rec record) []byte {
	b := make([]byte, 0, 16+len(rec.key)+len(rec.data))
	b = appendU16(b, rec.key)
	var v [8]byte
	binary.BigEndian.PutUint64(v[:], rec.version)
	b = append(b, v[:]...)
	deleted := byte(0)
	if rec.deleted {
		deleted = 1
	}
	b = append(b, deleted)
	b = appendU32Bytes(b, rec.data)
	return b
}

func decodeRecordPayload(p []byte) (record, error) {
	key, rest, err := readU16(p)
	if err != nil {
		return record{}, err
	}
	if len(rest) < 9 {
		return record{}, errCorruptFrame
	}
	rec := record{key: key, version: binary.BigEndian.Uint64(rest)}
	rec.deleted = rest[8] == 1
	rec.data, _, err = readU32Bytes(rest[9:])
	return rec, err
}

func encodeDedupPayload(e dedupEntry) []byte {
	b := make([]byte, 0, 16+len(e.key)+len(e.outcome))
	b = appendU16(b, e.key)
	var t [8]byte
	binary.BigEndian.PutUint64(t[:], uint64(e.expiresAt))
	b = append(b, t[:]...)
	b = appendU32Bytes(b, e.outcome)
	return b
}

func decodeDedupPayload(p []byte) (dedupEntry, error) {
	key, rest, err := readU16(p)
	if err != nil {
		return dedupEntry{}, err
	}
	if len(rest) < 8 {
		return dedupEntry{}, errCorruptFrame
	}
	e := dedupEntry{key: key, expiresAt: int64(binary.BigEndian.Uint64(rest))}
	e.outcome, _, err = readU32Bytes(rest[8:])
	return e, err
}

// snapshotState is the committed in-memory state handed to/from persistence.
type snapshotState struct {
	records map[string]record
	dedup   map[string]dedupEntry
}

func u32Bytes(v uint32) []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], v)
	return b[:]
}

// writeSnapshot persists state atomically: temp file + fsync + rename +
// directory fsync. A crash at any point leaves either the old snapshot or the
// new one, never a half-written file under the final name.
func writeSnapshot(dir string, seq uint64, st snapshotState) error {
	tmp, err := os.CreateTemp(dir, "snap-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { os.Remove(tmpName) }

	hdr := make([]byte, 16)
	copy(hdr[0:4], snapshotMagic)
	binary.BigEndian.PutUint64(hdr[4:12], seq)
	binary.BigEndian.PutUint32(hdr[12:16], uint32(len(st.records)))
	if _, err = tmp.Write(hdr); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	for _, rec := range st.records {
		if _, err = tmp.Write(encodeFrame(frameRecord, encodeRecordPayload(rec))); err != nil {
			tmp.Close()
			cleanup()
			return err
		}
	}
	if _, err = tmp.Write(u32Bytes(uint32(len(st.dedup)))); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	for _, e := range st.dedup {
		if _, err = tmp.Write(encodeFrame(frameDedup, encodeDedupPayload(e))); err != nil {
			tmp.Close()
			cleanup()
			return err
		}
	}
	if err = tmp.Sync(); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err = tmp.Close(); err != nil {
		cleanup()
		return err
	}
	final := filepath.Join(dir, "snapshot.db")
	if err = os.Rename(tmpName, final); err != nil {
		cleanup()
		return err
	}
	return fsyncDir(dir)
}

// readSnapshot loads the snapshot. A missing file is reported as ok=false so a
// fresh directory works without special casing.
func readSnapshot(dir string) (seq uint64, st snapshotState, ok bool, err error) {
	f, err := os.Open(filepath.Join(dir, "snapshot.db"))
	if os.IsNotExist(err) {
		return 0, snapshotState{
			records: map[string]record{},
			dedup:   map[string]dedupEntry{},
		}, false, nil
	}
	if err != nil {
		return 0, st, false, err
	}
	defer f.Close()

	hdr := make([]byte, 16)
	if _, err = readFull(f, hdr); err != nil {
		return 0, st, false, err
	}
	if string(hdr[0:4]) != snapshotMagic {
		return 0, st, false, errCorruptFrame
	}
	seq = binary.BigEndian.Uint64(hdr[4:12])
	nRecords := binary.BigEndian.Uint32(hdr[12:16])
	st = snapshotState{
		records: make(map[string]record, nRecords),
		dedup:   map[string]dedupEntry{},
	}

	for i := uint32(0); i < nRecords; i++ {
		fr, ferr := readFrameFrom(f)
		if ferr != nil {
			return 0, st, false, ferr
		}
		rec, rerr := decodeRecordPayload(fr.payload)
		if rerr != nil {
			return 0, st, false, rerr
		}
		st.records[rec.key] = rec
	}
	dedupHdr := make([]byte, 4)
	if _, err = readFull(f, dedupHdr); err != nil {
		return 0, st, false, err
	}
	nDedup := binary.BigEndian.Uint32(dedupHdr)
	for i := uint32(0); i < nDedup; i++ {
		fr, ferr := readFrameFrom(f)
		if ferr != nil {
			return 0, st, false, ferr
		}
		e, eerr := decodeDedupPayload(fr.payload)
		if eerr != nil {
			return 0, st, false, eerr
		}
		st.dedup[e.key] = e
	}
	return seq, st, true, nil
}

// removeStaleTmpSnapshots deletes temp files left by a crash mid-snapshot.
func removeStaleTmpSnapshots(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, ent := range entries {
		name := ent.Name()
		if len(name) >= 5 && name[:5] == "snap-" && filepath.Ext(name) == ".tmp" {
			if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}
