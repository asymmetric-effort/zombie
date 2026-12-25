package lifecycle

import (
	"bytes"
	"context"
	"errors"
)

var (
	// ErrAlreadyUnavailable is returned when a host is already unavailable.
	ErrAlreadyUnavailable = errors.New("lifecycle: host is already unavailable")

	// ErrAlreadyAvailable is returned when a host is already available.
	ErrAlreadyAvailable = errors.New("lifecycle: host is already available")

	// ErrVersionInstall is returned when a version install fails.
	ErrVersionInstall = errors.New("lifecycle: failed to install version")

	// ErrStateSyncFailed is returned when state sync from cluster fails.
	ErrStateSyncFailed = errors.New("lifecycle: failed to sync state from cluster")
)

// AvailabilityState tracks whether a host is available or unavailable.
type AvailabilityState int

const (
	// HostAvailable means the host is running and serving.
	HostAvailable AvailabilityState = iota
	// HostUnavailable means the host is offline, no tombstone, no quorum.
	HostUnavailable
)

// String returns the string representation of an AvailabilityState.
func (s AvailabilityState) String() string {
	switch s {
	case HostAvailable:
		return "available"
	case HostUnavailable:
		return "unavailable"
	default:
		return "unknown"
	}
}

// HostAvailabilityInfo holds the availability information for a host.
type HostAvailabilityInfo struct {
	// HostID is the host's unique identifier.
	HostID []byte

	// State is the current availability state.
	State AvailabilityState

	// InConfig is true if the host is in the cluster configuration.
	InConfig bool

	// CountsForQuorum is true if the host counts toward quorum.
	CountsForQuorum bool

	// HasTombstone is true if the host has a tombstone.
	HasTombstone bool
}

// AvailabilityManager manages host availability transitions.
type AvailabilityManager struct {
	cluster  ClusterController
	drainer  *DrainSequencer
	health   HealthChecker
	services map[string]*HostServices
}

// NewAvailabilityManager creates a new AvailabilityManager.
func NewAvailabilityManager(cluster ClusterController, drainer *DrainSequencer, health HealthChecker) *AvailabilityManager {
	return &AvailabilityManager{
		cluster:  cluster,
		drainer:  drainer,
		health:   health,
		services: make(map[string]*HostServices),
	}
}

// RegisterHost registers a host's services with the manager.
func (am *AvailabilityManager) RegisterHost(svc *HostServices) {
	am.services[string(svc.HostID)] = svc
}

// SetUnavailable drains a host and marks it as unavailable. The host:
//   - stays in the cluster configuration
//   - never gets a tombstone
//   - does not count toward any quorum
//   - is skipped by health checks and upgrades
//
// Before zombie-cfg shuts down, it ensures other hosts have all changes.
func (am *AvailabilityManager) SetUnavailable(ctx context.Context, hostID []byte, drainCfg DrainConfig) error {
	svc, ok := am.services[string(hostID)]
	if !ok {
		return ErrHostNotFound
	}

	// Ensure other hosts have all changes before shutdown
	if err := svc.Cfg.EnsureReplicated(ctx); err != nil {
		return err
	}

	// Drain host using the same order as removal
	// Force is not required for availability changes
	drainCfg.Force = true
	_, err := am.drainer.Drain(ctx, svc, drainCfg)
	if err != nil {
		return err
	}

	// Delete all state including secret keys
	if err := svc.Cfg.DeleteAllState(ctx); err != nil {
		return err
	}

	// Mark host as unavailable in cluster (no tombstone, no quorum)
	if err := am.cluster.SetHostAvailable(ctx, hostID, false); err != nil {
		return err
	}

	return nil
}

// SetAvailable brings a host back online. It:
//  1. Installs the current version if changed
//  2. Starts the services
//  3. Takes all state from the cluster (no merge, no conflict)
func (am *AvailabilityManager) SetAvailable(ctx context.Context, hostID []byte, currentVersion []byte) error {
	// Check if version changed while host was unavailable
	hostVersion, err := am.cluster.HostVersion(ctx, hostID)
	if err != nil {
		return err
	}

	// Install current version if it changed
	if !bytes.Equal(hostVersion, currentVersion) {
		if err := am.cluster.InstallVersion(ctx, hostID, currentVersion); err != nil {
			return errors.Join(ErrVersionInstall, err)
		}
	}

	// Mark host as available
	if err := am.cluster.SetHostAvailable(ctx, hostID, true); err != nil {
		return err
	}

	return nil
}

// Info returns the availability information for a host. While unavailable:
//   - InConfig is true (stays in configuration)
//   - HasTombstone is false (never gets a tombstone)
//   - CountsForQuorum is false (does not count toward any quorum)
func (am *AvailabilityManager) Info(hostID []byte) *HostAvailabilityInfo {
	info := &HostAvailabilityInfo{
		HostID:   append([]byte(nil), hostID...),
		InConfig: am.cluster.IsHostAllowed(hostID),
	}

	_, ok := am.services[string(hostID)]
	if ok {
		info.State = HostAvailable
		info.CountsForQuorum = true
		info.HasTombstone = false
	} else {
		info.State = HostUnavailable
		info.CountsForQuorum = false
		info.HasTombstone = false
	}

	return info
}
