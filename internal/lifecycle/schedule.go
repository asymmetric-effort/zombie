package lifecycle

import (
	"context"
	"errors"
	"sync"
	"time"
)

var (
	// ErrScheduleHandoffFailed is returned when the schedule handoff fails.
	ErrScheduleHandoffFailed = errors.New("lifecycle: schedule handoff failed")

	// ErrScheduleAlreadyDisabled is returned when schedules are already disabled.
	ErrScheduleAlreadyDisabled = errors.New("lifecycle: schedules already disabled on host")

	// ErrScheduleAlreadyEnabled is returned when schedules are already enabled.
	ErrScheduleAlreadyEnabled = errors.New("lifecycle: schedules already enabled on host")
)

// ScheduleOwner identifies which side owns schedules.
type ScheduleOwner int

const (
	// ScheduleOwnerBlue means only blue zombie-cron runs schedules.
	ScheduleOwnerBlue ScheduleOwner = iota
	// ScheduleOwnerGreen means only green zombie-cron runs schedules.
	ScheduleOwnerGreen
)

// String returns the string representation of a ScheduleOwner.
func (s ScheduleOwner) String() string {
	switch s {
	case ScheduleOwnerBlue:
		return "blue"
	case ScheduleOwnerGreen:
		return "green"
	default:
		return "unknown"
	}
}

// PendingInvocation represents an invocation that was due during
// the schedule handoff. It is late but not lost.
type PendingInvocation struct {
	// FunctionID is the function to invoke.
	FunctionID []byte

	// ScheduledAt is when the invocation was originally due.
	ScheduledAt time.Time

	// HandoffAt is when the handoff occurred.
	HandoffAt time.Time
}

// ScheduleManager ensures schedule continuity during blue-green
// upgrades. Only the blue zombie-cron runs schedules during the
// upgrade. When all hosts use green, the green zombie-cron takes
// over. Invocations due between the handoff are late but not lost.
type ScheduleManager struct {
	mu      sync.Mutex
	owner   ScheduleOwner
	pending []PendingInvocation
	hosts   map[string]bool // hostID -> schedulesEnabled
}

// NewScheduleManager creates a new ScheduleManager with blue as the
// initial schedule owner.
func NewScheduleManager() *ScheduleManager {
	return &ScheduleManager{
		owner: ScheduleOwnerBlue,
		hosts: make(map[string]bool),
	}
}

// Owner returns the current schedule owner.
func (sm *ScheduleManager) Owner() ScheduleOwner {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	return sm.owner
}

// RegisterHost registers a host with schedules enabled.
func (sm *ScheduleManager) RegisterHost(hostID []byte) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.hosts[string(hostID)] = true
}

// DisableOnHost disables schedules on a specific host's blue cron.
func (sm *ScheduleManager) DisableOnHost(ctx context.Context, hostID []byte, cron CronController) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	enabled, ok := sm.hosts[string(hostID)]
	if !ok {
		return ErrHostNotFound
	}
	if !enabled {
		return ErrScheduleAlreadyDisabled
	}

	if err := cron.DisableSchedules(ctx); err != nil {
		return errors.Join(ErrScheduleHandoffFailed, err)
	}

	sm.hosts[string(hostID)] = false
	return nil
}

// EnableOnHost enables schedules on a specific host's green cron.
func (sm *ScheduleManager) EnableOnHost(ctx context.Context, hostID []byte, cron CronController) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	enabled, ok := sm.hosts[string(hostID)]
	if !ok {
		return ErrHostNotFound
	}
	if enabled {
		return ErrScheduleAlreadyEnabled
	}

	if err := cron.EnableSchedules(ctx); err != nil {
		return errors.Join(ErrScheduleHandoffFailed, err)
	}

	sm.hosts[string(hostID)] = true
	return nil
}

// HandoffToGreen transfers schedule ownership from blue to green.
// All blue hosts must have schedules disabled before this is called.
// Any invocations due during the handoff are recorded as pending.
func (sm *ScheduleManager) HandoffToGreen(ctx context.Context, greenCrons map[string]CronController) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	// Verify all blue schedules are disabled
	for hostID, enabled := range sm.hosts {
		if enabled {
			return errors.Join(ErrScheduleHandoffFailed,
				errors.New("schedules still enabled on host "+hostID))
		}
	}

	// Enable schedules on all green crons
	for hostID, cron := range greenCrons {
		if err := cron.EnableSchedules(ctx); err != nil {
			return errors.Join(ErrScheduleHandoffFailed, err)
		}
		sm.hosts[hostID] = true
	}

	sm.owner = ScheduleOwnerGreen
	return nil
}

// RecordPending records an invocation that was due during the handoff.
func (sm *ScheduleManager) RecordPending(inv PendingInvocation) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.pending = append(sm.pending, inv)
}

// PendingInvocations returns all pending invocations that were due
// during the schedule handoff.
func (sm *ScheduleManager) PendingInvocations() []PendingInvocation {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	out := make([]PendingInvocation, len(sm.pending))
	copy(out, sm.pending)
	return out
}

// ClearPending clears the list of pending invocations.
func (sm *ScheduleManager) ClearPending() {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.pending = nil
}

// AllDisabled reports whether schedules are disabled on all hosts.
func (sm *ScheduleManager) AllDisabled() bool {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	for _, enabled := range sm.hosts {
		if enabled {
			return false
		}
	}
	return len(sm.hosts) > 0
}

// HostScheduleEnabled reports whether schedules are enabled on a host.
func (sm *ScheduleManager) HostScheduleEnabled(hostID []byte) bool {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	return sm.hosts[string(hostID)]
}
