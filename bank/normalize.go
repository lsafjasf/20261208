package bank

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
	"unicode"
)

const fieldSeparator = "\x1f"

// normalizeText applies width and whitespace normalization without changing
// punctuation that may carry meaning in an answer.
func normalizeText(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r == '\u3000':
			b.WriteRune(' ')
		case r >= '\uff01' && r <= '\uff5e':
			b.WriteRune(r - 0xfee0)
		default:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// normalizeStem is deliberately stricter than answer normalization: sentence
// punctuation and layout whitespace are ignored, while symbols such as + and -
// are preserved.
func normalizeStem(s string) string {
	s = strings.ToLower(normalizeText(s))
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) || isSentencePunctuation(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func normalizeAnswer(s string) string {
	return strings.ToLower(normalizeText(s))
}

func normalizeKnowledgePoint(s string) string {
	s = strings.ToLower(normalizeText(s))
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) || isSentencePunctuation(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isSentencePunctuation(r rune) bool {
	switch r {
	case '。', '，', '、', '；', '：', '？', '！', '“', '”', '‘', '’',
		'（', '）', '《', '》', '【', '】', '…', '—',
		'.', ',', ';', ':', '?', '!', '"', '\'', '(', ')', '[', ']', '<', '>':
		return true
	default:
		return false
	}
}

func fingerprint(parts ...string) string {
	h := sha256.New()
	for i, part := range parts {
		if i > 0 {
			h.Write([]byte(fieldSeparator))
		}
		h.Write([]byte(part))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func stemKey(q Question) string {
	return fingerprint("stem", normalizeStem(q.Stem))
}

// dedupeKey is the cluster identity: stem, answer, and knowledge point all
// participate. Similar stems with different answers therefore never collapse.
func dedupeKey(q Question) string {
	return fingerprint(
		"question",
		normalizeStem(q.Stem),
		normalizeAnswer(q.Answer),
		normalizeKnowledgePoint(q.KnowledgePoint),
	)
}

// mergeIdentity extends the dedupe key with a variant signature. A retained
// variant cannot be merged back into its reference merely because a later pass
// normalizes the text or answer in the same way.
func mergeIdentity(q Question) string {
	if q.Variant == nil {
		return dedupeKey(q) + fieldSeparator + "base"
	}
	courses := append([]string(nil), q.Variant.ApplicableCourses...)
	sort.Strings(courses)
	return fingerprint(
		"variant",
		dedupeKey(q),
		q.Variant.GroupID,
		q.Variant.ReferenceID,
		q.Variant.AnswerDifference.Reference,
		q.Variant.AnswerDifference.Variant,
		strings.Join(courses, "\x1e"),
	)
}

func clusterID(q Question) string {
	return "cluster-" + stemKey(q)[:12]
}
