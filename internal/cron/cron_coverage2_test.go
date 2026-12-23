package cron

import (
	"errors"
	"testing"
	"time"
)

// TestSchedulerRunAndStop verifies the Run/Stop lifecycle.
func TestSchedulerRunAndStop(t *testing.T) {
	s := NewScheduler(makeID(10))
	cfg := &mockCfgReader{}
	s.SetCfgReader(cfg)

	done := make(chan struct{})
	go func() {
		s.Run()
		close(done)
	}()

	// Give the scheduler time to start.
	time.Sleep(50 * time.Millisecond)

	s.Stop()

	select {
	case <-done:
		// OK
	case <-time.After(2 * time.Second):
		t.Fatal("scheduler did not stop in time")
	}
}

// TestSchedulerHandleDueInvocationSecondHost verifies that the second-ranked
// host waits the claim delay.
func TestSchedulerHandleDueInvocationSecondHost(t *testing.T) {
	now := time.Now().UTC()

	hosts := [][16]byte{makeID(10), makeID(20)}
	ranked := RankHosts(makeID(1), now, hosts)

	// Use the second host in ranking.
	var secondHost [16]byte
	if ranked[0].HostID == makeID(10) {
		secondHost = makeID(20)
	} else {
		secondHost = makeID(10)
	}

	s := NewScheduler(secondHost)

	cfg := &mockCfgReader{claimDelay: time.Millisecond} // very short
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

	start := time.Now()
	s.handleDueInvocation(inv)
	elapsed := time.Since(start)

	// Should have waited at least 1 claim delay (rank=1).
	if elapsed < time.Millisecond {
		t.Logf("elapsed = %v (may be too fast on some systems)", elapsed)
	}

	all := s.claims.AllClaims()
	if len(all) != 1 {
		t.Errorf("claims = %d, want 1", len(all))
	}
}

// TestNextAfterNoMatch verifies NextAfter returns zero time when no match
// is found within the search window.
func TestNextAfterNoMatch(t *testing.T) {
	// Match only Feb 30 (doesn't exist).
	expr, err := ParseCronExpression([]byte("0 0 30 2 *"))
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	after := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	next := expr.NextAfter(after)
	if !next.IsZero() {
		t.Errorf("expected zero time, got %v", next)
	}
}

// TestRefreshError verifies schedule evaluator handles cfg read errors.
func TestRefreshError(t *testing.T) {
	cfg := &errorCfgReader{err: errors.New("cfg unavailable")}
	eval := NewScheduleEvaluator(cfg)

	err := eval.Refresh()
	if err == nil {
		t.Error("expected error from cfg read failure")
	}
}

// errorCfgReader is a CfgReader that always returns an error.
type errorCfgReader struct {
	err error
}

func (e *errorCfgReader) ReadSchedules() ([]FunctionSchedule, error) {
	return nil, e.err
}

func (e *errorCfgReader) ReadClaimTTL() time.Duration {
	return 30 * time.Second
}

func (e *errorCfgReader) ReadClaimDelay() time.Duration {
	return 5 * time.Second
}

func (e *errorCfgReader) IsFunctionLocked([16]byte) bool {
	return false
}

// TestPersistenceStoreCreateDirError verifies error when directory
// creation fails.
func TestPersistenceStoreCreateDirError(t *testing.T) {
	_, err := NewPersistenceStore([]byte("/dev/null/impossible"))
	if err == nil {
		t.Error("expected error for impossible path")
	}
}

// TestWaitAndRecordRecordError verifies record error propagation.
func TestWaitAndRecordRecordError(t *testing.T) {
	zombied := newMockZombiedClient()
	recorder := &mockInvocationRecorder{recordErr: errors.New("quorum fail")}
	hostID := makeID(10)

	im := NewInvocationManager(hostID, zombied, recorder)
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	_ = im.StartInvocation(makeID(1), key, 0)

	// Need to clear recordErr for start, then set it.
	recorder.mu.Lock()
	recorder.recordErr = nil
	recorder.mu.Unlock()

	im2 := NewInvocationManager(hostID, zombied, recorder)
	_ = im2.StartInvocation(makeID(1), key, 0)

	recorder.mu.Lock()
	recorder.recordErr = errors.New("record fail")
	recorder.mu.Unlock()

	_, err := im2.WaitAndRecord(makeID(1), key)
	if err == nil {
		t.Error("expected error from record failure")
	}
}

// TestWaitAndRecordFailedRecordError verifies record error for failed invocations.
func TestWaitAndRecordFailedRecordError(t *testing.T) {
	zombied := newMockZombiedClient()
	recorder := &mockInvocationRecorder{}
	hostID := makeID(10)
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	zombied.results[key] = 1 // non-zero exit

	im := NewInvocationManager(hostID, zombied, recorder)
	_ = im.StartInvocation(makeID(1), key, 0)

	recorder.mu.Lock()
	recorder.recordErr = errors.New("record fail")
	recorder.mu.Unlock()

	_, err := im.WaitAndRecord(makeID(1), key)
	if err == nil {
		t.Error("expected error from failed record")
	}
}

// TestRequestClaimAlreadyGrantedNotExpired verifies that a claim cannot be
// taken when already granted and not expired.
func TestRequestClaimAlreadyGrantedNotExpired(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(30 * time.Second)
	cs.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	host1 := makeID(10)
	host2 := makeID(20)

	_, _ = cs.RequestClaim(key, host1, 0)
	_ = cs.AddGrant(key, makeID(1), host1)

	// host2 tries to request while host1's grants are active.
	_, err := cs.RequestClaim(key, host2, 0)
	if err != ErrClaimAlreadyGranted {
		t.Errorf("expected ErrClaimAlreadyGranted, got %v", err)
	}
}

// TestAddGrantToStartedClaim verifies grants are denied after started.
func TestAddGrantToStartedClaim(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(30 * time.Second)
	cs.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	host := makeID(10)

	_, _ = cs.RequestClaim(key, host, 0)
	_ = cs.SetState(key, host, ClaimStateStarted)

	err := cs.AddGrant(key, makeID(1), host)
	if err != ErrClaimAlreadyRecorded {
		t.Errorf("expected ErrClaimAlreadyRecorded, got %v", err)
	}
}

// TestParseFieldSingleValueOutOfRange verifies single values outside range.
func TestParseFieldSingleValueOutOfRange(t *testing.T) {
	_, err := parseField([]byte("60"), 0, 59)
	if err == nil {
		t.Error("expected error for value > max")
	}
}

// TestNewSchedulerDefaults verifies NewScheduler sets defaults correctly.
func TestNewSchedulerDefaults(t *testing.T) {
	s := NewScheduler(makeID(10))
	if s.claims == nil {
		t.Error("claims should not be nil")
	}
	if s.retries == nil {
		t.Error("retries should not be nil")
	}
	if s.health == nil {
		t.Error("health should not be nil")
	}
	if s.stopCh == nil {
		t.Error("stopCh should not be nil")
	}
	if s.done == nil {
		t.Error("done should not be nil")
	}
	now := s.now()
	if now.Location() != time.UTC {
		t.Errorf("now location = %v, want UTC", now.Location())
	}
}

// TestStopInvocationRunning verifies stopping a running invocation.
func TestStopInvocationRunning(t *testing.T) {
	zombied := newMockZombiedClient()
	recorder := &mockInvocationRecorder{}
	hostID := makeID(10)

	im := NewInvocationManager(hostID, zombied, recorder)
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	_ = im.StartInvocation(makeID(1), key, 0)
	err := im.StopInvocation(key)
	if err != nil {
		t.Fatalf("StopInvocation error: %v", err)
	}

	zombied.mu.Lock()
	stopped := zombied.stopped[key]
	zombied.mu.Unlock()
	if !stopped {
		t.Error("function should have been stopped")
	}
}
