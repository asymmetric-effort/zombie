package cron

import (
	"testing"
	"time"
)

// TestParseCronExpressionWildcard verifies that * matches all values.
func TestParseCronExpressionWildcard(t *testing.T) {
	expr, err := ParseCronExpression([]byte("* * * * *"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(expr.Minute.Values) != 60 {
		t.Errorf("minute values = %d, want 60", len(expr.Minute.Values))
	}
	if len(expr.Hour.Values) != 24 {
		t.Errorf("hour values = %d, want 24", len(expr.Hour.Values))
	}
	if len(expr.Day.Values) != 31 {
		t.Errorf("day values = %d, want 31", len(expr.Day.Values))
	}
	if len(expr.Month.Values) != 12 {
		t.Errorf("month values = %d, want 12", len(expr.Month.Values))
	}
	if len(expr.Weekday.Values) != 7 {
		t.Errorf("weekday values = %d, want 7", len(expr.Weekday.Values))
	}
}

// TestParseCronExpressionSpecific verifies parsing specific values.
func TestParseCronExpressionSpecific(t *testing.T) {
	expr, err := ParseCronExpression([]byte("30 2 15 6 3"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(expr.Minute.Values) != 1 || expr.Minute.Values[0] != 30 {
		t.Errorf("minute = %v, want [30]", expr.Minute.Values)
	}
	if len(expr.Hour.Values) != 1 || expr.Hour.Values[0] != 2 {
		t.Errorf("hour = %v, want [2]", expr.Hour.Values)
	}
	if len(expr.Day.Values) != 1 || expr.Day.Values[0] != 15 {
		t.Errorf("day = %v, want [15]", expr.Day.Values)
	}
	if len(expr.Month.Values) != 1 || expr.Month.Values[0] != 6 {
		t.Errorf("month = %v, want [6]", expr.Month.Values)
	}
	if len(expr.Weekday.Values) != 1 || expr.Weekday.Values[0] != 3 {
		t.Errorf("weekday = %v, want [3]", expr.Weekday.Values)
	}
}

// TestParseCronExpressionRange verifies parsing range expressions.
func TestParseCronExpressionRange(t *testing.T) {
	expr, err := ParseCronExpression([]byte("0-5 * * * *"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(expr.Minute.Values) != 6 {
		t.Errorf("minute values = %d, want 6", len(expr.Minute.Values))
	}
	for i := 0; i <= 5; i++ {
		if !contains(expr.Minute.Values, i) {
			t.Errorf("minute values missing %d", i)
		}
	}
}

// TestParseCronExpressionStep verifies parsing step expressions.
func TestParseCronExpressionStep(t *testing.T) {
	expr, err := ParseCronExpression([]byte("*/15 * * * *"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected := []int{0, 15, 30, 45}
	if len(expr.Minute.Values) != len(expected) {
		t.Fatalf("minute values = %v, want %v", expr.Minute.Values, expected)
	}
	for _, v := range expected {
		if !contains(expr.Minute.Values, v) {
			t.Errorf("minute values missing %d", v)
		}
	}
}

// TestParseCronExpressionList verifies parsing comma-separated lists.
func TestParseCronExpressionList(t *testing.T) {
	expr, err := ParseCronExpression([]byte("0,30 * * * *"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(expr.Minute.Values) != 2 {
		t.Fatalf("minute values = %d, want 2", len(expr.Minute.Values))
	}
	if !contains(expr.Minute.Values, 0) || !contains(expr.Minute.Values, 30) {
		t.Errorf("minute values = %v, want [0, 30]", expr.Minute.Values)
	}
}

// TestParseCronExpressionRangeStep verifies parsing range/step combos.
func TestParseCronExpressionRangeStep(t *testing.T) {
	expr, err := ParseCronExpression([]byte("1-10/3 * * * *"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected := []int{1, 4, 7, 10}
	if len(expr.Minute.Values) != len(expected) {
		t.Fatalf("minute values = %v, want %v", expr.Minute.Values, expected)
	}
	for _, v := range expected {
		if !contains(expr.Minute.Values, v) {
			t.Errorf("minute values missing %d", v)
		}
	}
}

// TestParseCronExpressionInvalid verifies that invalid expressions are rejected.
func TestParseCronExpressionInvalid(t *testing.T) {
	cases := [][]byte{
		[]byte(""),
		[]byte("* * *"),
		[]byte("* * * * * *"),
		[]byte("60 * * * *"),
		[]byte("* 24 * * *"),
		[]byte("* * 32 * *"),
		[]byte("* * * 13 *"),
		[]byte("* * * * 7"),
		[]byte("abc * * * *"),
		[]byte("*/0 * * * *"),
		[]byte("5-2 * * * *"),
	}
	for _, c := range cases {
		_, err := ParseCronExpression(c)
		if err == nil {
			t.Errorf("expected error for %q, got nil", c)
		}
	}
}

// TestCronExpressionMatches verifies the Matches method.
func TestCronExpressionMatches(t *testing.T) {
	expr, err := ParseCronExpression([]byte("30 2 * * *"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should match 02:30 UTC on any day.
	match := time.Date(2026, 6, 15, 2, 30, 0, 0, time.UTC)
	if !expr.Matches(match) {
		t.Error("expected match at 02:30")
	}

	// Should not match 02:31.
	noMatch := time.Date(2026, 6, 15, 2, 31, 0, 0, time.UTC)
	if expr.Matches(noMatch) {
		t.Error("expected no match at 02:31")
	}
}

// TestCronExpressionNextAfter verifies the NextAfter method.
func TestCronExpressionNextAfter(t *testing.T) {
	expr, err := ParseCronExpression([]byte("0 12 * * *"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	after := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	next := expr.NextAfter(after)
	expected := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	if !next.Equal(expected) {
		t.Errorf("next = %v, want %v", next, expected)
	}

	// After noon, should return next day.
	after2 := time.Date(2026, 6, 15, 13, 0, 0, 0, time.UTC)
	next2 := expr.NextAfter(after2)
	expected2 := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)
	if !next2.Equal(expected2) {
		t.Errorf("next = %v, want %v", next2, expected2)
	}
}

// TestCronExpressionMatchesUTC verifies that matching is done in UTC.
func TestCronExpressionMatchesUTC(t *testing.T) {
	expr, err := ParseCronExpression([]byte("0 0 * * *"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Midnight UTC.
	utc := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if !expr.Matches(utc) {
		t.Error("expected match at midnight UTC")
	}

	// Same instant but in a different timezone still matches because we
	// convert to UTC in Matches.
	loc := time.FixedZone("UTC+5", 5*3600)
	nonUTC := time.Date(2026, 1, 1, 5, 0, 0, 0, loc)
	if !expr.Matches(nonUTC) {
		t.Error("expected match when time converts to midnight UTC")
	}
}

// TestScheduleEvaluatorDueAt verifies the evaluator finds due invocations.
func TestScheduleEvaluatorDueAt(t *testing.T) {
	cfg := &mockCfgReader{
		schedules: []FunctionSchedule{
			{
				FunctionID: makeID(1),
				CronExpr:   []byte("30 2 * * *"),
			},
			{
				FunctionID: makeID(2),
				CronExpr:   []byte("0 12 * * *"),
			},
		},
	}

	eval := NewScheduleEvaluator(cfg)
	if err := eval.Refresh(); err != nil {
		t.Fatalf("refresh error: %v", err)
	}

	if eval.ScheduleCount() != 2 {
		t.Fatalf("schedule count = %d, want 2", eval.ScheduleCount())
	}

	// At 02:30, only the first should be due.
	t1 := time.Date(2026, 6, 15, 2, 30, 0, 0, time.UTC)
	due := eval.DueAt(t1)
	if len(due) != 1 {
		t.Fatalf("due at 02:30 = %d, want 1", len(due))
	}
	if due[0].FunctionID != makeID(1) {
		t.Errorf("due function = %v, want %v", due[0].FunctionID, makeID(1))
	}

	// At 12:00, only the second should be due.
	t2 := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	due2 := eval.DueAt(t2)
	if len(due2) != 1 {
		t.Fatalf("due at 12:00 = %d, want 1", len(due2))
	}
	if due2[0].FunctionID != makeID(2) {
		t.Errorf("due function = %v, want %v", due2[0].FunctionID, makeID(2))
	}
}

// TestScheduleEvaluatorInvalidExpression verifies invalid expressions are skipped.
func TestScheduleEvaluatorInvalidExpression(t *testing.T) {
	cfg := &mockCfgReader{
		schedules: []FunctionSchedule{
			{
				FunctionID: makeID(1),
				CronExpr:   []byte("invalid"),
			},
			{
				FunctionID: makeID(2),
				CronExpr:   []byte("0 0 * * *"),
			},
		},
	}

	eval := NewScheduleEvaluator(cfg)
	if err := eval.Refresh(); err != nil {
		t.Fatalf("refresh error: %v", err)
	}

	// Only valid expression should be loaded.
	if eval.ScheduleCount() != 1 {
		t.Errorf("schedule count = %d, want 1", eval.ScheduleCount())
	}
}

// TestParseFieldDedup verifies that duplicate values are removed.
func TestParseFieldDedup(t *testing.T) {
	vals, err := parseField([]byte("1,1,2,2,3"), 0, 59)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(vals) != 3 {
		t.Errorf("values = %v, want 3 unique values", vals)
	}
}

// TestSplitFieldsWhitespace verifies field splitting with varied whitespace.
func TestSplitFieldsWhitespace(t *testing.T) {
	fields := splitFields([]byte("  0  12  *   *  5  "))
	if len(fields) != 5 {
		t.Fatalf("field count = %d, want 5", len(fields))
	}
	if string(fields[0]) != "0" {
		t.Errorf("field[0] = %q, want %q", fields[0], "0")
	}
	if string(fields[4]) != "5" {
		t.Errorf("field[4] = %q, want %q", fields[4], "5")
	}
}

// mockCfgReader implements CfgReader for testing.
type mockCfgReader struct {
	schedules       []FunctionSchedule
	claimTTL        time.Duration
	claimDelay      time.Duration
	lockedFunctions map[[16]byte]bool
}

func (m *mockCfgReader) ReadSchedules() ([]FunctionSchedule, error) {
	return m.schedules, nil
}

func (m *mockCfgReader) ReadClaimTTL() time.Duration {
	if m.claimTTL == 0 {
		return 30 * time.Second
	}
	return m.claimTTL
}

func (m *mockCfgReader) ReadClaimDelay() time.Duration {
	if m.claimDelay == 0 {
		return 5 * time.Second
	}
	return m.claimDelay
}

func (m *mockCfgReader) IsFunctionLocked(functionID [16]byte) bool {
	if m.lockedFunctions == nil {
		return false
	}
	return m.lockedFunctions[functionID]
}

func makeID(b byte) [16]byte {
	var id [16]byte
	id[0] = b
	return id
}
