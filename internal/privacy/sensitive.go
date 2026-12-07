package privacy

import (
	"regexp"
	"strings"

	"synthgov/internal/datagen"
)

type pattern struct {
	kind string
	re   *regexp.Regexp
}

// SensitiveHit 描述一条记录中的一处敏感模式命中。
type SensitiveHit struct {
	RecordID string `json:"recordId"`
	Field    string `json:"field"`
	Kind     string `json:"kind"`
	Value    string `json:"value"`
}

// 顺序很重要：身份证与银行卡比手机号更具体，先匹配并占用区间。
var sensitivePatterns = []pattern{
	{"id-card", regexp.MustCompile(`\b\d{17}[\dXx]\b`)},
	{"bank-card", regexp.MustCompile(`\b\d{16,19}\b`)},
	{"mobile", regexp.MustCompile(`\b1[3-9]\d{9}\b`)},
	{"email", regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)},
}

// ScanSensitive 扫描批次中所有文本字段，返回去重后的敏感命中。
func ScanSensitive(b datagen.Batch) []SensitiveHit {
	var hits []SensitiveHit
	for _, rec := range b.Records {
		fields := map[string]string{
			"phone": rec.Phone,
			"email": rec.Email,
			"note":  rec.Note,
		}
		for field, val := range fields {
			hits = append(hits, scanField(rec.ID, field, val)...)
		}
	}
	return hits
}

func scanField(recordID, field, val string) []SensitiveHit {
	val = strings.TrimSpace(val)
	if val == "" {
		return nil
	}
	taken := [][2]int{}
	var hits []SensitiveHit
	for _, p := range sensitivePatterns {
		for _, loc := range p.re.FindAllStringIndex(val, -1) {
			lo, hi := loc[0], loc[1]
			if overlaps(taken, lo, hi) {
				continue
			}
			taken = append(taken, [2]int{lo, hi})
			hits = append(hits, SensitiveHit{
				RecordID: recordID,
				Field:    field,
				Kind:     p.kind,
				Value:    val[lo:hi],
			})
		}
	}
	return hits
}

func overlaps(taken [][2]int, lo, hi int) bool {
	for _, s := range taken {
		if lo < s[1] && s[0] < hi {
			return true
		}
	}
	return false
}
