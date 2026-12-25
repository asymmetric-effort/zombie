package lifecycle

import (
	"context"
	"errors"
)

var (
	// ErrUpgradeInProgress is returned when an upgrade is already in progress.
	ErrUpgradeInProgress = errors.New("lifecycle: upgrade already in progress")

	// ErrGreenClusterFailed is returned when the green cluster fails to form.
	ErrGreenClusterFailed = errors.New("lifecycle: green cluster failed to form")

	// ErrStateCopyFailed is returned when copying state from blue to green fails.
	ErrStateCopyFailed = errors.New("lifecycle: failed to copy state from blue to green")

	// ErrReplicationFailed is returned when green replication fails.
	ErrReplicationFailed = errors.New("lifecycle: green replication to all hosts failed")

	// ErrDowngradeRequiresForce is returned when a downgrade is attempted
	// without --force.
	ErrDowngradeRequiresForce = errors.New("lifecycle: downgrade requires --force flag")

	// ErrMajorRequiresLock is returned when a major upgrade is attempted
	// without the function lock.
	ErrMajorRequiresLock = errors.New("lifecycle: MAJOR version upgrade requires function lock")
)

// UpgradePhase represents the current phase of a blue-green upgrade.
type UpgradePhase int

const (
	// PhaseNone indicates no upgrade is in progress.
	PhaseNone UpgradePhase = iota
	// PhaseGreenStart indicates green services are starting.
	PhaseGreenStart
	// PhaseGreenCluster indicates green zombie-cfg is forming its cluster.
	PhaseGreenCluster
	// PhaseStateCopy indicates blue is copying state to green.
	PhaseStateCopy
	// PhaseReplication indicates green is replicating state to all hosts.
	PhaseReplication
	// PhaseParallel indicates both clusters are running in parallel.
	PhaseParallel
	// PhaseBlueCronOnly indicates only blue zombie-cron runs schedules.
	PhaseBlueCronOnly
	// PhaseGreenTestOnly indicates green runs only test functions until cutover.
	PhaseGreenTestOnly
	// PhaseCutover indicates cutover is in progress.
	PhaseCutover
	// PhaseBlueShutdown indicates blue is shutting down after all green.
	PhaseBlueShutdown
	// PhaseComplete indicates upgrade is complete.
	PhaseComplete
)

// String returns the string representation of an UpgradePhase.
func (p UpgradePhase) String() string {
	switch p {
	case PhaseNone:
		return "none"
	case PhaseGreenStart:
		return "green-start"
	case PhaseGreenCluster:
		return "green-cluster"
	case PhaseStateCopy:
		return "state-copy"
	case PhaseReplication:
		return "replication"
	case PhaseParallel:
		return "parallel"
	case PhaseBlueCronOnly:
		return "blue-cron-only"
	case PhaseGreenTestOnly:
		return "green-test-only"
	case PhaseCutover:
		return "cutover"
	case PhaseBlueShutdown:
		return "blue-shutdown"
	case PhaseComplete:
		return "complete"
	default:
		return "unknown"
	}
}

// VersionChange describes the version transition.
type VersionChange struct {
	// From is the current (blue) version.
	From []byte

	// To is the target (green) version.
	To []byte

	// IsMajor is true if this is a major version change.
	IsMajor bool

	// IsDowngrade is true if the target version is older.
	IsDowngrade bool
}

// UpgradeState tracks the state of a blue-green upgrade.
type UpgradeState struct {
	// Phase is the current upgrade phase.
	Phase UpgradePhase

	// Version describes the version change.
	Version VersionChange

	// BlueHosts maps host ID to blue services.
	BlueHosts map[string]*HostServices

	// GreenHosts maps host ID to green services.
	GreenHosts map[string]*HostServices

	// CutoverHost is the host currently being cut over, if any.
	CutoverHost []byte

	// CutoverDone lists hosts that have completed cutover.
	CutoverDone [][]byte

	// Force is true if --force was provided.
	Force bool
}

// UpgradeManager orchestrates blue-green upgrades.
type UpgradeManager struct {
	cluster ClusterController
	health  HealthChecker
	state   *UpgradeState
}

// NewUpgradeManager creates a new UpgradeManager.
func NewUpgradeManager(cluster ClusterController, health HealthChecker) *UpgradeManager {
	return &UpgradeManager{
		cluster: cluster,
		health:  health,
		state: &UpgradeState{
			Phase:      PhaseNone,
			BlueHosts:  make(map[string]*HostServices),
			GreenHosts: make(map[string]*HostServices),
		},
	}
}

// State returns the current upgrade state.
func (um *UpgradeManager) State() *UpgradeState {
	return um.state
}

// Phase returns the current upgrade phase.
func (um *UpgradeManager) Phase() UpgradePhase {
	return um.state.Phase
}

// ValidateUpgrade checks whether an upgrade can proceed. It validates:
//   - No upgrade is already in progress
//   - Downgrades require --force
//   - Major version upgrades require the function lock
func (um *UpgradeManager) ValidateUpgrade(ctx context.Context, vc VersionChange, force bool) error {
	if um.state.Phase != PhaseNone {
		return ErrUpgradeInProgress
	}

	if vc.IsDowngrade && !force {
		return ErrDowngradeRequiresForce
	}

	if vc.IsMajor {
		locked, err := um.cluster.IsFunctionLockHeld(ctx)
		if err != nil {
			return err
		}
		if !locked {
			return ErrMajorRequiresLock
		}
	}

	return nil
}

// StartGreenServices starts green services on all hosts in parallel
// with the existing blue services. This is step 1 of the upgrade.
func (um *UpgradeManager) StartGreenServices(ctx context.Context, blueHosts []*HostServices, greenHosts []*HostServices) error {
	if um.state.Phase != PhaseNone {
		return ErrUpgradeInProgress
	}

	um.state.Phase = PhaseGreenStart

	for _, svc := range blueHosts {
		um.state.BlueHosts[string(svc.HostID)] = svc
	}

	for _, svc := range greenHosts {
		um.state.GreenHosts[string(svc.HostID)] = svc
	}

	return nil
}

// FormGreenCluster forms a separate zombie-cfg cluster for the green
// services. This is step 2 of the upgrade.
func (um *UpgradeManager) FormGreenCluster(ctx context.Context) error {
	if um.state.Phase != PhaseGreenStart {
		return ErrUpgradeInProgress
	}

	// Verify green services are healthy
	for hostID := range um.state.GreenHosts {
		if err := um.health.CheckHealth(ctx, []byte(hostID)); err != nil {
			return errors.Join(ErrGreenClusterFailed, err)
		}
	}

	um.state.Phase = PhaseGreenCluster
	return nil
}

// CopyState copies state from blue zombie-cfg to green zombie-cfg on
// the CLI-connected host. This is step 3 of the upgrade.
func (um *UpgradeManager) CopyState(ctx context.Context, cliHostID []byte) error {
	if um.state.Phase != PhaseGreenCluster {
		return ErrUpgradeInProgress
	}

	blueSvc, ok := um.state.BlueHosts[string(cliHostID)]
	if !ok {
		return ErrHostNotFound
	}

	greenSvc, ok := um.state.GreenHosts[string(cliHostID)]
	if !ok {
		return ErrHostNotFound
	}

	// Blue cfg copies state to green cfg
	if err := blueSvc.Cfg.CopyStateTo(ctx, greenSvc.HostID); err != nil {
		return errors.Join(ErrStateCopyFailed, err)
	}

	// Blue hub transfers binaries to green hub
	if err := blueSvc.Hub.TransferBinaries(ctx, greenSvc.HostID); err != nil {
		return errors.Join(ErrStateCopyFailed, err)
	}

	um.state.Phase = PhaseStateCopy
	return nil
}

// ReplicateGreen ensures the green cluster replicates state to all
// green hosts. This is step 4 of the upgrade.
func (um *UpgradeManager) ReplicateGreen(ctx context.Context) error {
	if um.state.Phase != PhaseStateCopy {
		return ErrUpgradeInProgress
	}

	// Verify all green hosts have the state
	for hostID := range um.state.GreenHosts {
		if err := um.health.CheckHealth(ctx, []byte(hostID)); err != nil {
			return errors.Join(ErrReplicationFailed, err)
		}
	}

	um.state.Phase = PhaseReplication
	return nil
}

// StartParallel transitions to the parallel phase where both clusters
// run simultaneously. Blue sends ongoing changes to green. This is
// step 5 of the upgrade.
func (um *UpgradeManager) StartParallel(ctx context.Context, cliHostID []byte) error {
	if um.state.Phase != PhaseReplication {
		return ErrUpgradeInProgress
	}

	blueSvc, ok := um.state.BlueHosts[string(cliHostID)]
	if !ok {
		return ErrHostNotFound
	}

	greenSvc, ok := um.state.GreenHosts[string(cliHostID)]
	if !ok {
		return ErrHostNotFound
	}

	// Blue cfg sends ongoing changes to green
	if err := blueSvc.Cfg.SendChanges(ctx, greenSvc.HostID); err != nil {
		return err
	}

	um.state.Phase = PhaseParallel
	return nil
}

// DisableGreenSchedules disables schedules on all green zombie-cron
// instances so only blue zombie-cron runs schedules. This is step 6
// of the upgrade.
func (um *UpgradeManager) DisableGreenSchedules(ctx context.Context) error {
	if um.state.Phase != PhaseParallel {
		return ErrUpgradeInProgress
	}

	for _, svc := range um.state.GreenHosts {
		if err := svc.Cron.DisableSchedules(ctx); err != nil {
			return err
		}
	}

	um.state.Phase = PhaseBlueCronOnly
	return nil
}

// EnableGreenTestOnly configures green services to run only test
// functions until cutover. This is step 7 of the upgrade.
func (um *UpgradeManager) EnableGreenTestOnly(ctx context.Context) error {
	if um.state.Phase != PhaseBlueCronOnly {
		return ErrUpgradeInProgress
	}

	for hostID := range um.state.GreenHosts {
		if err := um.health.RunTestFunctions(ctx, []byte(hostID)); err != nil {
			return err
		}
	}

	um.state.Phase = PhaseGreenTestOnly
	return nil
}

// StartBlueShutdown transitions to the blue shutdown phase after all
// hosts have been cut over. This is step 9 of the upgrade.
func (um *UpgradeManager) StartBlueShutdown(ctx context.Context) error {
	if um.state.Phase != PhaseCutover {
		return ErrUpgradeInProgress
	}

	um.state.Phase = PhaseBlueShutdown
	return nil
}

// CompleteUpgrade marks the upgrade as complete after blue shutdown.
func (um *UpgradeManager) CompleteUpgrade() error {
	if um.state.Phase != PhaseBlueShutdown {
		return ErrUpgradeInProgress
	}

	um.state.Phase = PhaseComplete
	return nil
}

// SetVersion sets the version change information.
func (um *UpgradeManager) SetVersion(vc VersionChange, force bool) {
	um.state.Version = vc
	um.state.Force = force
}

// Reset resets the upgrade state to no upgrade in progress.
func (um *UpgradeManager) Reset() {
	um.state = &UpgradeState{
		Phase:      PhaseNone,
		BlueHosts:  make(map[string]*HostServices),
		GreenHosts: make(map[string]*HostServices),
	}
}
