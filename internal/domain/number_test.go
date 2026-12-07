package domain

import (
	"encoding/json"
	"testing"
)

func TestParseNumberBoundaries(t *testing.T) {
	cases := []struct {
		name   string
		input  any
		finite bool
		sign   int
	}{
		{"integer", json.Number("100"), true, 1},
		{"float", json.Number("12.5"), true, 1},
		{"nan string", "NaN", false, 0},
		{"positive inf", "+Inf", false, 1},
		{"negative inf", "-Inf", false, -1},
		{"missing", "", false, 0},
		{"null token", nil, false, 0},
		{"garbage", "abc", false, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n := ParseNumber(tc.input)
			if n.Finite != tc.finite {
				t.Fatalf("finite = %v, want %v", n.Finite, tc.finite)
			}
			if !tc.finite && mathSign(n.Value) != tc.sign {
				t.Fatalf("sign = %d, want %d", mathSign(n.Value), tc.sign)
			}
		})
	}
}

func TestNumberJSONRoundTrip(t *testing.T) {
	values := []Number{
		ParseNumber(json.Number("999999")),
		ParseNumber("NaN"),
		ParseNumber("+Inf"),
		ParseNumber("-Inf"),
		ParseNumber(""),
	}
	for _, original := range values {
		data, err := json.Marshal(original)
		if err != nil {
			t.Fatalf("marshal %+v: %v", original, err)
		}
		var decoded Number
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("unmarshal %s: %v", data, err)
		}
		if !original.Equal(decoded) {
			t.Fatalf("round trip mismatch: %+v -> %s -> %+v", original, data, decoded)
		}
	}
}
