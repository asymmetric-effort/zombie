package lifecycle

import (
	"context"
	"errors"
)

var (
	// ErrUpgradeFailed is returned when an upgrade fails.
	ErrUpgradeFailed = errors.New("lifecycle: upgrade failed")

	// ErrGreenStopFailed is returned when stopping green services fails.
	ErrGreenStopFailed = errors.New("lifecycle: failed to stop green services")

	// ErrPostCutoverFailure is returned when failure occurs after cutover.
	ErrPostCutoverFailure = errors.New("lifecycle: failure after cutover, manual intervention required")

	// ErrNoFallback is returned when fallback to blue is not possible
	// after cutover.
	ErrNoFallback = errors.New("lifecycle: no fallback to blue after cutover")
)

// FailureAction describes what to do when an upgrade fails.
type FailureAction int

const (
	// FailureStopGreen stops green services, blue continues unchanged.
	FailureStopGreen FailureAction = iota
	// FailureStopAndReport stops and reports, operator must correct.
	FailureStopAndReport
)

// String returns the string representation of a FailureAction.
func (a FailureAction) String() string {
	switch a {
	case FailureStopGreen:
		return "stop-green"
	case FailureStopAndReport:
		return "stop-and-report"
	default:
		return "unknown"
	}
}

// FailureReport describes an upgrade failure.
type FailureReport struct {
	// Phase is the phase where the failure occurred.
	Phase UpgradePhase

	// Action is the recommended action.
	Action FailureAction

	// HostID is the host where the failure occurred, if applicable.
	HostID []byte

	// Err is the underlying error.
	Err error

	// BlueSafe is true if blue services are unchanged.
	BlueSafe bool

	// GreenStopped is true if green services have been stopped.
	GreenStopped bool
}

// FailureHandler handles upgrade failures based on the current phase.
type FailureHandler struct {
	upgrade *UpgradeManager
	drainer *DrainSequencer
}

// NewFailureHandler creates a new FailureHandler.
func NewFailureHandler(upgrade *UpgradeManager, drainer *DrainSequencer) *FailureHandler {
	return &FailureHandler{
		upgrade: upgrade,
		drainer: drainer,
	}
}

// HandleFailure handles an upgrade failure. The action depends on
// whether any host has already been cut over:
//   - Before first cutover: stop green services, blue continues unchanged
//   - After cutover: stop and report, operator corrects with new version
func (fh *FailureHandler) HandleFailure(ctx context.Context, failErr error, drainCfg DrainConfig) *FailureReport {
	state := fh.upgrade.State()

	report := &FailureReport{
		Phase: state.Phase,
		Err:   failErr,
	}

	if len(state.CutoverDone) == 0 {
		// Before first cutover: stop green, blue unchanged
		report.Action = FailureStopGreen
		report.BlueSafe = true

		stopErr := fh.stopGreenServices(ctx, drainCfg)
		if stopErr != nil {
			report.Err = errors.Join(failErr, ErrGreenStopFailed, stopErr)
			report.GreenStopped = false
		} else {
			report.GreenStopped = true
		}

		fh.upgrade.Reset()
	} else {
		// After cutover: no fallback to blue
		report.Action = FailureStopAndReport
		report.BlueSafe = false
		report.GreenStopped = false
		report.HostID = state.CutoverHost
		report.Err = errors.Join(failErr, ErrPostCutoverFailure)
	}

	return report
}

// stopGreenServices stops all green services using the drain sequence.
func (fh *FailureHandler) stopGreenServices(ctx context.Context, drainCfg DrainConfig) error {
	state := fh.upgrade.State()
	drainCfg.Force = true

	var drainErr error
	for _, svc := range state.GreenHosts {
		if _, err := fh.drainer.Drain(ctx, svc, drainCfg); err != nil {
			drainErr = errors.Join(drainErr, err)
		}
	}

	return drainErr
}

// CanFallbackToBlue reports whether fallback to blue is possible.
// After a host moves to green, there is no fallback because green
// never sends changes back to blue.
func (fh *FailureHandler) CanFallbackToBlue() bool {
	state := fh.upgrade.State()
	return len(state.CutoverDone) == 0
}

// ValidateDowngrade checks whether a downgrade is allowed. Downgrades
// require --force and use the same rollout.
func (fh *FailureHandler) ValidateDowngrade(force bool) error {
	if !force {
		return ErrDowngradeRequiresForce
	}
	return nil
}

// ValidateMajorUpgrade checks whether a major version upgrade is
// allowed. Major upgrades require the function lock.
func (fh *FailureHandler) ValidateMajorUpgrade(ctx context.Context) error {
	locked, err := fh.upgrade.cluster.IsFunctionLockHeld(ctx)
	if err != nil {
		return err
	}
	if !locked {
		return ErrMajorRequiresLock
	}
	return nil
}
