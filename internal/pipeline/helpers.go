package pipeline

import "encoding/json"

const (
	StatusActive    = "active"
	StatusWithdrawn = "withdrawn"
)

func jsonMarshal(v any) ([]byte, error) {
	return json.Marshal(v)
}

func jsonUnmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v)
}
