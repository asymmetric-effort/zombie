package cron

import (
	"errors"
	"sync"
	"time"
)

// CfgReader abstracts reading schedules and configuration from zombie-cfg.
type CfgReader interface {
	// ReadSchedules returns all function schedules from zombie-cfg.
	ReadSchedules() ([]FunctionSchedule, error)

	// ReadClaimTTL returns the configured claim TTL.
	ReadClaimTTL() time.Duration

	// ReadClaimDelay returns the configured claim delay.
	ReadClaimDelay() time.Duration

	// IsFunctionLocked reports whether the function lock is in place
	// for the given function.
	IsFunctionLocked(functionID [16]byte) bool
}

// HubReader abstracts reading binary availability from zombie-hub.
type HubReader interface {
	// HostsWithBinary returns the host IDs that have the binary for the
	// given function.
	HostsWithBinary(functionID [16]byte) [][16]byte
}

// FunctionSchedule represents a function's cron schedule configuration.
type FunctionSchedule struct {
	// FunctionID uniquely identifies the function.
	FunctionID [16]byte

	// CronExpr is the raw cron expression (5-field: minute hour day month weekday).
	CronExpr []byte

	// RetriesEnabled indicates whether retries are enabled for this schedule.
	RetriesEnabled bool

	// RetryCount is the maximum number of retries when retries are enabled.
	RetryCount uint32

	// RetryInterval is the delay between retries.
	RetryInterval time.Duration
}

// Errors returned by schedule operations.
var (
	// ErrInvalidCronExpr is returned when a cron expression cannot be parsed.
	ErrInvalidCronExpr = errors.New("cron: invalid cron expression")

	// ErrNoFields is returned when a cron expression has no fields.
	ErrNoFields = errors.New("cron: expression has no fields")

	// ErrWrongFieldCount is returned when a cron expression does not have
	// exactly five fields.
	ErrWrongFieldCount = errors.New("cron: expression must have exactly 5 fields")
)

// CronField represents a parsed field of a cron expression.
type CronField struct {
	// Values is the set of valid values for this field.
	Values []int
}

// CronExpression represents a parsed 5-field cron expression.
type CronExpression struct {
	// Minute holds the minute values (0-59).
	Minute CronField
	// Hour holds the hour values (0-23).
	Hour CronField
	// Day holds the day-of-month values (1-31).
	Day CronField
	// Month holds the month values (1-12).
	Month CronField
	// Weekday holds the day-of-week values (0-6, 0=Sunday).
	Weekday CronField
}

// ParseCronExpression parses a 5-field cron expression (minute hour day month weekday).
// All times are evaluated in UTC.
func ParseCronExpression(expr []byte) (*CronExpression, error) {
	fields := splitFields(expr)
	if len(fields) != 5 {
		if len(fields) == 0 {
			return nil, ErrNoFields
		}
		return nil, ErrWrongFieldCount
	}

	minute, err := parseField(fields[0], 0, 59)
	if err != nil {
		return nil, err
	}
	hour, err := parseField(fields[1], 0, 23)
	if err != nil {
		return nil, err
	}
	day, err := parseField(fields[2], 1, 31)
	if err != nil {
		return nil, err
	}
	month, err := parseField(fields[3], 1, 12)
	if err != nil {
		return nil, err
	}
	weekday, err := parseField(fields[4], 0, 6)
	if err != nil {
		return nil, err
	}

	return &CronExpression{
		Minute:  CronField{Values: minute},
		Hour:    CronField{Values: hour},
		Day:     CronField{Values: day},
		Month:   CronField{Values: month},
		Weekday: CronField{Values: weekday},
	}, nil
}

// Matches reports whether the given UTC time matches this cron expression.
func (c *CronExpression) Matches(t time.Time) bool {
	t = t.UTC()
	return contains(c.Minute.Values, t.Minute()) &&
		contains(c.Hour.Values, t.Hour()) &&
		contains(c.Day.Values, t.Day()) &&
		contains(c.Month.Values, int(t.Month())) &&
		contains(c.Weekday.Values, int(t.Weekday()))
}

// NextAfter returns the next time after the given time that matches this
// cron expression. It searches up to 366 days ahead and returns the zero
// time if no match is found.
func (c *CronExpression) NextAfter(after time.Time) time.Time {
	after = after.UTC()
	// Start from the next minute.
	t := after.Truncate(time.Minute).Add(time.Minute)

	// Search up to 366 days ahead.
	limit := after.Add(366 * 24 * time.Hour)
	for t.Before(limit) {
		if !contains(c.Month.Values, int(t.Month())) {
			// Skip to next month.
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, time.UTC)
			continue
		}
		if !contains(c.Day.Values, t.Day()) || !contains(c.Weekday.Values, int(t.Weekday())) {
			// Skip to next day.
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, time.UTC)
			continue
		}
		if !contains(c.Hour.Values, t.Hour()) {
			// Skip to next hour.
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, time.UTC)
			continue
		}
		if !contains(c.Minute.Values, t.Minute()) {
			t = t.Add(time.Minute)
			continue
		}
		return t
	}
	return time.Time{}
}

// splitFields splits a cron expression into whitespace-separated fields.
func splitFields(expr []byte) [][]byte {
	var fields [][]byte
	i := 0
	for i < len(expr) {
		// Skip whitespace.
		for i < len(expr) && (expr[i] == ' ' || expr[i] == '\t') {
			i++
		}
		if i >= len(expr) {
			break
		}
		start := i
		for i < len(expr) && expr[i] != ' ' && expr[i] != '\t' {
			i++
		}
		fields = append(fields, expr[start:i])
	}
	return fields
}

// parseField parses a single cron field into a list of valid values.
// Supports: *, ranges (1-5), steps (*/2, 1-5/2), lists (1,3,5), single values.
func parseField(field []byte, min, max int) ([]int, error) {
	if len(field) == 0 {
		return nil, ErrInvalidCronExpr
	}

	var result []int
	parts := splitComma(field)
	for _, part := range parts {
		vals, err := parseFieldPart(part, min, max)
		if err != nil {
			return nil, err
		}
		result = append(result, vals...)
	}

	if len(result) == 0 {
		return nil, ErrInvalidCronExpr
	}

	// Deduplicate.
	seen := make(map[int]bool)
	deduped := make([]int, 0, len(result))
	for _, v := range result {
		if !seen[v] {
			seen[v] = true
			deduped = append(deduped, v)
		}
	}
	return deduped, nil
}

// parseFieldPart parses one comma-separated part of a cron field.
func parseFieldPart(part []byte, min, max int) ([]int, error) {
	// Check for step.
	slashIdx := indexByte(part, '/')
	if slashIdx >= 0 {
		return parseStep(part[:slashIdx], part[slashIdx+1:], min, max)
	}

	// Check for range.
	dashIdx := indexByte(part, '-')
	if dashIdx >= 0 {
		return parseRange(part[:dashIdx], part[dashIdx+1:], min, max)
	}

	// Wildcard.
	if len(part) == 1 && part[0] == '*' {
		vals := make([]int, 0, max-min+1)
		for i := min; i <= max; i++ {
			vals = append(vals, i)
		}
		return vals, nil
	}

	// Single value.
	v, err := parseUint(part)
	if err != nil {
		return nil, ErrInvalidCronExpr
	}
	if v < min || v > max {
		return nil, ErrInvalidCronExpr
	}
	return []int{v}, nil
}

// parseStep parses a step expression like */2 or 1-5/2.
func parseStep(base, stepPart []byte, min, max int) ([]int, error) {
	step, err := parseUint(stepPart)
	if err != nil || step == 0 {
		return nil, ErrInvalidCronExpr
	}

	var rangeMin, rangeMax int
	if len(base) == 1 && base[0] == '*' {
		rangeMin = min
		rangeMax = max
	} else {
		dashIdx := indexByte(base, '-')
		if dashIdx >= 0 {
			rangeMin, err = parseUint(base[:dashIdx])
			if err != nil {
				return nil, ErrInvalidCronExpr
			}
			rangeMax, err = parseUint(base[dashIdx+1:])
			if err != nil {
				return nil, ErrInvalidCronExpr
			}
		} else {
			rangeMin, err = parseUint(base)
			if err != nil {
				return nil, ErrInvalidCronExpr
			}
			rangeMax = max
		}
	}

	if rangeMin < min || rangeMax > max || rangeMin > rangeMax {
		return nil, ErrInvalidCronExpr
	}

	var vals []int
	for i := rangeMin; i <= rangeMax; i += step {
		vals = append(vals, i)
	}
	return vals, nil
}

// parseRange parses a range expression like 1-5.
func parseRange(startPart, endPart []byte, min, max int) ([]int, error) {
	start, err := parseUint(startPart)
	if err != nil {
		return nil, ErrInvalidCronExpr
	}
	end, err := parseUint(endPart)
	if err != nil {
		return nil, ErrInvalidCronExpr
	}
	if start < min || end > max || start > end {
		return nil, ErrInvalidCronExpr
	}

	vals := make([]int, 0, end-start+1)
	for i := start; i <= end; i++ {
		vals = append(vals, i)
	}
	return vals, nil
}

// splitComma splits a byte slice by commas.
func splitComma(b []byte) [][]byte {
	var parts [][]byte
	start := 0
	for i := 0; i < len(b); i++ {
		if b[i] == ',' {
			parts = append(parts, b[start:i])
			start = i + 1
		}
	}
	parts = append(parts, b[start:])
	return parts
}

// indexByte returns the index of the first occurrence of c in b, or -1.
func indexByte(b []byte, c byte) int {
	for i, v := range b {
		if v == c {
			return i
		}
	}
	return -1
}

// parseUint parses a byte slice as an unsigned integer.
func parseUint(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, ErrInvalidCronExpr
	}
	n := 0
	for _, c := range b {
		if c < '0' || c > '9' {
			return 0, ErrInvalidCronExpr
		}
		n = n*10 + int(c-'0')
	}
	return n, nil
}

// contains reports whether the slice contains the value.
func contains(vals []int, v int) bool {
	for _, val := range vals {
		if val == v {
			return true
		}
	}
	return false
}

// ScheduleEvaluator evaluates function schedules and determines when
// invocations are due.
type ScheduleEvaluator struct {
	mu        sync.Mutex
	schedules map[[16]byte]*parsedSchedule
	cfg       CfgReader
	now       func() time.Time
}

// parsedSchedule is a schedule with its parsed cron expression.
type parsedSchedule struct {
	schedule FunctionSchedule
	expr     *CronExpression
}

// NewScheduleEvaluator creates a schedule evaluator.
func NewScheduleEvaluator(cfg CfgReader) *ScheduleEvaluator {
	return &ScheduleEvaluator{
		schedules: make(map[[16]byte]*parsedSchedule),
		cfg:       cfg,
		now:       func() time.Time { return time.Now().UTC() },
	}
}

// Refresh re-reads schedules from zombie-cfg and updates the internal state.
func (se *ScheduleEvaluator) Refresh() error {
	schedules, err := se.cfg.ReadSchedules()
	if err != nil {
		return err
	}

	parsed := make(map[[16]byte]*parsedSchedule, len(schedules))
	for _, s := range schedules {
		expr, parseErr := ParseCronExpression(s.CronExpr)
		if parseErr != nil {
			continue // skip invalid schedules
		}
		sc := s
		parsed[s.FunctionID] = &parsedSchedule{
			schedule: sc,
			expr:     expr,
		}
	}

	se.mu.Lock()
	se.schedules = parsed
	se.mu.Unlock()
	return nil
}

// DueInvocation represents a function invocation that is due.
type DueInvocation struct {
	// FunctionID identifies the function.
	FunctionID [16]byte

	// ScheduledTime is the UTC time the invocation was due.
	ScheduledTime time.Time

	// Schedule is the full schedule configuration.
	Schedule FunctionSchedule
}

// DueAt returns all invocations that are due at the given time.
func (se *ScheduleEvaluator) DueAt(t time.Time) []DueInvocation {
	t = t.UTC()
	se.mu.Lock()
	defer se.mu.Unlock()

	var due []DueInvocation
	for _, ps := range se.schedules {
		if ps.expr.Matches(t) {
			due = append(due, DueInvocation{
				FunctionID:    ps.schedule.FunctionID,
				ScheduledTime: t.Truncate(time.Minute),
				Schedule:      ps.schedule,
			})
		}
	}
	return due
}

// ScheduleCount returns the number of loaded schedules.
func (se *ScheduleEvaluator) ScheduleCount() int {
	se.mu.Lock()
	defer se.mu.Unlock()
	return len(se.schedules)
}
