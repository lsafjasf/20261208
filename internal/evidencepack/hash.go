package evidencepack

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// hashBytes returns the hex-encoded SHA-256 digest of data.
func hashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// canonicalJSON marshals a value deterministically. encoding/json already
// emits map keys in sorted order, and every value here is a fixed struct,
// so the same logical content always produces the same bytes.
func canonicalJSON(v any) ([]byte, error) {
	buf, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return buf, nil
}

// canonicalHash hashes the deterministic JSON encoding of v.
func canonicalHash(v any) (string, error) {
	buf, err := canonicalJSON(v)
	if err != nil {
		return "", err
	}
	return hashBytes(buf), nil
}
