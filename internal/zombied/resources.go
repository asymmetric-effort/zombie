package zombied

import (
	"errors"
	"sync"
	"time"
)

// Error values for resource limit enforcement.
var (
	// ErrReplicaLimitReached indicates the per-function replica limit is reached.
	ErrReplicaLimitReached = errors.New("resources: replica limit reached")

	// ErrHostReplicaLimit indicates the host-level replica limit is reached.
	ErrHostReplicaLimit = errors.New("resources: host replica limit reached")

	// ErrHostMemoryLimit indicates the host-level memory limit would be exceeded.
	ErrHostMemoryLimit = errors.New("resources: host memory limit would be exceeded")

	// ErrHostCPULimit indicates the host-level CPU limit would be exceeded.
	ErrHostCPULimit = errors.New("resources: host CPU limit would be exceeded")

	// ErrRuntimeExceeded indicates a replica exceeded its maximum runtime.
	ErrRuntimeExceeded = errors.New("resources: maximum runtime exceeded")
)

// ResourceEnforcer manages cgroup v2 resource limits for function replicas.
// It enforces memory limits (OOM kill), CPU limits (throttle), replica count
// limits per function per host, host-level aggregate limits via a parent
// cgroup, and runtime limits (SIGKILL after max_runtime, never retried).
type ResourceEnforcer struct {
	mu      sync.Mutex
	runtime ContainerRuntimeInterface

	// perFunction tracks replica counts per function ID.
	perFunction map[string]int

	// totalMemory tracks the aggregate memory allocated to replicas.
	totalMemory uint64

	// totalCPU tracks the aggregate CPU quota allocated to replicas.
	totalCPU uint64

	// totalReplicas tracks the total number of active replicas.
	totalReplicas int

	// hostLimits are the host-level aggregate limits.
	hostLimits HostResourceLimits

	// timers tracks runtime limit timers per replica ID.
	timers map[string]*time.Timer

	// onRuntimeExceeded is called when a replica exceeds its runtime limit.
	onRuntimeExceeded func(replicaID []byte, funcID []byte)
}

// NewResourceEnforcer creates a ResourceEnforcer with the given host limits.
func NewResourceEnforcer(rt ContainerRuntimeInterface, limits HostResourceLimits) *ResourceEnforcer {
	return &ResourceEnforcer{
		runtime:     rt,
		perFunction: make(map[string]int),
		hostLimits:  limits,
		timers:      make(map[string]*time.Timer),
	}
}

// SetRuntimeExceededCallback sets the callback invoked when a replica
// exceeds its maximum runtime. The callback receives the replica ID and
// function ID.
func (re *ResourceEnforcer) SetRuntimeExceededCallback(fn func(replicaID []byte, funcID []byte)) {
	re.mu.Lock()
	defer re.mu.Unlock()
	re.onRuntimeExceeded = fn
}

// CheckLimits verifies that a new replica with the given configuration
// would not exceed any limits. It does not allocate resources.
func (re *ResourceEnforcer) CheckLimits(funcID []byte, cfg FunctionConfig) error {
	re.mu.Lock()
	defer re.mu.Unlock()
	return re.checkLimitsLocked(funcID, cfg)
}

// checkLimitsLocked is the internal limit check. Caller must hold re.mu.
func (re *ResourceEnforcer) checkLimitsLocked(funcID []byte, cfg FunctionConfig) error {
	fid := string(funcID)

	// Per-function replica limit.
	if cfg.MaxReplicas > 0 && re.perFunction[fid] >= cfg.MaxReplicas {
		return ErrReplicaLimitReached
	}

	// Host-level replica limit.
	if re.hostLimits.MaxReplicas > 0 && re.totalReplicas >= re.hostLimits.MaxReplicas {
		return ErrHostReplicaLimit
	}

	// Host-level memory limit.
	if re.hostLimits.MaxMemoryBytes > 0 && re.totalMemory+cfg.MemoryLimitBytes > re.hostLimits.MaxMemoryBytes {
		return ErrHostMemoryLimit
	}

	// Host-level CPU limit.
	if re.hostLimits.MaxCPUQuotaUsec > 0 && re.totalCPU+cfg.CPUQuotaUsec > re.hostLimits.MaxCPUQuotaUsec {
		return ErrHostCPULimit
	}

	return nil
}

// Allocate reserves resources for a new replica and applies cgroup limits
// via the container runtime. It starts the runtime limit timer if
// MaxRuntimeSec is set.
func (re *ResourceEnforcer) Allocate(replicaID []byte, funcID []byte, cfg FunctionConfig) error {
	re.mu.Lock()
	defer re.mu.Unlock()

	if err := re.checkLimitsLocked(funcID, cfg); err != nil {
		return err
	}

	fid := string(funcID)
	rid := string(replicaID)

	// Apply cgroup limits via the container runtime.
	if cfg.MemoryLimitBytes > 0 {
		if err := re.runtime.SetMemoryLimit(replicaID, cfg.MemoryLimitBytes); err != nil {
			return err
		}
	}
	if cfg.CPUQuotaUsec > 0 {
		if err := re.runtime.SetCPULimit(replicaID, cfg.CPUQuotaUsec, cfg.CPUPeriodUsec); err != nil {
			return err
		}
	}

	// Track resources.
	re.perFunction[fid]++
	re.totalReplicas++
	re.totalMemory += cfg.MemoryLimitBytes
	re.totalCPU += cfg.CPUQuotaUsec

	// Start runtime limit timer.
	if cfg.MaxRuntimeSec > 0 {
		timer := time.AfterFunc(time.Duration(cfg.MaxRuntimeSec)*time.Second, func() {
			re.handleRuntimeExceeded(replicaID, funcID)
		})
		re.timers[rid] = timer
	}

	return nil
}

// Release frees the resources held by a replica.
func (re *ResourceEnforcer) Release(replicaID []byte, funcID []byte, cfg FunctionConfig) {
	re.mu.Lock()
	defer re.mu.Unlock()

	fid := string(funcID)
	rid := string(replicaID)

	if re.perFunction[fid] > 0 {
		re.perFunction[fid]--
		if re.perFunction[fid] == 0 {
			delete(re.perFunction, fid)
		}
	}

	if re.totalReplicas > 0 {
		re.totalReplicas--
	}
	if re.totalMemory >= cfg.MemoryLimitBytes {
		re.totalMemory -= cfg.MemoryLimitBytes
	}
	if re.totalCPU >= cfg.CPUQuotaUsec {
		re.totalCPU -= cfg.CPUQuotaUsec
	}

	// Cancel runtime timer.
	if timer, ok := re.timers[rid]; ok {
		timer.Stop()
		delete(re.timers, rid)
	}
}

// handleRuntimeExceeded kills a replica that has exceeded its maximum runtime.
// This is never retried.
func (re *ResourceEnforcer) handleRuntimeExceeded(replicaID []byte, funcID []byte) {
	// SIGKILL the container.
	_ = re.runtime.Kill(replicaID, 9)

	re.mu.Lock()
	rid := string(replicaID)
	delete(re.timers, rid)
	cb := re.onRuntimeExceeded
	re.mu.Unlock()

	if cb != nil {
		cb(replicaID, funcID)
	}
}

// TotalMemory returns the total allocated memory in bytes.
func (re *ResourceEnforcer) TotalMemory() uint64 {
	re.mu.Lock()
	defer re.mu.Unlock()
	return re.totalMemory
}

// TotalCPU returns the total allocated CPU quota in microseconds.
func (re *ResourceEnforcer) TotalCPU() uint64 {
	re.mu.Lock()
	defer re.mu.Unlock()
	return re.totalCPU
}

// TotalReplicas returns the total number of tracked replicas.
func (re *ResourceEnforcer) TotalReplicas() int {
	re.mu.Lock()
	defer re.mu.Unlock()
	return re.totalReplicas
}

// FunctionReplicas returns the number of replicas for a specific function.
func (re *ResourceEnforcer) FunctionReplicas(funcID []byte) int {
	re.mu.Lock()
	defer re.mu.Unlock()
	return re.perFunction[string(funcID)]
}
