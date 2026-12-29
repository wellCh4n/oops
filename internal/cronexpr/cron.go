package cronexpr

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Schedule represents a parsed Spring-compatible cron expression.
//
// Like Spring's CronExpression, day-of-month and day-of-week are combined with
// logical AND (not Vixie OR), both 0 and 7 denote Sunday, and ?, L, LW, nW, dL,
// and d#n modifiers are supported.
type Schedule struct {
	seconds bitset
	minutes bitset
	hours   bitset
	months  bitset
	dom     domMatcher
	dow     dowMatcher
}

type bitset uint64

func (b *bitset) set(v int)     { *b |= 1 << uint(v) }
func (b bitset) has(v int) bool { return (b & (1 << uint(v))) != 0 }
func (b bitset) nextFrom(v int) int {
	for i := v; i < 64; i++ {
		if b.has(i) {
			return i
		}
	}
	return -1
}

type domRuleKind int

const (
	domBits           domRuleKind = iota
	domLast                       // L or L-n
	domLastWeekday                // LW
	domNearestWeekday             // nW
)

type domRule struct {
	kind   domRuleKind
	bits   bitset
	offset int // L-offset (0 for L)
	day    int // n for nW
}

type domMatcher struct {
	rules []domRule
}

func (m domMatcher) matches(year int, month time.Month, day int) bool {
	last := daysInMonth(year, month)
	for _, r := range m.rules {
		switch r.kind {
		case domBits:
			if r.bits.has(day) {
				return true
			}
		case domLast:
			if target := last - r.offset; target >= 1 && day == target {
				return true
			}
		case domLastWeekday:
			if day == lastWeekdayOfMonth(year, month, last) {
				return true
			}
		case domNearestWeekday:
			if r.day <= last && day == nearestWeekdayOfMonth(year, month, r.day, last) {
				return true
			}
		}
	}
	return false
}

type dowRuleKind int

const (
	dowBits dowRuleKind = iota
	dowLast             // dL (last weekday d of month)
	dowNth              // d#n (n-th weekday d of month)
)

type dowRule struct {
	kind    dowRuleKind
	bits    bitset
	weekday time.Weekday
	nth     int
}

type dowMatcher struct {
	rules []dowRule
}

func (m dowMatcher) matches(year int, month time.Month, day int, wd time.Weekday) bool {
	last := daysInMonth(year, month)
	for _, r := range m.rules {
		switch r.kind {
		case dowBits:
			if r.bits.has(int(wd)) {
				return true
			}
		case dowLast:
			if wd == r.weekday && day+7 > last {
				return true
			}
		case dowNth:
			if wd == r.weekday && (day-1)/7+1 == r.nth {
				return true
			}
		}
	}
	return false
}

var macros = map[string]string{
	"@yearly":   "0 0 0 1 1 *",
	"@annually": "0 0 0 1 1 *",
	"@monthly":  "0 0 0 1 * *",
	"@weekly":   "0 0 0 * * 0",
	"@daily":    "0 0 0 * * *",
	"@midnight": "0 0 0 * * *",
	"@hourly":   "0 0 * * * *",
}

var monthNames = map[string]int{
	"JAN": 1, "FEB": 2, "MAR": 3, "APR": 4, "MAY": 5, "JUN": 6,
	"JUL": 7, "AUG": 8, "SEP": 9, "OCT": 10, "NOV": 11, "DEC": 12,
}

var dowNames = map[string]int{
	"SUN": 0, "MON": 1, "TUE": 2, "WED": 3, "THU": 4, "FRI": 5, "SAT": 6,
}

// Parse validates and parses a 5-field, 6-field, or @macro Spring cron expression.
func Parse(expr string) (*Schedule, error) {
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" {
		return nil, errors.New("Cron expression must not be blank")
	}
	if strings.HasPrefix(trimmed, "@") {
		expanded, ok := macros[strings.ToLower(trimmed)]
		if !ok {
			return nil, fmt.Errorf("Unsupported cron macro: %s", expr)
		}
		trimmed = expanded
	}
	fields := strings.Fields(trimmed)
	switch len(fields) {
	case 5:
		fields = append([]string{"0"}, fields...)
	case 6:
	default:
		return nil, fmt.Errorf("Cron expression must have 5 fields: %s", expr)
	}

	sec, err := parseNumericField(fields[0], 0, 59, nil, false)
	if err != nil {
		return nil, fmt.Errorf("invalid seconds field %q: %w", fields[0], err)
	}
	min, err := parseNumericField(fields[1], 0, 59, nil, false)
	if err != nil {
		return nil, fmt.Errorf("invalid minutes field %q: %w", fields[1], err)
	}
	hour, err := parseNumericField(fields[2], 0, 23, nil, false)
	if err != nil {
		return nil, fmt.Errorf("invalid hours field %q: %w", fields[2], err)
	}
	dom, err := parseDOMField(fields[3])
	if err != nil {
		return nil, fmt.Errorf("invalid day-of-month field %q: %w", fields[3], err)
	}
	month, err := parseNumericField(fields[4], 1, 12, monthNames, false)
	if err != nil {
		return nil, fmt.Errorf("invalid month field %q: %w", fields[4], err)
	}
	dow, err := parseDOWField(fields[5])
	if err != nil {
		return nil, fmt.Errorf("invalid day-of-week field %q: %w", fields[5], err)
	}

	return &Schedule{
		seconds: sec,
		minutes: min,
		hours:   hour,
		months:  month,
		dom:     dom,
		dow:     dow,
	}, nil
}

// Next returns the next activation time strictly after from, preserving from's location.
// Returns the zero time if no match exists within 4 years.
func (s *Schedule) Next(from time.Time) time.Time {
	loc := from.Location()
	t := from.Truncate(time.Second).Add(time.Second)
	maxYear := t.Year() + 4

	for t.Year() <= maxYear {
		if !s.months.has(int(t.Month())) {
			nextMonth := s.months.nextFrom(int(t.Month()) + 1)
			if nextMonth < 0 {
				t = time.Date(t.Year()+1, time.January, 1, 0, 0, 0, 0, loc)
			} else {
				t = time.Date(t.Year(), time.Month(nextMonth), 1, 0, 0, 0, 0, loc)
			}
			continue
		}
		if !s.dom.matches(t.Year(), t.Month(), t.Day()) || !s.dow.matches(t.Year(), t.Month(), t.Day(), t.Weekday()) {
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, loc)
			continue
		}
		if !s.hours.has(t.Hour()) {
			nextHour := s.hours.nextFrom(t.Hour() + 1)
			if nextHour < 0 {
				t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, loc)
			} else {
				t = time.Date(t.Year(), t.Month(), t.Day(), nextHour, 0, 0, 0, loc)
			}
			continue
		}
		if !s.minutes.has(t.Minute()) {
			nextMin := s.minutes.nextFrom(t.Minute() + 1)
			if nextMin < 0 {
				t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, loc)
			} else {
				t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), nextMin, 0, 0, loc)
			}
			continue
		}
		if !s.seconds.has(t.Second()) {
			nextSec := s.seconds.nextFrom(t.Second() + 1)
			if nextSec < 0 {
				t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute()+1, 0, 0, loc)
			} else {
				t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), nextSec, 0, loc)
			}
			continue
		}
		return t
	}
	return time.Time{}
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
	return !next.IsZero() && minute.Equal(next), nil
}

func parseDOMField(field string) (domMatcher, error) {
	parts := strings.Split(strings.ToUpper(field), ",")
	var m domMatcher
	var bits bitset
	for _, part := range parts {
		if part == "" {
			return domMatcher{}, errors.New("empty list item")
		}
		switch {
		case part == "*" || part == "?":
			for d := 1; d <= 31; d++ {
				bits.set(d)
			}
		case part == "LW":
			m.rules = append(m.rules, domRule{kind: domLastWeekday})
		case part == "L":
			m.rules = append(m.rules, domRule{kind: domLast, offset: 0})
		case strings.HasPrefix(part, "L-"):
			off, err := strconv.Atoi(strings.TrimPrefix(part, "L-"))
			if err != nil || off < 1 || off > 30 {
				return domMatcher{}, fmt.Errorf("invalid L-offset %q", part)
			}
			m.rules = append(m.rules, domRule{kind: domLast, offset: off})
		case strings.HasSuffix(part, "W"):
			day, err := strconv.Atoi(strings.TrimSuffix(part, "W"))
			if err != nil || day < 1 || day > 31 {
				return domMatcher{}, fmt.Errorf("invalid weekday modifier %q", part)
			}
			m.rules = append(m.rules, domRule{kind: domNearestWeekday, day: day})
		default:
			b, err := parseNumericPart(part, 1, 31, nil, false)
			if err != nil {
				return domMatcher{}, err
			}
			bits |= b
		}
	}
	if bits != 0 {
		m.rules = append(m.rules, domRule{kind: domBits, bits: bits})
	}
	return m, nil
}

func parseDOWField(field string) (dowMatcher, error) {
	parts := strings.Split(strings.ToUpper(field), ",")
	var m dowMatcher
	var bits bitset
	for _, part := range parts {
		if part == "" {
			return dowMatcher{}, errors.New("empty list item")
		}
		switch {
		case part == "*" || part == "?":
			for d := 0; d <= 6; d++ {
				bits.set(d)
			}
		case part == "L":
			// In Spring CronExpression, bare L in day-of-week means Saturday (day 7 of Sun=1..Sat=7, or 6 in 0-based).
			bits.set(int(time.Saturday))
		case strings.HasSuffix(part, "L"):
			val, err := parseDOWValue(strings.TrimSuffix(part, "L"))
			if err != nil {
				return dowMatcher{}, err
			}
			m.rules = append(m.rules, dowRule{kind: dowLast, weekday: time.Weekday(val)})
		case strings.Contains(part, "#"):
			left, right, ok := strings.Cut(part, "#")
			if !ok || strings.Contains(right, "#") {
				return dowMatcher{}, fmt.Errorf("invalid # expression %q", part)
			}
			val, err := parseDOWValue(left)
			if err != nil {
				return dowMatcher{}, err
			}
			nth, err := strconv.Atoi(right)
			if err != nil || nth < 1 || nth > 5 {
				return dowMatcher{}, fmt.Errorf("invalid nth weekday %q", part)
			}
			m.rules = append(m.rules, dowRule{kind: dowNth, weekday: time.Weekday(val), nth: nth})
		default:
			b, err := parseNumericPart(part, 0, 7, dowNames, true)
			if err != nil {
				return dowMatcher{}, err
			}
			bits |= b
		}
	}
	if bits != 0 {
		m.rules = append(m.rules, dowRule{kind: dowBits, bits: bits})
	}
	return m, nil
}

func parseDOWValue(token string) (int, error) {
	v, err := parseAtom(token, 0, 7, dowNames)
	if err != nil {
		return 0, err
	}
	if v == 7 {
		return 0, nil
	}
	return v, nil
}

func parseNumericField(field string, minVal, maxVal int, names map[string]int, wrapSevenToZero bool) (bitset, error) {
	var out bitset
	for _, part := range strings.Split(strings.ToUpper(field), ",") {
		if part == "" {
			return 0, errors.New("empty list item")
		}
		b, err := parseNumericPart(part, minVal, maxVal, names, wrapSevenToZero)
		if err != nil {
			return 0, err
		}
		out |= b
	}
	return out, nil
}

func parseNumericPart(part string, minVal, maxVal int, names map[string]int, wrapSevenToZero bool) (bitset, error) {
	step := 1
	rangeExpr := part
	if lhs, rhs, hasStep := strings.Cut(part, "/"); hasStep {
		if strings.Contains(rhs, "/") {
			return 0, fmt.Errorf("invalid step %q", part)
		}
		n, err := strconv.Atoi(rhs)
		if err != nil || n <= 0 {
			return 0, fmt.Errorf("invalid step %q", part)
		}
		step = n
		rangeExpr = lhs
	}

	var start, end int
	switch {
	case rangeExpr == "*":
		start, end = minVal, maxVal
		if wrapSevenToZero {
			end = 6
		}
	case strings.Contains(rangeExpr, "-"):
		lhs, rhs, _ := strings.Cut(rangeExpr, "-")
		if strings.Contains(rhs, "-") {
			return 0, fmt.Errorf("invalid range %q", part)
		}
		s, err := parseAtom(lhs, minVal, maxVal, names)
		if err != nil {
			return 0, err
		}
		e, err := parseAtom(rhs, minVal, maxVal, names)
		if err != nil {
			return 0, err
		}
		// Spring treats MON-SUN (1-7) or FRI-SUN (5-0 -> 5-7) gracefully when wrapSevenToZero is set.
		if wrapSevenToZero && e == 0 && s > 0 {
			e = 7
		}
		if s > e {
			return 0, fmt.Errorf("range start %d > end %d in %q", s, e, part)
		}
		start, end = s, e
	default:
		v, err := parseAtom(rangeExpr, minVal, maxVal, names)
		if err != nil {
			return 0, err
		}
		start = v
		if strings.Contains(part, "/") {
			end = maxVal
			if wrapSevenToZero {
				end = 6
				if start == 7 {
					start = 0
				}
			}
		} else {
			end = v
		}
	}

	var out bitset
	for v := start; v <= end; v += step {
		if wrapSevenToZero && v == 7 {
			out.set(0)
		} else {
			out.set(v)
		}
	}
	return out, nil
}

func parseAtom(token string, minVal, maxVal int, names map[string]int) (int, error) {
	if token == "" {
		return 0, errors.New("empty token")
	}
	if names != nil {
		if v, ok := names[token]; ok {
			return v, nil
		}
	}
	v, err := strconv.Atoi(token)
	if err != nil {
		return 0, fmt.Errorf("invalid value %q", token)
	}
	if v < minVal || v > maxVal {
		return 0, fmt.Errorf("value %d out of range [%d,%d]", v, minVal, maxVal)
	}
	return v, nil
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func lastWeekdayOfMonth(year int, month time.Month, last int) int {
	d := last
	for d > 1 {
		wd := time.Date(year, month, d, 0, 0, 0, 0, time.UTC).Weekday()
		if wd != time.Saturday && wd != time.Sunday {
			return d
		}
		d--
	}
	return d
}

func nearestWeekdayOfMonth(year int, month time.Month, day, last int) int {
	wd := time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Weekday()
	switch wd {
	case time.Saturday:
		if day == 1 {
			return 3
		}
		return day - 1
	case time.Sunday:
		if day == last {
			return day - 2
		}
		return day + 1
	default:
		return day
	}
}
