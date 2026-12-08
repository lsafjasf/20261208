package storage

import (
	"encoding/binary"
	"hash/crc32"
	"io"
)

func crc32sum(b []byte) uint32 { return crc32.ChecksumIEEE(b) }

func readFull(r io.Reader, b []byte) (int, error) {
	return io.ReadFull(r, b)
}

// readFrameFrom decodes one length-prefixed, CRC-checked frame from r.
func readFrameFrom(r io.Reader) (frame, error) {
	hdr := make([]byte, 13)
	if _, err := io.ReadFull(r, hdr); err != nil {
		return frame{}, err
	}
	if string(hdr[0:4]) != frameMagic {
		return frame{}, errCorruptFrame
	}
	typ := hdr[4]
	plen := int(binary.BigEndian.Uint32(hdr[5:9]))
	wantCRC := binary.BigEndian.Uint32(hdr[9:13])
	payload := make([]byte, plen)
	if _, err := io.ReadFull(r, payload); err != nil {
		return frame{}, err
	}
	crcInput := append([]byte{typ}, payload...)
	if crc32sum(crcInput) != wantCRC {
		return frame{}, errCorruptFrame
	}
	return frame{typ: typ, payload: payload}, nil
}
