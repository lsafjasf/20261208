package store

import (
	"bytes"
	"encoding/json"
	"sort"
)

func decodeJSON[T any](raw []byte, dst *T) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

// encodeOrdered renders a map as a JSON object with sorted keys.
func encodeOrdered[T any](m map[string]T) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(orderedObject[T]{m: m}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type orderedObject[T any] struct {
	m map[string]T
}

// MarshalJSON emits a plain JSON object with lexicographically sorted keys.
func (o orderedObject[T]) MarshalJSON() ([]byte, error) {
	keys := make([]string, 0, len(o.m))
	for k := range o.m {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, err := json.Marshal(k)
		if err != nil {
			return nil, err
		}
		vb, err := json.Marshal(o.m[k])
		if err != nil {
			return nil, err
		}
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(vb)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}
