package main

import (
	"fmt"
	"regexp"
	"strings"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

const restartReason = "存在绑定旧 schema 版本的运行中任务；自动映射就绪不等于运行风险已解除，需要重启或重绑"

const actionStaleRunning = "运行中任务仍绑定旧字段；映射落地后需重启或重绑，并保留本轮证据"

// jsonTypeName reports the JSON-facing type name of a decoded/mock value.
func jsonTypeName(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "bool"
	case string:
		return "string"
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return "number"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	default:
		return fmt.Sprintf("%T", v)
	}
}

func isIntegerValue(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int8:
		return int64(n), true
	case int16:
		return int64(n), true
	case int32:
		return int64(n), true
	case int64:
		return n, true
	case uint:
		return int64(n), true
	case uint8:
		return int64(n), true
	case uint16:
		return int64(n), true
	case uint32:
		return int64(n), true
	case uint64:
		return int64(n), true
	case float64:
		if n == float64(int64(n)) {
			return int64(n), true
		}
	}
	return 0, false
}

// enumValues extracts the allowed literals from a type like enum<a,b,c>.
func enumValues(newType string) ([]string, bool) {
	if !strings.HasPrefix(newType, "enum<") || !strings.HasSuffix(newType, ">") {
		return nil, false
	}
	body := strings.TrimSuffix(strings.TrimPrefix(newType, "enum<"), ">")
	parts := strings.Split(body, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts, true
}

// fitReason returns "" when v can be represented by newType, otherwise a
// human-readable reason describing the containment failure.
func fitReason(newType string, v any) string {
	if allowed, ok := enumValues(newType); ok {
		s, isString := v.(string)
		if !isString {
			return fmt.Sprintf("expected JSON string for %s", newType)
		}
		for _, candidate := range allowed {
			if s == candidate {
				return ""
			}
		}
		return fmt.Sprintf("%q is not one of %s", s, newType)
	}
	switch newType {
	case "uuid":
		s, ok := v.(string)
		if !ok {
			return "expected JSON string"
		}
		if !uuidPattern.MatchString(s) {
			return fmt.Sprintf("%q is not a valid uuid", s)
		}
		return ""
	case "string":
		if v == nil {
			return "null value is not allowed by non-null target"
		}
		if _, ok := v.(string); !ok {
			return "expected JSON string"
		}
		return ""
	case "object":
		if _, ok := v.(map[string]any); !ok {
			return "expected JSON object"
		}
		return ""
	case "array":
		if _, ok := v.([]any); !ok {
			return "expected JSON array"
		}
		return ""
	case "int64", "int32":
		if _, ok := isIntegerValue(v); !ok {
			return "expected JSON integer"
		}
		return ""
	case "bool":
		if _, ok := v.(bool); !ok {
			return "expected JSON boolean"
		}
		return ""
	case "datetime":
		if _, ok := v.(string); !ok {
			return "expected RFC3339 datetime string"
		}
		return ""
	default:
		if jsonTypeName(v) == newType {
			return ""
		}
		return fmt.Sprintf("value of json type %s is not representable as %s", jsonTypeName(v), newType)
	}
}

// checkContainment samples the observed old values and decides whether the new
// type can hold them. A proven violation is incompatible; an unbounded source
// type whose samples merely happen to fit is undetermined and goes to the
// watchlist instead of being forced through with defaults.
func checkContainment(oldType, newType, valueField string, rows []map[string]any) *Containment {
	c := &Containment{OldType: oldType, NewType: newType, CheckedValues: len(rows)}
	for i, row := range rows {
		value := row[valueField]
		if reason := fitReason(newType, value); reason != "" {
			c.Mismatches = append(c.Mismatches, ValueMismatch{
				Row:      i + 1,
				Value:    value,
				JSONType: jsonTypeName(value),
				Reason:   reason,
			})
		}
	}
	c.FittedValues = c.CheckedValues - len(c.Mismatches)

	if len(c.Mismatches) > 0 {
		c.Verdict = VerdictIncompatible
		c.Reason = fmt.Sprintf("%d of %d sampled old values cannot be represented by %s",
			len(c.Mismatches), c.CheckedValues, newType)
		return c
	}

	if oldType == "any" {
		c.Verdict = VerdictUndetermined
		if newType == "object" {
			c.Reason = fmt.Sprintf("all %d samples fit, but any does not guarantee every old value fits object; manual observation required", c.CheckedValues)
		} else {
			c.Reason = fmt.Sprintf("all %d samples fit, but source type any does not guarantee every old value fits %s; manual observation required", c.CheckedValues, newType)
		}
		return c
	}

	if newType == "uuid" {
		c.Verdict = VerdictCompatible
		c.Reason = fmt.Sprintf("all %d observed values satisfy uuid", c.CheckedValues)
		return c
	}

	c.Verdict = VerdictCompatible
	c.Reason = "type relation is safe and all observed values fit"
	return c
}

// mismatchBlockerLines renders the per-value evidence lines used in blockers.
func mismatchBlockerLines(c *Containment) []string {
	lines := make([]string, 0, len(c.Mismatches))
	for _, m := range c.Mismatches {
		lines = append(lines, fmt.Sprintf("row %d %s value=%v: %s", m.Row, m.JSONType, m.Value, m.Reason))
	}
	return lines
}
