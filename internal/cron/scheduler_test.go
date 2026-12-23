package cron

import (
	"testing"
	"time"
)

// mockHubReader implements HubReader for testing.
type mockHubReader struct {
	hosts map[[16]byte][][16]byte
}

func (m *mockHubReader) HostsWithBinary(functionID [16]byte) [][16]byte {
	if m.hosts == nil {
		return nil
	}
	return m.hosts[functionID]
}

// TestSchedulerNewScheduler verifies scheduler creation.
func TestSchedulerNewScheduler(t *testing.T) {
	hostID := makeID(10)
	s := NewScheduler(hostID)

	if s.HostID() != hostID {
		t.Errorf("HostID = %v, want %v", s.HostID(), hostID)
	}
}

// TestSchedulerSetDependencies verifies setting dependencies.
func TestSchedulerSetDependencies(t *testing.T) {
	s := NewScheduler(makeID(10))

	cfg := &mockCfgReader{}
	hub := &mockHubReader{}
	zombied := newMockZombiedClient()

	s.SetCfgReader(cfg)
	s.SetHubReader(hub)
	s.SetZombiedClient(zombied)

	// No panic means success.
}

// TestSchedulerTickNilEvaluator verifies tick handles nil evaluator.
func TestSchedulerTickNilEvaluator(t *testing.T) {
	s := NewScheduler(makeID(10))

	// Should not panic with nil evaluator.
	s.tick(time.Now().UTC())
}

// TestSchedulerTickRefresh verifies schedule refresh at second 0.
func TestSchedulerTickRefresh(t *testing.T) {
	s := NewScheduler(makeID(10))

	cfg := &mockCfgReader{
		schedules: []FunctionSchedule{
			{FunctionID: makeID(1), CronExpr: []byte("0 12 * * *")},
		},
	}
	s.SetCfgReader(cfg)

	// Tick at :00 should trigger refresh.
	t0 := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	s.tick(t0)

	if s.evaluator.ScheduleCount() != 1 {
		t.Errorf("schedule count = %d, want 1", s.evaluator.ScheduleCount())
	}
}

// TestSchedulerHandleDueInvocationLocked verifies that locked functions
// are skipped.
func TestSchedulerHandleDueInvocationLocked(t *testing.T) {
	s := NewScheduler(makeID(10))

	cfg := &mockCfgReader{
		lockedFunctions: map[[16]byte]bool{makeID(1): true},
	}
	hub := &mockHubReader{
		hosts: map[[16]byte][][16]byte{
			makeID(1): {makeID(10)},
		},
	}
	s.SetCfgReader(cfg)
	s.SetHubReader(hub)

	inv := DueInvocation{
		FunctionID:    makeID(1),
		ScheduledTime: time.Now().UTC(),
	}

	// Should not panic; function lock prevents claim.
	s.handleDueInvocation(inv)

	// No claim should be created.
	all := s.claims.AllClaims()
	if len(all) != 0 {
		t.Errorf("claims = %d, want 0 (function locked)", len(all))
	}
}

// TestSchedulerHandleDueInvocationNoHosts verifies that invocations without
// available hosts are skipped.
func TestSchedulerHandleDueInvocationNoHosts(t *testing.T) {
	s := NewScheduler(makeID(10))

	cfg := &mockCfgReader{}
	hub := &mockHubReader{
		hosts: map[[16]byte][][16]byte{},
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
		t.Errorf("claims = %d, want 0 (no hosts)", len(all))
	}
}
