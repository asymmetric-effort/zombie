package lifecycle

import (
	"context"
	"time"
)

// ServiceState represents the state of a service.
type ServiceState int

const (
	// ServiceRunning indicates the service is running normally.
	ServiceRunning ServiceState = iota
	// ServiceDraining indicates the service is draining.
	ServiceDraining
	// ServiceStopped indicates the service has stopped.
	ServiceStopped
)

// String returns the string representation of a ServiceState.
func (s ServiceState) String() string {
	switch s {
	case ServiceRunning:
		return "running"
	case ServiceDraining:
		return "draining"
	case ServiceStopped:
		return "stopped"
	default:
		return "unknown"
	}
}

// ServiceName identifies a Zombie service.
type ServiceName int

const (
	// ServiceEdge is zombie-edge.
	ServiceEdge ServiceName = iota
	// ServiceCron is zombie-cron.
	ServiceCron
	// ServiceZombied is zombied.
	ServiceZombied
	// ServiceHub is zombie-hub.
	ServiceHub
	// ServiceCfg is zombie-cfg.
	ServiceCfg
	// ServiceLogs is zombie-logs.
	ServiceLogs
	// ServiceStats is zombie-stats.
	ServiceStats
)

// String returns the string representation of a ServiceName.
func (s ServiceName) String() string {
	switch s {
	case ServiceEdge:
		return "zombie-edge"
	case ServiceCron:
		return "zombie-cron"
	case ServiceZombied:
		return "zombied"
	case ServiceHub:
		return "zombie-hub"
	case ServiceCfg:
		return "zombie-cfg"
	case ServiceLogs:
		return "zombie-logs"
	case ServiceStats:
		return "zombie-stats"
	default:
		return "unknown"
	}
}

// EdgeController controls zombie-edge during lifecycle operations.
type EdgeController interface {
	// StopIngress puts zombie-edge in draining state, rejecting new
	// ingress while continuing to handle egress and in-progress requests.
	StopIngress(ctx context.Context) error

	// Shutdown stops zombie-edge completely.
	Shutdown(ctx context.Context) error

	// State returns the current service state.
	State() ServiceState

	// HandoffVIP transfers the virtual IP from this instance to another.
	HandoffVIP(ctx context.Context, targetAddr []byte) error
}

// CronController controls zombie-cron during lifecycle operations.
type CronController interface {
	// StopClaims prevents zombie-cron from making new claims while
	// continuing to renew existing claims and record results.
	StopClaims(ctx context.Context) error

	// Shutdown stops zombie-cron completely.
	Shutdown(ctx context.Context) error

	// State returns the current service state.
	State() ServiceState

	// DisableSchedules disables all schedules on this host.
	DisableSchedules(ctx context.Context) error

	// EnableSchedules enables schedules on this host.
	EnableSchedules(ctx context.Context) error
}

// ZombiedController controls zombied during lifecycle operations.
type ZombiedController interface {
	// StopNewRequests prevents zombied from accepting new requests
	// while letting running functions finish.
	StopNewRequests(ctx context.Context) error

	// WaitDrain waits for all running functions to finish or for the
	// drain timeout to expire, whichever comes first. Functions still
	// running after the timeout are stopped.
	WaitDrain(ctx context.Context, timeout time.Duration) error

	// ShutdownRuntime shuts down the zombied runtime.
	ShutdownRuntime(ctx context.Context) error

	// State returns the current service state.
	State() ServiceState

	// RunningCount returns the number of currently running functions.
	RunningCount() int
}

// HubController controls zombie-hub during lifecycle operations.
type HubController interface {
	// Shutdown stops zombie-hub.
	Shutdown(ctx context.Context) error

	// State returns the current service state.
	State() ServiceState

	// TransferBinaries transfers all binaries to a target hub instance.
	TransferBinaries(ctx context.Context, target []byte) error
}

// CfgController controls zombie-cfg during lifecycle operations.
type CfgController interface {
	// EnsureReplicated makes sure all changes are replicated to other hosts.
	EnsureReplicated(ctx context.Context) error

	// DeleteAllState deletes all zombie-cfg state including secret keys.
	DeleteAllState(ctx context.Context) error

	// Shutdown stops zombie-cfg.
	Shutdown(ctx context.Context) error

	// State returns the current service state.
	State() ServiceState

	// CopyStateTo copies all state to the target cfg instance.
	CopyStateTo(ctx context.Context, target []byte) error

	// SendChanges sends ongoing changes to the target cfg instance.
	SendChanges(ctx context.Context, target []byte) error

	// StopSendingChanges stops sending ongoing changes.
	StopSendingChanges(ctx context.Context) error
}

// LogsController controls zombie-logs during lifecycle operations.
type LogsController interface {
	// FlushAndShutdown flushes all queues to Parquet files and shuts down.
	FlushAndShutdown(ctx context.Context) error

	// State returns the current service state.
	State() ServiceState
}

// StatsController controls zombie-stats during lifecycle operations.
type StatsController interface {
	// FlushAndShutdown flushes all queues to Parquet files and shuts down.
	FlushAndShutdown(ctx context.Context) error

	// State returns the current service state.
	State() ServiceState
}

// ClusterController manages cluster-wide operations.
type ClusterController interface {
	// RemoveHost removes a host from the cluster configuration.
	RemoveHost(ctx context.Context, hostID []byte) error

	// IsHostAllowed reports whether a host is allowed to connect.
	IsHostAllowed(hostID []byte) bool

	// SetHostAvailable sets the availability of a host.
	SetHostAvailable(ctx context.Context, hostID []byte, available bool) error

	// HostVersion returns the Zombie version running on a host.
	HostVersion(ctx context.Context, hostID []byte) ([]byte, error)

	// InstallVersion installs a Zombie version on a host.
	InstallVersion(ctx context.Context, hostID []byte, version []byte) error

	// IsFunctionLockHeld reports whether the function lock is held.
	IsFunctionLockHeld(ctx context.Context) (bool, error)
}

// HealthChecker checks the health of services on a host.
type HealthChecker interface {
	// CheckHealth checks whether a host's services are healthy.
	CheckHealth(ctx context.Context, hostID []byte) error

	// CheckHealthUnderLoad checks whether a host's services are healthy
	// while handling production load.
	CheckHealthUnderLoad(ctx context.Context, hostID []byte) error

	// RunTestFunctions runs test functions on a host's green services.
	RunTestFunctions(ctx context.Context, hostID []byte) error
}

// HostServices bundles controllers for all services on a single host.
type HostServices struct {
	// HostID is the unique identifier for this host.
	HostID []byte

	// Edge controls zombie-edge on this host.
	Edge EdgeController

	// Cron controls zombie-cron on this host.
	Cron CronController

	// Zombied controls zombied on this host.
	Zombied ZombiedController

	// Hub controls zombie-hub on this host.
	Hub HubController

	// Cfg controls zombie-cfg on this host.
	Cfg CfgController

	// Logs controls zombie-logs on this host.
	Logs LogsController

	// Stats controls zombie-stats on this host.
	Stats StatsController
}

// DrainEvent records what happened during a drain step.
type DrainEvent struct {
	// Step is the 1-based step number.
	Step int

	// Service is the service name.
	Service ServiceName

	// Action describes the action taken.
	Action []byte

	// Err is the error, if any.
	Err error
}
