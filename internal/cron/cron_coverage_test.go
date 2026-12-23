package cron

import (
	"testing"
	"time"
)

// TestRenewAllWithClaims verifies RenewAll renews claims with a quorum.
func TestRenewAllWithClaims(t *testing.T) {
	now := time.Now()
	store := NewClaimStore(30 * time.Second)
	store.now = func() time.Time { return now }
	renewer := newMockClaimRenewer()
	invoker := NewInvocationManager(makeID(10), newMockZombiedClient(), &mockInvocationRecorder{})

	rm := NewRenewalManager(makeID(10), store, renewer, invoker, 30*time.Second)

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	host := makeID(10)

	// Set up a claim with grants.
	_, _ = store.RequestClaim(key, host, 0)
	for i := byte(1); i <= 3; i++ {
		_ = store.AddGrant(key, makeID(i), host)
	}

	rm.TrackClaim(key)

	// RenewAll with 5 total hosts (quorum=3).
	renewed := rm.RenewAll(5)
	if renewed != 1 {
		t.Errorf("renewed = %d, want 1", renewed)
	}
}

// TestRenewAllNoClaimInStore verifies RenewAll skips missing claims.
func TestRenewAllNoClaimInStore(t *testing.T) {
	store := NewClaimStore(30 * time.Second)
	renewer := newMockClaimRenewer()
	invoker := NewInvocationManager(makeID(10), newMockZombiedClient(), &mockInvocationRecorder{})

	rm := NewRenewalManager(makeID(10), store, renewer, invoker, 30*time.Second)

	key := ClaimKey{FunctionID: makeID(99), ScheduledTime: time.Now()}
	rm.TrackClaim(key)

	renewed := rm.RenewAll(5)
	if renewed != 0 {
		t.Errorf("renewed = %d, want 0", renewed)
	}
}

// TestRequestClaimAllGrantsExpired verifies that an expired claim can be
// re-requested.
func TestRequestClaimAllGrantsExpired(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(5 * time.Second)
	cs.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	host1 := makeID(10)
	host2 := makeID(20)

	_, _ = cs.RequestClaim(key, host1, 0)
	_ = cs.AddGrant(key, makeID(1), host1)

	// Expire grants.
	now = now.Add(10 * time.Second)

	// Second host should be able to request now that grants expired.
	claim, err := cs.RequestClaim(key, host2, 0)
	if err != nil {
		t.Fatalf("expected no error after grants expired, got %v", err)
	}
	if claim.HolderID != host2 {
		t.Errorf("holder = %v, want %v", claim.HolderID, host2)
	}
}

// TestReleaseCaimMissingKey verifies ReleaseClaim with missing key is a no-op.
func TestReleaseClaimMissingKey(t *testing.T) {
	cs := NewClaimStore(30 * time.Second)
	key := ClaimKey{FunctionID: makeID(99), ScheduledTime: time.Now()}
	// Should not panic.
	cs.ReleaseClaim(key, makeID(10))
}

// TestAddGrantMissingClaim verifies AddGrant with missing claim.
func TestAddGrantMissingClaim(t *testing.T) {
	cs := NewClaimStore(30 * time.Second)
	key := ClaimKey{FunctionID: makeID(99), ScheduledTime: time.Now()}
	err := cs.AddGrant(key, makeID(1), makeID(10))
	if err != ErrClaimAlreadyRecorded {
		t.Errorf("expected ErrClaimAlreadyRecorded, got %v", err)
	}
}

// TestSchedulerHandleDueInvocationNilDeps verifies nil dependency handling.
func TestSchedulerHandleDueInvocationNilDeps(t *testing.T) {
	s := NewScheduler(makeID(10))
	inv := DueInvocation{
		FunctionID:    makeID(1),
		ScheduledTime: time.Now().UTC(),
	}
	// Should not panic with nil hub/cfg.
	s.handleDueInvocation(inv)
}

// TestSchedulerHandleDueInvocationAlreadyRecorded verifies that already-recorded
// invocations are skipped.
func TestSchedulerHandleDueInvocationAlreadyRecorded(t *testing.T) {
	now := time.Now().UTC()
	s := NewScheduler(makeID(10))

	cfg := &mockCfgReader{claimDelay: time.Millisecond}
	hub := &mockHubReader{
		hosts: map[[16]byte][][16]byte{
			makeID(1): {makeID(10)},
		},
	}
	s.SetCfgReader(cfg)
	s.SetHubReader(hub)

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	_, _ = s.claims.RequestClaim(key, makeID(10), 0)
	_ = s.claims.SetState(key, makeID(10), ClaimStateStarted)

	inv := DueInvocation{
		FunctionID:    makeID(1),
		ScheduledTime: now,
	}
	s.handleDueInvocation(inv)

	// No new claim should be created (still the old one).
	all := s.claims.AllClaims()
	if len(all) != 1 {
		t.Errorf("claims = %d, want 1", len(all))
	}
}

// TestSchedulerHandleDueInvocationHostNotInList verifies that a host not in
// the binary list skips.
func TestSchedulerHandleDueInvocationHostNotInList(t *testing.T) {
	s := NewScheduler(makeID(99)) // host 99 not in list

	cfg := &mockCfgReader{claimDelay: time.Millisecond}
	hub := &mockHubReader{
		hosts: map[[16]byte][][16]byte{
			makeID(1): {makeID(10), makeID(20)}, // host 99 not here
		},
	}
	s.SetCfgReader(cfg)
	s.SetHubReader(hub)

	inv := DueInvocation{
		FunctionID:    makeID(1),
		ScheduledTime: time.Now().UTC(),
	}
	s.handleDueInvocation(inv)

	all := s.claims.AllClaims()
	if len(all) != 0 {
		t.Errorf("claims = %d, want 0", len(all))
	}
}

// TestNextAfterMonthSkip verifies NextAfter when month doesn't match.
func TestNextAfterMonthSkip(t *testing.T) {
	// Only match in December.
	expr, err := ParseCronExpression([]byte("0 0 1 12 *"))
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	after := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	next := expr.NextAfter(after)
	expected := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if !next.Equal(expected) {
		t.Errorf("next = %v, want %v", next, expected)
	}
}

// TestNextAfterDaySkip verifies NextAfter when day doesn't match.
func TestNextAfterDaySkip(t *testing.T) {
	// Only on the 15th.
	expr, err := ParseCronExpression([]byte("0 0 15 * *"))
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	after := time.Date(2026, 6, 16, 0, 0, 0, 0, time.UTC)
	next := expr.NextAfter(after)
	expected := time.Date(2026, 7, 15, 0, 0, 0, 0, time.UTC)
	if !next.Equal(expected) {
		t.Errorf("next = %v, want %v", next, expected)
	}
}

// TestNextAfterHourSkip verifies NextAfter when hour doesn't match.
func TestNextAfterHourSkip(t *testing.T) {
	// Only at hour 18.
	expr, err := ParseCronExpression([]byte("0 18 * * *"))
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	after := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	next := expr.NextAfter(after)
	expected := time.Date(2026, 6, 15, 18, 0, 0, 0, time.UTC)
	if !next.Equal(expected) {
		t.Errorf("next = %v, want %v", next, expected)
	}
}

// TestParseStepWithRange verifies step parsing with explicit range base.
func TestParseStepWithRange(t *testing.T) {
	// 10-20/5 should give 10,15,20
	vals, err := parseField([]byte("10-20/5"), 0, 59)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	expected := []int{10, 15, 20}
	if len(vals) != len(expected) {
		t.Fatalf("vals = %v, want %v", vals, expected)
	}
	for _, v := range expected {
		if !contains(vals, v) {
			t.Errorf("missing value %d", v)
		}
	}
}

// TestParseStepWithSingleBase verifies step from single value base.
func TestParseStepWithSingleBase(t *testing.T) {
	// 5/10 means 5,15,25,35,45,55
	vals, err := parseField([]byte("5/10"), 0, 59)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	expected := []int{5, 15, 25, 35, 45, 55}
	if len(vals) != len(expected) {
		t.Fatalf("vals = %v, want %v", vals, expected)
	}
}

// TestParseStepInvalidStep verifies that step=0 is rejected.
func TestParseStepInvalidStep(t *testing.T) {
	_, err := parseField([]byte("*/0"), 0, 59)
	if err == nil {
		t.Error("expected error for step=0")
	}
}

// TestParseStepRangeOutOfBounds verifies out-of-bounds range in step.
func TestParseStepRangeOutOfBounds(t *testing.T) {
	_, err := parseField([]byte("0-100/5"), 0, 59)
	if err == nil {
		t.Error("expected error for range out of bounds")
	}
}

// TestParseRangeOutOfBoundsStart verifies start > max is rejected.
func TestParseRangeOutOfBoundsStart(t *testing.T) {
	_, err := parseField([]byte("60-70"), 0, 59)
	if err == nil {
		t.Error("expected error for start out of bounds")
	}
}

// TestWaitAndRecordNoRunningInvocation verifies WaitAndRecord when no
// invocation was started.
func TestWaitAndRecordNoRunningInvocation(t *testing.T) {
	zombied := newMockZombiedClient()
	recorder := &mockInvocationRecorder{}
	hostID := makeID(10)

	im := NewInvocationManager(hostID, zombied, recorder)
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	// WaitAndRecord without starting should still work.
	result, err := im.WaitAndRecord(makeID(1), key)
	if err != nil {
		t.Fatalf("WaitAndRecord error: %v", err)
	}
	if !result.Success {
		t.Error("expected success for exit code 0")
	}
}

// TestRenewClaimNotTracked verifies renewing an untracked claim.
func TestRenewClaimNotTracked(t *testing.T) {
	store := NewClaimStore(30 * time.Second)
	renewer := newMockClaimRenewer()
	invoker := NewInvocationManager(makeID(10), newMockZombiedClient(), &mockInvocationRecorder{})

	rm := NewRenewalManager(makeID(10), store, renewer, invoker, 30*time.Second)

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}
	hosts := [][16]byte{makeID(1)}

	// Should work even if not tracked (just doesn't update state).
	count, err := rm.RenewClaim(key, hosts)
	if err != nil {
		t.Fatalf("RenewClaim error: %v", err)
	}
	if count != 1 {
		t.Errorf("count = %d, want 1", count)
	}
}

// TestParseFieldEmpty verifies that empty field returns error.
func TestParseFieldEmpty(t *testing.T) {
	_, err := parseField([]byte(""), 0, 59)
	if err == nil {
		t.Error("expected error for empty field")
	}
}

// TestSchedulerTickNonZeroSecond verifies tick at non-zero second.
func TestSchedulerTickNonZeroSecond(t *testing.T) {
	s := NewScheduler(makeID(10))
	cfg := &mockCfgReader{
		schedules: []FunctionSchedule{
			{FunctionID: makeID(1), CronExpr: []byte("* * * * *")},
		},
	}
	s.SetCfgReader(cfg)

	// Tick at :30 should not trigger refresh or evaluate.
	t1 := time.Date(2026, 6, 15, 12, 0, 30, 0, time.UTC)
	s.tick(t1)

	// Evaluator should not have refreshed.
	if s.evaluator.ScheduleCount() != 0 {
		t.Errorf("schedule count = %d, want 0 (not refreshed at :30)", s.evaluator.ScheduleCount())
	}
}

// TestAllGrantsExpiredEmpty verifies allGrantsExpired with empty grants.
func TestAllGrantsExpiredEmpty(t *testing.T) {
	cs := NewClaimStore(30 * time.Second)
	claim := &Claim{
		Grants: make(map[[16]byte]*Grant),
	}
	if !cs.allGrantsExpired(claim) {
		t.Error("expected all grants expired for empty grants")
	}
}

// TestAllGrantsExpiredWithActive verifies allGrantsExpired with active grant.
func TestAllGrantsExpiredWithActive(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(30 * time.Second)
	cs.now = func() time.Time { return now }
	claim := &Claim{
		Grants: map[[16]byte]*Grant{
			makeID(1): {ExpiresAt: now.Add(10 * time.Second)},
		},
	}
	if cs.allGrantsExpired(claim) {
		t.Error("expected not all expired with active grant")
	}
}

// TestAllGrantsExpiredAllExpired verifies allGrantsExpired after expiry.
func TestAllGrantsExpiredAllExpired(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(30 * time.Second)
	cs.now = func() time.Time { return now.Add(60 * time.Second) }
	claim := &Claim{
		Grants: map[[16]byte]*Grant{
			makeID(1): {ExpiresAt: now.Add(10 * time.Second)},
			makeID(2): {ExpiresAt: now.Add(20 * time.Second)},
		},
	}
	if !cs.allGrantsExpired(claim) {
		t.Error("expected all grants expired")
	}
}

// TestNewScheduleEvaluatorNow verifies the evaluator uses UTC.
func TestNewScheduleEvaluatorNow(t *testing.T) {
	cfg := &mockCfgReader{}
	eval := NewScheduleEvaluator(cfg)
	now := eval.now()
	if now.Location() != time.UTC {
		t.Errorf("now location = %v, want UTC", now.Location())
	}
}

// TestCheckExpiryStopError verifies CheckExpiry handles stop errors.
func TestCheckExpiryStopError(t *testing.T) {
	now := time.Now()
	store := NewClaimStore(10 * time.Second)
	renewer := newMockClaimRenewer()
	zombied := newMockZombiedClient()
	zombied.stopErr = ErrRenewalFailed
	recorder := &mockInvocationRecorder{}
	invoker := NewInvocationManager(makeID(10), zombied, recorder)

	rm := NewRenewalManager(makeID(10), store, renewer, invoker, 10*time.Second)
	rm.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	_ = invoker.StartInvocation(makeID(1), key, 0)
	rm.TrackClaim(key)

	// Advance past half TTL.
	now = now.Add(6 * time.Second)

	// Stop should fail, so it should not appear in stopped list.
	stopped := rm.CheckExpiry()
	if len(stopped) != 0 {
		t.Errorf("stopped = %d, want 0 (stop failed)", len(stopped))
	}
}

// TestRenewClaimAllFail verifies renewing when all hosts fail.
func TestRenewClaimAllFail(t *testing.T) {
	store := NewClaimStore(30 * time.Second)
	renewer := newMockClaimRenewer()
	renewer.failHosts[makeID(1)] = true
	renewer.failHosts[makeID(2)] = true
	renewer.failHosts[makeID(3)] = true
	invoker := NewInvocationManager(makeID(10), newMockZombiedClient(), &mockInvocationRecorder{})

	rm := NewRenewalManager(makeID(10), store, renewer, invoker, 30*time.Second)
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}
	rm.TrackClaim(key)

	hosts := [][16]byte{makeID(1), makeID(2), makeID(3)}
	count, _ := rm.RenewClaim(key, hosts)
	if count != 0 {
		t.Errorf("renewed count = %d, want 0", count)
	}
}

// TestParseStepInvalidStepPart verifies non-numeric step is rejected.
func TestParseStepInvalidStepPart(t *testing.T) {
	_, err := parseField([]byte("*/abc"), 0, 59)
	if err == nil {
		t.Error("expected error for non-numeric step")
	}
}

// TestParseStepInvalidRangeParts verifies invalid range in step base.
func TestParseStepInvalidRangeParts(t *testing.T) {
	_, err := parseField([]byte("abc-def/2"), 0, 59)
	if err == nil {
		t.Error("expected error for invalid range parts")
	}
}

// TestParseStepInvalidRangeEnd verifies invalid range end in step.
func TestParseStepInvalidRangeEnd(t *testing.T) {
	_, err := parseField([]byte("1-abc/2"), 0, 59)
	if err == nil {
		t.Error("expected error for invalid range end")
	}
}

// TestParseStepRangeReversed verifies reversed range in step.
func TestParseStepRangeReversed(t *testing.T) {
	_, err := parseField([]byte("10-5/2"), 0, 59)
	if err == nil {
		t.Error("expected error for reversed range")
	}
}

// TestParseStepSingleBaseInvalid verifies invalid single base in step.
func TestParseStepSingleBaseInvalid(t *testing.T) {
	_, err := parseField([]byte("abc/2"), 0, 59)
	if err == nil {
		t.Error("expected error for invalid single base")
	}
}

// TestParseRangeInvalidStart verifies invalid start in range.
func TestParseRangeInvalidStart(t *testing.T) {
	_, err := parseField([]byte("abc-5"), 0, 59)
	if err == nil {
		t.Error("expected error for invalid range start")
	}
}

// TestParseRangeInvalidEnd verifies invalid end in range.
func TestParseRangeInvalidEnd(t *testing.T) {
	_, err := parseField([]byte("1-abc"), 0, 59)
	if err == nil {
		t.Error("expected error for invalid range end")
	}
}

// TestParseUintEmpty verifies parseUint with empty input.
func TestParseUintEmpty(t *testing.T) {
	_, err := parseUint([]byte(""))
	if err == nil {
		t.Error("expected error for empty input")
	}
}

// TestParseUintNonDigit verifies parseUint with non-digit.
func TestParseUintNonDigit(t *testing.T) {
	_, err := parseUint([]byte("12a"))
	if err == nil {
		t.Error("expected error for non-digit")
	}
}

// TestWaitAndRecordZombiedError verifies WaitAndRecord with zombied error.
func TestWaitAndRecordZombiedError(t *testing.T) {
	zombied := newMockZombiedClient()
	zombied.waitErr = ErrRecordFailed
	recorder := &mockInvocationRecorder{}
	hostID := makeID(10)

	im := NewInvocationManager(hostID, zombied, recorder)
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	_ = im.StartInvocation(makeID(1), key, 0)
	result, err := im.WaitAndRecord(makeID(1), key)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Success {
		t.Error("expected failed result for zombied error")
	}
}

// TestRefreshAllWithError verifies RefreshAll counts correctly with errors.
func TestRefreshAllWithError(t *testing.T) {
	writer := newMockFastMapWriter()
	ft := NewFastMapTracker(makeID(10), writer)

	for i := byte(1); i <= 3; i++ {
		key := ClaimKey{FunctionID: makeID(i), ScheduledTime: time.Now()}
		_ = ft.AddRow(key, makeID(100+i), makeID(i))
	}

	// Make touch fail for all.
	writer.touchErr = ErrRecordFailed
	refreshed := ft.RefreshAll()
	if refreshed != 0 {
		t.Errorf("refreshed = %d, want 0", refreshed)
	}
}

// TestSchedulerHandleDueInvocationFirstHost verifies the first host creates
// a claim immediately.
func TestSchedulerHandleDueInvocationFirstHost(t *testing.T) {
	now := time.Now().UTC()

	// Find which host would be first for this function and time.
	hosts := [][16]byte{makeID(10), makeID(20)}
	first, _ := FirstHost(makeID(1), now, hosts)

	s := NewScheduler(first)

	cfg := &mockCfgReader{claimDelay: time.Millisecond}
	hub := &mockHubReader{
		hosts: map[[16]byte][][16]byte{
			makeID(1): hosts,
		},
	}
	s.SetCfgReader(cfg)
	s.SetHubReader(hub)

	inv := DueInvocation{
		FunctionID:    makeID(1),
		ScheduledTime: now,
	}
	s.handleDueInvocation(inv)

	all := s.claims.AllClaims()
	if len(all) != 1 {
		t.Errorf("claims = %d, want 1", len(all))
	}
}
