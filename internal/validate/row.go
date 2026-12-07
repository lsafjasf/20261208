// Package validate performs stateless per-row checks shared by the import
// pipeline and the repair bundle builder, so repaired rows are held to the
// same rule version as the original import.
package validate

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/lsafjasf/20261208/internal/model"
	"github.com/lsafjasf/20261208/internal/rules"
)

var keyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// Check inspects one parsed row. parseErr is non-empty when the CSV record
// itself could not be decoded. Issues are returned in detection priority
// order; the first issue is used for rule-version classification.
func Check(header []string, fields []string, raw []byte, parseErr string, rs *rules.RuleSet) []model.Issue {
	var issues []model.Issue

	if parseErr != "" {
		issues = append(issues, model.Issue{
			Kind:    model.IssueFieldCount,
			Message: "csv parse error: " + parseErr,
		})
	}
	if len(fields) != len(header) {
		issues = append(issues, model.Issue{
			Kind:    model.IssueFieldCount,
			Message: fmt.Sprintf("column count mismatch: got %d fields, header has %d", len(fields), len(header)),
		})
	}

	// Encoding check runs on the exact line bytes so invalid sequences are
	// detected even though Go strings can hold arbitrary bytes.
	if raw != nil && !utf8.Valid(stripBOM(raw)) {
		col := firstInvalidColumn(header, fields)
		issues = append(issues, model.Issue{
			Kind:    model.IssueEncoding,
			Field:   col,
			Message: "field bytes are not valid UTF-8; original bytes preserved",
		})
	}

	for _, col := range rs.RequiredFields {
		idx := rules.Index(header, col)
		if idx < 0 {
			issues = append(issues, model.Issue{
				Kind:    model.IssueMissingField,
				Field:   col,
				Message: "required column missing from header",
			})
			continue
		}
		if idx >= len(fields) || strings.TrimSpace(fields[idx]) == "" {
			issues = append(issues, model.Issue{
				Kind:    model.IssueMissingField,
				Field:   col,
				Message: "required field is empty",
			})
		}
	}

	pkIdx := rules.Index(header, rs.PrimaryKey)
	if pkIdx >= 0 && pkIdx < len(fields) {
		pk := strings.TrimSpace(fields[pkIdx])
		if pk != "" && !keyPattern.MatchString(pk) {
			issues = append(issues, model.Issue{
				Kind:    model.IssueInvalidKey,
				Field:   rs.PrimaryKey,
				Message: "primary key must match " + keyPattern.String(),
			})
		}
	}
	return issues
}

// PrimaryIssue returns the first (highest priority) issue.
func PrimaryIssue(issues []model.Issue) (model.Issue, bool) {
	if len(issues) == 0 {
		return model.Issue{}, false
	}
	return issues[0], true
}

func stripBOM(b []byte) []byte {
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		return b[3:]
	}
	return b
}

func firstInvalidColumn(header, fields []string) string {
	for i, f := range fields {
		if !utf8.ValidString(f) {
			if i < len(header) {
				return header[i]
			}
			return fmt.Sprintf("column_%d", i+1)
		}
	}
	return "unknown"
}
