package privacy

import (
	"crypto/sha256"
	"hash/fnv"
	"math/bits"
	"strings"

	"synthgov/internal/datagen"
)

// NearDupThreshold 是 64 位 SimHash 的汉明距离阈值。
// 距离越小越相似，<=10 视为沿用了真实样本细微特征的近似记录。
// 经本地 mock 数据校准：近似副本距离约 9，无关记录 >=15，取 10 作为分界。
const NearDupThreshold = 10

// ExactFingerprint 对规范化后的记录内容取 SHA-256，用于逐字重复检测。
func ExactFingerprint(r datagen.Record) string {
	sum := sha256.Sum256([]byte(canonical(r)))
	return hexEncode(sum[:])
}

// SimHash 基于字段内容的字符三元组 shingle 计算 64 位 SimHash。
// 记录 ID、血缘标识不参与计算，避免把元数据差异误判为内容差异。
func SimHash(r datagen.Record) uint64 {
	var weights [64]int
	for _, sh := range shingles(canonical(r)) {
		h := fnv.New64a()
		h.Write([]byte(sh))
		v := h.Sum64()
		for bit := range 64 {
			if v&(uint64(1)<<bit) != 0 {
				weights[bit]++
			} else {
				weights[bit]--
			}
		}
	}
	var out uint64
	for bit := range 64 {
		if weights[bit] > 0 {
			out |= uint64(1) << bit
		}
	}
	return out
}

// HammingDistance 返回两个 SimHash 的汉明距离。
func HammingDistance(a, b uint64) int {
	return bits.OnesCount64(a ^ b)
}

func canonical(r datagen.Record) string {
	parts := []string{r.City, r.Category, strings.TrimSpace(r.Phone), strings.TrimSpace(r.Email), strings.TrimSpace(r.Note)}
	parts = append(parts, ageToken(r.Age))
	return strings.Join(parts, "|")
}

func ageToken(age int) string {
	// 年龄按 5 岁分箱，降低轻微数值扰动对相似度的影响。
	lo := (age / 5) * 5
	return "age" + itoa(lo) + "-" + itoa(lo+4)
}

func shingles(s string) []string {
	runes := []rune(s)
	if len(runes) < 3 {
		if len(runes) == 0 {
			return nil
		}
		return []string{string(runes)}
	}
	out := make([]string, 0, len(runes)-2)
	seen := map[string]struct{}{}
	for i := 0; i+3 <= len(runes); i++ {
		sh := string(runes[i : i+3])
		if _, ok := seen[sh]; ok {
			continue
		}
		seen[sh] = struct{}{}
		out = append(out, sh)
	}
	return out
}

func hexEncode(b []byte) string {
	const hexd = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, v := range b {
		out[i*2] = hexd[v>>4]
		out[i*2+1] = hexd[v&0x0f]
	}
	return string(out)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
