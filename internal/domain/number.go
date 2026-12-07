package domain

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
)

// Number preserves the original textual value so that non-finite boundary
// inputs (NaN, +Inf, -Inf) and malformed entries can still be serialized and
// compared across runs without being silently dropped.
type Number struct {
	Raw    string  `json:"raw"`
	Value  float64 `json:"value"`
	Finite bool    `json:"finite"`
}

// ParseNumber converts a raw JSON-decoded value into a Number.
func ParseNumber(raw any) Number {
	switch v := raw.(type) {
	case nil:
		return Number{Raw: "", Value: math.NaN(), Finite: false}
	case float64:
		return Number{Raw: strconv.FormatFloat(v, 'g', -1, 64), Value: v, Finite: isFinite(v)}
	case json.Number:
		return parseString(v.String())
	case string:
		return parseString(v)
	case bool:
		if v {
			return Number{Raw: "true", Value: 1, Finite: true}
		}
		return Number{Raw: "false", Value: 0, Finite: true}
	default:
		return Number{Raw: "", Value: math.NaN(), Finite: false}
	}
}

func parseString(s string) Number {
	trimmed := strings.TrimSpace(s)
	switch strings.ToLower(trimmed) {
	case "", "null", "n/a", "na", "-", "none":
		return Number{Raw: s, Value: math.NaN(), Finite: false}
	case "nan":
		return Number{Raw: s, Value: math.NaN(), Finite: false}
	case "+inf", "inf", "infinity", "+infinity":
		return Number{Raw: s, Value: math.Inf(1), Finite: false}
	case "-inf", "-infinity":
		return Number{Raw: s, Value: math.Inf(-1), Finite: false}
	}
	f, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return Number{Raw: s, Value: math.NaN(), Finite: false}
	}
	return Number{Raw: s, Value: f, Finite: isFinite(f)}
}

func isFinite(f float64) bool {
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}

// MarshalJSON emits non-finite values as their canonical strings instead of
// producing invalid JSON.
func (n Number) MarshalJSON() ([]byte, error) {
	if n.Finite {
		return json.Marshal(n.Value)
	}
	if math.IsInf(n.Value, 1) {
		return json.Marshal("+Inf")
	}
	if math.IsInf(n.Value, -1) {
		return json.Marshal("-Inf")
	}
	if n.Raw == "" {
		return json.Marshal(nil)
	}
	return json.Marshal(n.Raw)
}

// UnmarshalJSON accepts finite numbers plus NaN/Inf strings.
func (n *Number) UnmarshalJSON(data []byte) error {
	var token any
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.UseNumber()
	if err := dec.Decode(&token); err != nil {
		return err
	}
	*n = ParseNumber(token)
	return nil
}

// Equal compares two numbers, treating non-finite values by their raw form.
func (n Number) Equal(other Number) bool {
	if n.Finite != other.Finite {
		return false
	}
	if !n.Finite {
		return n.Raw == other.Raw || mathSign(n.Value) == mathSign(other.Value)
	}
	return n.Value == other.Value
}

func mathSign(f float64) int {
	switch {
	case math.IsNaN(f):
		return 0
	case math.IsInf(f, 1):
		return 1
	case math.IsInf(f, -1):
		return -1
	default:
		if f > 0 {
			return 1
		}
		if f < 0 {
			return -1
		}
		return 0
	}
}

var ErrMissing = errors.New("missing value")
