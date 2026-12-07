package encodingx_test

import (
	"errors"
	"testing"

	"github.com/lsafjasf/20261208/internal/encodingx"
)

func TestDecodeUTF8AcceptsValidAndBOM(t *testing.T) {
	got, err := encodingx.DecodeUTF8([]byte("id,name\nFB-1,你好\n"))
	if err != nil {
		t.Fatalf("valid UTF-8 rejected: %v", err)
	}
	if got != "id,name\nFB-1,你好\n" {
		t.Fatalf("unexpected decode: %q", got)
	}

	withBOM := append([]byte{0xEF, 0xBB, 0xBF}, []byte("header")...)
	got, err = encodingx.DecodeUTF8(withBOM)
	if err != nil {
		t.Fatalf("BOM input rejected: %v", err)
	}
	if got != "header" {
		t.Fatalf("BOM not stripped: %q", got)
	}
}

func TestDecodeUTF8FailsOnAbnormalBytes(t *testing.T) {
	cases := map[string][]byte{
		"gbk-nihao":        {0x46, 0x42, 0x2D, 0x32, 0x2C, 0xC4, 0xE3, 0xBA, 0xC3},
		"truncated-utf8":   {0xE4, 0xB8},
		"lone-ff":          {0xFF},
		"bad-continuation": {0xE4, 0x28, 0xAD},
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if encodingx.IsValidUTF8(raw) {
				t.Fatalf("expected %s to be invalid UTF-8", name)
			}
			_, err := encodingx.DecodeUTF8(raw)
			if !errors.Is(err, encodingx.ErrInvalidEncoding) {
				t.Fatalf("expected ErrInvalidEncoding, got %v", err)
			}
			// Lossy preview must not mutate the original bytes.
			preview := encodingx.LossyPreview(raw)
			if preview == string(raw) {
				t.Fatalf("expected lossy preview to differ for invalid bytes")
			}
		})
	}
}
