package cronexpr

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

var (
	parser5 = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)
	parser6 = cron.NewParser(cron.Second | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)
)

// Parse validates and parses a 5-field (or 6-field / @descriptor) cron expression.
func Parse(expr string) (cron.Schedule, error) {
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" {
		return nil, errors.New("Cron expression must not be blank")
	}
	if strings.HasPrefix(trimmed, "@") {
		return parser5.Parse(trimmed)
	}
	fields := strings.Fields(trimmed)
	switch len(fields) {
	case 5:
		return parser5.Parse(trimmed)
	case 6:
		return parser6.Parse(trimmed)
	default:
		return nil, fmt.Errorf("Cron expression must have 5 fields: %s", expr)
	}
}

// IsValid reports whether expr is a valid cron expression.
func IsValid(expr string) bool {
	_, err := Parse(expr)
	return err == nil
}

// NextRuns returns the next count fire times strictly after from.
func NextRuns(expr string, from time.Time, count int) ([]time.Time, error) {
	schedule, err := Parse(expr)
	if err != nil {
		return nil, err
	}
	runs := make([]time.Time, 0, count)
	cursor := from
	for i := 0; i < count; i++ {
		next := schedule.Next(cursor)
		if next.IsZero() {
			break
		}
		runs = append(runs, next)
		cursor = next
	}
	return runs, nil
}

// MatchesMinute reports whether expr fires during the minute containing instant.
func MatchesMinute(expr string, instant time.Time) (bool, error) {
	schedule, err := Parse(expr)
	if err != nil {
		return false, err
	}
	minute := instant.Truncate(time.Minute)
	next := schedule.Next(minute.Add(-time.Nanosecond))
	return minute.Equal(next), nil
}
