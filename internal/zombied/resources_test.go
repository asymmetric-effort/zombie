package zombied

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// TestResourceEnforcerAllocateRelease verifies basic allocation and release.
func TestResourceEnforcerAllocateRelease(t *testing.T) {
	rt := NewDefaultContainerRuntime()
	re := NewResourceEnforcer(rt, HostResourceLimits{})

	cfg := FunctionConfig{
		MemoryLimitBytes: 128 * 1024 * 1024,
		CPUQuotaUsec:     100000,
	}

	err := re.Allocate([]byte("r1"), []byte("func-a"), cfg)
	if err != nil {
		t.Fatalf("Allocate() = %v", err)
	}

	if re.TotalReplicas() != 1 {
		t.Errorf("TotalReplicas() = %d, want 1", re.TotalReplicas())
	}
	if re.TotalMemory() != 128*1024*1024 {
		t.Errorf("TotalMemory() = %d", re.TotalMemory())
	}
	if re.TotalCPU() != 100000 {
		t.Errorf("TotalCPU() = %d", re.TotalCPU())
	}

	re.Release([]byte("r1"), []byte("func-a"), cfg)

	if re.TotalReplicas() != 0 {
		t.Errorf("TotalReplicas() after release = %d", re.TotalReplicas())
	}
	if re.TotalMemory() != 0 {
		t.Errorf("TotalMemory() after release = %d", re.TotalMemory())
	}
}

// TestResourceEnforcerPerFunctionLimit verifies per-function replica limits.
func TestResourceEnforcerPerFunctionLimit(t *testing.T) {
	rt := NewDefaultContainerRuntime()
	re := NewResourceEnforcer(rt, HostResourceLimits{})

	cfg := FunctionConfig{
		MaxReplicas: 2,
	}

	if err := re.Allocate([]byte("r1"), []byte("func-a"), cfg); err != nil {
		t.Fatalf("Allocate(r1) = %v", err)
	}
	if err := re.Allocate([]byte("r2"), []byte("func-a"), cfg); err != nil {
		t.Fatalf("Allocate(r2) = %v", err)
	}

	err := re.Allocate([]byte("r3"), []byte("func-a"), cfg)
	if !errors.Is(err, ErrReplicaLimitReached) {
		t.Errorf("Allocate(r3) = %v, want ErrReplicaLimitReached", err)
	}
}

// TestResourceEnforcerHostReplicaLimit verifies host-level replica limits.
func TestResourceEnforcerHostReplicaLimit(t *testing.T) {
	rt := NewDefaultContainerRuntime()
	re := NewResourceEnforcer(rt, HostResourceLimits{
		MaxReplicas: 2,
	})

	cfg := FunctionConfig{}

	if err := re.Allocate([]byte("r1"), []byte("func-a"), cfg); err != nil {
		t.Fatalf("Allocate(r1) = %v", err)
	}
	if err := re.Allocate([]byte("r2"), []byte("func-b"), cfg); err != nil {
		t.Fatalf("Allocate(r2) = %v", err)
	}

	err := re.Allocate([]byte("r3"), []byte("func-c"), cfg)
	if !errors.Is(err, ErrHostReplicaLimit) {
		t.Errorf("Allocate(r3) = %v, want ErrHostReplicaLimit", err)
	}
}

// TestResourceEnforcerHostMemoryLimit verifies host-level memory limits.
func TestResourceEnforcerHostMemoryLimit(t *testing.T) {
	rt := NewDefaultContainerRuntime()
	re := NewResourceEnforcer(rt, HostResourceLimits{
		MaxMemoryBytes: 256 * 1024 * 1024,
	})

	cfg := FunctionConfig{
		MemoryLimitBytes: 200 * 1024 * 1024,
	}

	if err := re.Allocate([]byte("r1"), []byte("func-a"), cfg); err != nil {
		t.Fatalf("Allocate(r1) = %v", err)
	}

	err := re.Allocate([]byte("r2"), []byte("func-b"), cfg)
	if !errors.Is(err, ErrHostMemoryLimit) {
		t.Errorf("Allocate(r2) = %v, want ErrHostMemoryLimit", err)
	}
}

// TestResourceEnforcerHostCPULimit verifies host-level CPU limits.
func TestResourceEnforcerHostCPULimit(t *testing.T) {
	rt := NewDefaultContainerRuntime()
	re := NewResourceEnforcer(rt, HostResourceLimits{
		MaxCPUQuotaUsec: 200000,
	})

	cfg := FunctionConfig{
		CPUQuotaUsec: 150000,
	}

	if err := re.Allocate([]byte("r1"), []byte("func-a"), cfg); err != nil {
		t.Fatalf("Allocate(r1) = %v", err)
	}

	err := re.Allocate([]byte("r2"), []byte("func-b"), cfg)
	if !errors.Is(err, ErrHostCPULimit) {
		t.Errorf("Allocate(r2) = %v, want ErrHostCPULimit", err)
	}
}

// TestResourceEnforcerCheckLimitsNoAllocate verifies CheckLimits does not allocate.
func TestResourceEnforcerCheckLimitsNoAllocate(t *testing.T) {
	rt := NewDefaultContainerRuntime()
	re := NewResourceEnforcer(rt, HostResourceLimits{})

	cfg := FunctionConfig{
		MemoryLimitBytes: 100,
	}

	if err := re.CheckLimits([]byte("func-a"), cfg); err != nil {
		t.Fatalf("CheckLimits() = %v", err)
	}
	if re.TotalReplicas() != 0 {
		t.Error("CheckLimits should not allocate")
	}
}

// TestResourceEnforcerFunctionReplicas verifies per-function replica counting.
func TestResourceEnforcerFunctionReplicas(t *testing.T) {
	rt := NewDefaultContainerRuntime()
	re := NewResourceEnforcer(rt, HostResourceLimits{})

	cfg := FunctionConfig{}

	_ = re.Allocate([]byte("r1"), []byte("func-a"), cfg)
	_ = re.Allocate([]byte("r2"), []byte("func-a"), cfg)
	_ = re.Allocate([]byte("r3"), []byte("func-b"), cfg)

	if got := re.FunctionReplicas([]byte("func-a")); got != 2 {
		t.Errorf("FunctionReplicas(func-a) = %d, want 2", got)
	}
	if got := re.FunctionReplicas([]byte("func-b")); got != 1 {
		t.Errorf("FunctionReplicas(func-b) = %d, want 1", got)
	}
	if got := re.FunctionReplicas([]byte("func-c")); got != 0 {
		t.Errorf("FunctionReplicas(func-c) = %d, want 0", got)
	}
}

// TestResourceEnforcerRuntimeExceeded verifies SIGKILL on runtime exceeded.
func TestResourceEnforcerRuntimeExceeded(t *testing.T) {
	rt := NewDefaultContainerRuntime()
	re := NewResourceEnforcer(rt, HostResourceLimits{})

	var mu sync.Mutex
	var exceededReplica []byte
	re.SetRuntimeExceededCallback(func(replicaID []byte, funcID []byte) {
		mu.Lock()
		exceededReplica = append([]byte(nil), replicaID...)
		mu.Unlock()
	})

	cfg := FunctionConfig{
		MaxRuntimeSec: 1, // 1 second for fast test.
	}

	err := re.Allocate([]byte("r-timeout"), []byte("func-slow"), cfg)
	if err != nil {
		t.Fatalf("Allocate() = %v", err)
	}

	// Wait for the timer to fire.
	time.Sleep(1500 * time.Millisecond)

	mu.Lock()
	got := string(exceededReplica)
	mu.Unlock()

	if got != "r-timeout" {
		t.Errorf("exceeded replica = %q, want r-timeout", got)
	}
}

// TestResourceEnforcerReleaseStopsTimer verifies that Release cancels the timer.
func TestResourceEnforcerReleaseStopsTimer(t *testing.T) {
	rt := NewDefaultContainerRuntime()
	re := NewResourceEnforcer(rt, HostResourceLimits{})

	called := false
	re.SetRuntimeExceededCallback(func(replicaID []byte, funcID []byte) {
		called = true
	})

	cfg := FunctionConfig{
		MaxRuntimeSec: 1,
	}

	_ = re.Allocate([]byte("r-cancel"), []byte("func-fast"), cfg)
	re.Release([]byte("r-cancel"), []byte("func-fast"), cfg)

	time.Sleep(1500 * time.Millisecond)

	if called {
		t.Error("callback should not have been called after Release()")
	}
}

// TestResourceEnforcerReleaseUnknown verifies Release with unknown replica.
func TestResourceEnforcerReleaseUnknown(t *testing.T) {
	rt := NewDefaultContainerRuntime()
	re := NewResourceEnforcer(rt, HostResourceLimits{})

	cfg := FunctionConfig{
		MemoryLimitBytes: 100,
	}
	// Should not panic.
	re.Release([]byte("unknown"), []byte("func-x"), cfg)
}
