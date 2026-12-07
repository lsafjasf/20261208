// Package encodingx performs the byte-to-text conversion step of the import
// pipeline. The only supported strict conversion is UTF-8 (with optional
// BOM). When conversion fails the caller keeps the original bytes untouched
// and persists them as evidence.
package encodingx

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ErrInvalidEncoding marks bytes that cannot be converted as UTF-8.
var ErrInvalidEncoding = errors.New("encoding conversion failed: invalid UTF-8")

// DecodeUTF8 strictly converts raw bytes to a UTF-8 string. A leading UTF-8
// BOM (EF BB BF) is accepted and stripped. The returned error wraps
// ErrInvalidEncoding so callers can classify the failure.
func DecodeUTF8(raw []byte) (string, error) {
	b := raw
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		b = b[3:]
	}
	if !utf8.Valid(b) {
		off, bad := firstInvalid(b)
		return "", fmt.Errorf("%w at offset %d: byte %#02x in % x", ErrInvalidEncoding, off, bad, truncate(b, 24))
	}
	return string(b), nil
}

// IsValidUTF8 reports whether raw is valid UTF-8 after BOM stripping.
func IsValidUTF8(raw []byte) bool {
	b := raw
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		b = b[3:]
	}
	return utf8.Valid(b)
}

// LossyPreview renders raw bytes for human inspection without ever mutating
// the preserved original bytes. Invalid sequences become U+FFFD.
func LossyPreview(raw []byte) string {
	return strings.ToValidUTF8(string(raw), "\uFFFD")
}

func firstInvalid(b []byte) (int, byte) {
	for i := 0; i < len(b); {
		r, size := utf8.DecodeRune(b[i:])
		if r == utf8.RuneError && size == 1 {
			return i, b[i]
		}
		i += size
	}
	return 0, 0
}

func truncate(b []byte, n int) []byte {
	if len(b) <= n {
		return b
	}
	return b[:n]
}
