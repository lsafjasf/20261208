package mockzone

import (
	"bytes"
	"encoding/binary"
	"errors"
	"sync"
)

var (
	tzDataOnce sync.Once
	tzData     []byte
	tzDataErr  error
)

// TZData returns a minimal version-1 TZif file with exactly the two replay
// transitions. It uses only 32-bit transition timestamps, which are valid for
// the fixed 2026 fixture.
func TZData() ([]byte, error) {
	tzDataOnce.Do(func() {
		transitions := Transitions()
		if len(transitions) != 2 {
			tzDataErr = errors.New("mockzone: expected exactly two transitions")
			return
		}

		abbreviations := []byte(StandardAbbr + "\x00" + DaylightAbbr + "\x00")
		var data bytes.Buffer

		data.WriteString("TZif")
		data.WriteByte(0) // TZif version 1
		data.Write(make([]byte, 15))

		writeU32(&data, 0) // tzh_ttisgmtcnt
		writeU32(&data, 0) // tzh_ttisstdcnt
		writeU32(&data, 0) // tzh_leapcnt
		writeU32(&data, uint32(len(transitions)))
		writeU32(&data, 2) // tzh_typecnt
		writeU32(&data, uint32(len(abbreviations)))

		for _, transition := range transitions {
			writeI32(&data, int32(transition.UTCInstant.Unix()))
		}
		data.WriteByte(1) // First transition enters daylight type.
		data.WriteByte(0) // Second transition returns to standard type.

		writeLocalTimeType(&data, StandardOffset, false, 0)
		writeLocalTimeType(&data, DaylightOffset, true, 4)
		data.Write(abbreviations)

		tzData = append([]byte(nil), data.Bytes()...)
	})
	return append([]byte(nil), tzData...), tzDataErr
}

func writeU32(buffer *bytes.Buffer, value uint32) {
	var encoded [4]byte
	binary.BigEndian.PutUint32(encoded[:], value)
	buffer.Write(encoded[:])
}

func writeI32(buffer *bytes.Buffer, value int32) {
	writeU32(buffer, uint32(value))
}

func writeLocalTimeType(buffer *bytes.Buffer, offset int, isDST bool, abbreviationIndex uint8) {
	writeI32(buffer, int32(offset))
	if isDST {
		buffer.WriteByte(1)
	} else {
		buffer.WriteByte(0)
	}
	buffer.WriteByte(abbreviationIndex)
}
