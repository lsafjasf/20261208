package review

import (
	"fmt"
	"time"
)

const DateLayout = "2006-01-02"

func ParseDate(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, fmt.Errorf("date is required")
	}
	parsed, err := time.Parse(DateLayout, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q: use YYYY-MM-DD", value)
	}
	return parsed, nil
}

func IsDate(value string) bool {
	_, err := ParseDate(value)
	return err == nil
}

func AddDays(date string, days int) string {
	parsed, err := ParseDate(date)
	if err != nil {
		return date
	}
	return parsed.AddDate(0, 0, days).Format(DateLayout)
}

func DateRange(start string, days int) ([]string, error) {
	if days < 1 {
		return nil, fmt.Errorf("days must be at least 1")
	}
	if _, err := ParseDate(start); err != nil {
		return nil, err
	}
	result := make([]string, 0, days)
	for i := 0; i < days; i++ {
		result = append(result, AddDays(start, i))
	}
	return result, nil
}

func DaysBetween(from, to string) int {
	start, err := ParseDate(from)
	if err != nil {
		return 0
	}
	end, err := ParseDate(to)
	if err != nil {
		return 0
	}
	return int(end.Sub(start).Hours() / 24)
}

func MaxDate(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	if a > b {
		return a
	}
	return b
}

func Today() string {
	return time.Now().Format(DateLayout)
}

func clampMastery(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func SpacedIntervalDays(mastery float64) int {
	switch {
	case mastery >= 0.9:
		return 30
	case mastery >= 0.8:
		return 14
	case mastery >= 0.65:
		return 7
	case mastery >= 0.5:
		return 3
	default:
		return 1
	}
}
