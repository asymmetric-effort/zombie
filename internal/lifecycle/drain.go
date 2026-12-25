package lifecycle

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrForceRequired is returned when --force is not provided for
	// a destructive operation.
	ErrForceRequired = errors.New("lifecycle: --force flag is required for host removal")

	// ErrHostNotFound is returned when the host is not in the cluster.
	ErrHostNotFound = errors.New("lifecycle: host not found in cluster")

	// ErrDrainStep is returned when a drain step fails.
	ErrDrainStep = errors.New("lifecycle: drain step failed")

	// ErrHostRejected is returned when a removed host tries to connect.
	ErrHostRejected = errors.New("lifecycle: connection refused from removed host")
)

// DrainConfig holds configuration for the drain sequence.
type DrainConfig struct {
	// DrainTimeout is how long to wait for running functions to finish
	// before stopping them.
	DrainTimeout time.Duration

	// Force must be true for host removal.
	Force bool
}

// DrainResult contains the outcome of a drain sequence.
type DrainResult struct {
	// Events records each step of the drain.
	Events []DrainEvent

	// Completed is true if all steps succeeded.
	Completed bool
}

// DrainSequencer orchestrates the 8-step drain order for host removal.
type DrainSequencer struct {
	cluster ClusterController
}

// NewDrainSequencer creates a new DrainSequencer.
func NewDrainSequencer(cluster ClusterController) *DrainSequencer {
	return &DrainSequencer{
		cluster: cluster,
	}
}

// RemoveHost executes the full host removal sequence: drain, delete
// state, remove from cluster. Requires Force in config.
func (ds *DrainSequencer) RemoveHost(ctx context.Context, svc *HostServices, cfg DrainConfig) (*DrainResult, error) {
	if !cfg.Force {
		return nil, ErrForceRequired
	}

	result, err := ds.Drain(ctx, svc, cfg)
	if err != nil {
		return result, err
	}

	// Delete all zombie-cfg state including secret keys
	if err := svc.Cfg.DeleteAllState(ctx); err != nil {
		return result, err
	}

	// Remove host from cluster configuration
	if err := ds.cluster.RemoveHost(ctx, svc.HostID); err != nil {
		return result, err
	}

	return result, nil
}

// Drain executes the 8-step drain order:
//  1. zombie-edge stops ingress
//  2. zombie-cron stops claims
//  3. zombied waits for drain timeout
//  4. zombied runtime shuts down, then zombie-cron shuts down
//  5. zombie-hub shuts down
//  6. zombie-edge shuts down
//  7. zombie-cfg shuts down
//  8. zombie-logs and zombie-stats flush and shut down
func (ds *DrainSequencer) Drain(ctx context.Context, svc *HostServices, cfg DrainConfig) (*DrainResult, error) {
	result := &DrainResult{}

	steps := []struct {
		step    int
		service ServiceName
		action  []byte
		fn      func() error
	}{
		{1, ServiceEdge, []byte("stop-ingress"), func() error {
			return svc.Edge.StopIngress(ctx)
		}},
		{2, ServiceCron, []byte("stop-claims"), func() error {
			return svc.Cron.StopClaims(ctx)
		}},
		{3, ServiceZombied, []byte("wait-drain"), func() error {
			return svc.Zombied.WaitDrain(ctx, cfg.DrainTimeout)
		}},
		{4, ServiceZombied, []byte("shutdown-runtime"), func() error {
			if err := svc.Zombied.ShutdownRuntime(ctx); err != nil {
				return err
			}
			return svc.Cron.Shutdown(ctx)
		}},
		{5, ServiceHub, []byte("shutdown"), func() error {
			return svc.Hub.Shutdown(ctx)
		}},
		{6, ServiceEdge, []byte("shutdown"), func() error {
			return svc.Edge.Shutdown(ctx)
		}},
		{7, ServiceCfg, []byte("shutdown"), func() error {
			return svc.Cfg.Shutdown(ctx)
		}},
		{8, ServiceLogs, []byte("flush-and-shutdown"), func() error {
			if err := svc.Logs.FlushAndShutdown(ctx); err != nil {
				return err
			}
			return svc.Stats.FlushAndShutdown(ctx)
		}},
	}

	for _, s := range steps {
		event := DrainEvent{
			Step:    s.step,
			Service: s.service,
			Action:  s.action,
		}

		if err := s.fn(); err != nil {
			event.Err = err
			result.Events = append(result.Events, event)
			return result, errors.Join(ErrDrainStep, err)
		}

		result.Events = append(result.Events, event)
	}

	result.Completed = true
	return result, nil
}

// CheckHostAllowed verifies a connecting host is allowed. Returns
// ErrHostRejected if the host has been removed from the cluster.
func (ds *DrainSequencer) CheckHostAllowed(hostID []byte) error {
	if !ds.cluster.IsHostAllowed(hostID) {
		return ErrHostRejected
	}
	return nil
}
