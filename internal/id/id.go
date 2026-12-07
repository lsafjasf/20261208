package id

import (
	"crypto/rand"
	"encoding/hex"
)

// New 返回一个带前缀的随机标识，仅使用标准库生成。
func New(prefix string) string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return prefix + "-" + hex.EncodeToString(b[:])
}
