package lifecycle

import (
	"context"
	"errors"
)

var (
	// ErrCutoverFailed is returned when a cutover step fails.
	ErrCutoverFailed = errors.New("lifecycle: cutover failed")

	// ErrNotParallel is returned when cutover is attempted before
	// the parallel phase.
	ErrNotParallel = errors.New("lifecycle: cutover requires parallel phase")

	// ErrHealthCheckFailed is returned when health check under load fails.
	ErrHealthCheckFailed = errors.New("lifecycle: health check under load failed")

	// ErrVIPHandoffFailed is returned when virtual IP handoff fails.
	ErrVIPHandoffFailed = errors.New("lifecycle: VIP handoff failed")

	// ErrTestFunctionsFailed is returned when test functions fail on green.
	ErrTestFunctionsFailed = errors.New("lifecycle: test functions failed on green services")
)

// CutoverResult records the outcome of a cutover for one host.
type CutoverResult struct {
	// HostID is the host that was cut over.
	HostID []byte

	// VIPHandoff is true if the VIP was transferred successfully.
	VIPHandoff bool

	// HealthyUnderLoad is true if the host passed health checks under load.
	HealthyUnderLoad bool

	// Err is the error, if any.
	Err error
}

// CutoverManager handles the progressive cutover from blue to green,
// one host at a time. Each host's virtual IP is handed from blue
// zombie-edge to green zombie-edge. Health under load is verified
// before proceeding to the next host.
type CutoverManager struct {
	upgrade  *UpgradeManager
	drainer  *DrainSequencer
	health   HealthChecker
	schedule *ScheduleManager
	results  []CutoverResult
}

// NewCutoverManager creates a new CutoverManager.
func NewCutoverManager(upgrade *UpgradeManager, drainer *DrainSequencer, health HealthChecker, schedule *ScheduleManager) *CutoverManager {
	return &CutoverManager{
		upgrade:  upgrade,
		drainer:  drainer,
		health:   health,
		schedule: schedule,
	}
}

// Results returns all cutover results so far.
func (cm *CutoverManager) Results() []CutoverResult {
	out := make([]CutoverResult, len(cm.results))
	copy(out, cm.results)
	return out
}

// PreCutoverCheck verifies that green services on a host are ready
// for cutover. Green services run only test functions pre-cutover.
func (cm *CutoverManager) PreCutoverCheck(ctx context.Context, hostID []byte) error {
	p := cm.upgrade.Phase()
	if p != PhaseParallel && p != PhaseCutover && p != PhaseBlueCronOnly && p != PhaseGreenTestOnly {
		return ErrNotParallel
	}

	if err := cm.health.RunTestFunctions(ctx, hostID); err != nil {
		return errors.Join(ErrTestFunctionsFailed, err)
	}

	return nil
}

// CutoverHost performs cutover for a single host:
//  1. Hand the virtual IP from blue zombie-edge to green zombie-edge
//  2. Verify health under load
//  3. Mark the host as cut over
func (cm *CutoverManager) CutoverHost(ctx context.Context, hostID []byte) (*CutoverResult, error) {
	p := cm.upgrade.Phase()
	if p != PhaseParallel && p != PhaseCutover && p != PhaseBlueCronOnly && p != PhaseGreenTestOnly {
		return nil, ErrNotParallel
	}

	result := &CutoverResult{
		HostID: append([]byte(nil), hostID...),
	}

	state := cm.upgrade.State()

	blueSvc, ok := state.BlueHosts[string(hostID)]
	if !ok {
		result.Err = ErrHostNotFound
		cm.results = append(cm.results, *result)
		return result, ErrHostNotFound
	}

	greenSvc, ok := state.GreenHosts[string(hostID)]
	if !ok {
		result.Err = ErrHostNotFound
		cm.results = append(cm.results, *result)
		return result, ErrHostNotFound
	}

	// Hand virtual IP from blue to green zombie-edge
	if err := blueSvc.Edge.HandoffVIP(ctx, greenSvc.HostID); err != nil {
		result.Err = errors.Join(ErrVIPHandoffFailed, err)
		cm.results = append(cm.results, *result)
		return result, result.Err
	}
	result.VIPHandoff = true

	// Verify health under load
	if err := cm.health.CheckHealthUnderLoad(ctx, hostID); err != nil {
		result.Err = errors.Join(ErrHealthCheckFailed, err)
		cm.results = append(cm.results, *result)
		return result, result.Err
	}
	result.HealthyUnderLoad = true

	// Mark host as cut over
	state.CutoverDone = append(state.CutoverDone, append([]byte(nil), hostID...))
	state.Phase = PhaseCutover

	cm.results = append(cm.results, *result)
	return result, nil
}

// AllHostsCutOver reports whether all hosts have been cut over.
func (cm *CutoverManager) AllHostsCutOver() bool {
	state := cm.upgrade.State()
	return len(state.CutoverDone) == len(state.BlueHosts) &&
		len(state.BlueHosts) > 0
}

// FinishUpgrade completes the upgrade by shutting down all blue
// services in host-removal drain order. Called after all hosts
// have been cut over to green.
func (cm *CutoverManager) FinishUpgrade(ctx context.Context, drainCfg DrainConfig) error {
	if !cm.AllHostsCutOver() {
		return ErrCutoverFailed
	}

	state := cm.upgrade.State()

	// Stop blue cfg from sending changes to green
	for _, svc := range state.BlueHosts {
		if err := svc.Cfg.StopSendingChanges(ctx); err != nil {
			return err
		}
	}

	// Shut down all blue services in drain order
	drainCfg.Force = true
	for _, svc := range state.BlueHosts {
		if _, err := cm.drainer.Drain(ctx, svc, drainCfg); err != nil {
			return err
		}
	}

	state.Phase = PhaseComplete
	return nil
}

// HostsNotYetCutOver returns the host IDs that have not yet been
// cut over.
func (cm *CutoverManager) HostsNotYetCutOver() [][]byte {
	state := cm.upgrade.State()
	done := make(map[string]bool)
	for _, h := range state.CutoverDone {
		done[string(h)] = true
	}

	var remaining [][]byte
	for hostID := range state.BlueHosts {
		if !done[hostID] {
			remaining = append(remaining, []byte(hostID))
		}
	}
	return remaining
}
