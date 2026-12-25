package lifecycle

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestScheduleOwnerString(t *testing.T) {
	tests := []struct {
		owner ScheduleOwner
		want  string
	}{
		{ScheduleOwnerBlue, "blue"},
		{ScheduleOwnerGreen, "green"},
		{ScheduleOwner(99), "unknown"},
	}
	for _, tt := range tests {
		if got := tt.owner.String(); got != tt.want {
			t.Errorf("ScheduleOwner(%d).String() = %q, want %q", tt.owner, got, tt.want)
		}
	}
}

func TestNewScheduleManager(t *testing.T) {
	sm := NewScheduleManager()
	if sm == nil {
		t.Fatal("expected non-nil")
	}
	if sm.Owner() != ScheduleOwnerBlue {
		t.Error("expected blue owner")
	}
}

func TestRegisterHost(t *testing.T) {
	sm := NewScheduleManager()
	sm.RegisterHost([]byte("h1"))
	if !sm.HostScheduleEnabled([]byte("h1")) {
		t.Error("expected enabled")
	}
}

func TestDisableOnHost(t *testing.T) {
	sm := NewScheduleManager()
	sm.RegisterHost([]byte("h1"))
	cron := newMockCron()

	err := sm.DisableOnHost(context.Background(), []byte("h1"), cron)
	if err != nil {
		t.Fatal(err)
	}
	if sm.HostScheduleEnabled([]byte("h1")) {
		t.Error("expected disabled")
	}
}

func TestDisableOnHostNotFound(t *testing.T) {
	sm := NewScheduleManager()
	cron := newMockCron()

	err := sm.DisableOnHost(context.Background(), []byte("missing"), cron)
	if !errors.Is(err, ErrHostNotFound) {
		t.Errorf("expected ErrHostNotFound, got %v", err)
	}
}

func TestDisableOnHostAlreadyDisabled(t *testing.T) {
	sm := NewScheduleManager()
	sm.RegisterHost([]byte("h1"))
	cron := newMockCron()

	_ = sm.DisableOnHost(context.Background(), []byte("h1"), cron)
	err := sm.DisableOnHost(context.Background(), []byte("h1"), cron)
	if !errors.Is(err, ErrScheduleAlreadyDisabled) {
		t.Errorf("expected ErrScheduleAlreadyDisabled, got %v", err)
	}
}

func TestDisableOnHostCronFails(t *testing.T) {
	sm := NewScheduleManager()
	sm.RegisterHost([]byte("h1"))
	cron := newMockCron()
	cron.disableSchedulesFn = func() error { return errMock }

	err := sm.DisableOnHost(context.Background(), []byte("h1"), cron)
	if !errors.Is(err, ErrScheduleHandoffFailed) {
		t.Errorf("expected ErrScheduleHandoffFailed, got %v", err)
	}
}

func TestEnableOnHost(t *testing.T) {
	sm := NewScheduleManager()
	sm.RegisterHost([]byte("h1"))
	cron := newMockCron()

	// Disable first
	_ = sm.DisableOnHost(context.Background(), []byte("h1"), cron)

	err := sm.EnableOnHost(context.Background(), []byte("h1"), cron)
	if err != nil {
		t.Fatal(err)
	}
	if !sm.HostScheduleEnabled([]byte("h1")) {
		t.Error("expected enabled")
	}
}

func TestEnableOnHostNotFound(t *testing.T) {
	sm := NewScheduleManager()
	cron := newMockCron()

	err := sm.EnableOnHost(context.Background(), []byte("missing"), cron)
	if !errors.Is(err, ErrHostNotFound) {
		t.Errorf("expected ErrHostNotFound, got %v", err)
	}
}

func TestEnableOnHostAlreadyEnabled(t *testing.T) {
	sm := NewScheduleManager()
	sm.RegisterHost([]byte("h1"))
	cron := newMockCron()

	err := sm.EnableOnHost(context.Background(), []byte("h1"), cron)
	if !errors.Is(err, ErrScheduleAlreadyEnabled) {
		t.Errorf("expected ErrScheduleAlreadyEnabled, got %v", err)
	}
}

func TestEnableOnHostCronFails(t *testing.T) {
	sm := NewScheduleManager()
	sm.RegisterHost([]byte("h1"))
	cron := newMockCron()

	// Disable first
	_ = sm.DisableOnHost(context.Background(), []byte("h1"), cron)

	cron.enableSchedulesFn = func() error { return errMock }
	err := sm.EnableOnHost(context.Background(), []byte("h1"), cron)
	if !errors.Is(err, ErrScheduleHandoffFailed) {
		t.Errorf("expected ErrScheduleHandoffFailed, got %v", err)
	}
}

func TestHandoffToGreen(t *testing.T) {
	sm := NewScheduleManager()
	sm.RegisterHost([]byte("h1"))
	cron := newMockCron()

	_ = sm.DisableOnHost(context.Background(), []byte("h1"), cron)

	greenCrons := map[string]CronController{
		"h1g": newMockCron(),
	}

	err := sm.HandoffToGreen(context.Background(), greenCrons)
	if err != nil {
		t.Fatal(err)
	}
	if sm.Owner() != ScheduleOwnerGreen {
		t.Error("expected green owner")
	}
}

func TestHandoffToGreenNotAllDisabled(t *testing.T) {
	sm := NewScheduleManager()
	sm.RegisterHost([]byte("h1"))

	greenCrons := map[string]CronController{
		"h1g": newMockCron(),
	}

	err := sm.HandoffToGreen(context.Background(), greenCrons)
	if !errors.Is(err, ErrScheduleHandoffFailed) {
		t.Errorf("expected ErrScheduleHandoffFailed, got %v", err)
	}
}

func TestHandoffToGreenEnableFails(t *testing.T) {
	sm := NewScheduleManager()
	sm.RegisterHost([]byte("h1"))
	cron := newMockCron()
	_ = sm.DisableOnHost(context.Background(), []byte("h1"), cron)

	failCron := newMockCron()
	failCron.enableSchedulesFn = func() error { return errMock }
	greenCrons := map[string]CronController{
		"h1g": failCron,
	}

	err := sm.HandoffToGreen(context.Background(), greenCrons)
	if !errors.Is(err, ErrScheduleHandoffFailed) {
		t.Errorf("expected ErrScheduleHandoffFailed, got %v", err)
	}
}

func TestRecordPending(t *testing.T) {
	sm := NewScheduleManager()
	now := time.Now()
	inv := PendingInvocation{
		FunctionID:  []byte("fn1"),
		ScheduledAt: now.Add(-time.Minute),
		HandoffAt:   now,
	}

	sm.RecordPending(inv)
	pending := sm.PendingInvocations()
	if len(pending) != 1 {
		t.Fatalf("expected 1 pending, got %d", len(pending))
	}
	if string(pending[0].FunctionID) != "fn1" {
		t.Error("function ID mismatch")
	}
}

func TestClearPending(t *testing.T) {
	sm := NewScheduleManager()
	sm.RecordPending(PendingInvocation{FunctionID: []byte("fn1")})
	sm.ClearPending()
	if len(sm.PendingInvocations()) != 0 {
		t.Error("expected empty")
	}
}

func TestAllDisabled(t *testing.T) {
	sm := NewScheduleManager()
	// No hosts registered
	if sm.AllDisabled() {
		t.Error("expected false with no hosts")
	}

	sm.RegisterHost([]byte("h1"))
	if sm.AllDisabled() {
		t.Error("expected false with enabled host")
	}

	cron := newMockCron()
	_ = sm.DisableOnHost(context.Background(), []byte("h1"), cron)
	if !sm.AllDisabled() {
		t.Error("expected true with all disabled")
	}
}

func TestHostScheduleEnabledUnknown(t *testing.T) {
	sm := NewScheduleManager()
	if sm.HostScheduleEnabled([]byte("unknown")) {
		t.Error("expected false for unknown host")
	}
}
