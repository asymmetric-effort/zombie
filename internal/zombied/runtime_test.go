package zombied

import (
	"errors"
	"testing"
)

// TestRuntimeStartReplica verifies basic replica creation.
func TestRuntimeStartReplica(t *testing.T) {
	rt := NewRuntime(RuntimeConfig{
		HealthAddr:       []byte(":0"),
		ContainerRuntime: NewDefaultContainerRuntime(),
	})

	cfg := FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	}

	rep, err := rt.StartReplica([]byte("func-a"), cfg)
	if err != nil {
		t.Fatalf("StartReplica() = %v", err)
	}
	defer rep.Stop()

	if rt.ReplicaCount() != 1 {
		t.Errorf("ReplicaCount() = %d, want 1", rt.ReplicaCount())
	}
}

// TestRuntimeRemoveReplica verifies replica removal.
func TestRuntimeRemoveReplica(t *testing.T) {
	rt := NewRuntime(RuntimeConfig{
		HealthAddr:       []byte(":0"),
		ContainerRuntime: NewDefaultContainerRuntime(),
	})

	cfg := FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	}

	rep, err := rt.StartReplica([]byte("func-a"), cfg)
	if err != nil {
		t.Fatalf("StartReplica() = %v", err)
	}

	rt.RemoveReplica(rep.ID())

	if rt.ReplicaCount() != 0 {
		t.Errorf("ReplicaCount() after remove = %d, want 0", rt.ReplicaCount())
	}

	rep.Stop()
}

// TestRuntimeStopPreventsNewReplicas verifies Stop prevents new replicas.
func TestRuntimeStopPreventsNewReplicas(t *testing.T) {
	rt := NewRuntime(RuntimeConfig{
		HealthAddr:       []byte(":0"),
		ContainerRuntime: NewDefaultContainerRuntime(),
	})

	if err := rt.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}

	_, err := rt.StartReplica([]byte("func-a"), FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	})
	if !errors.Is(err, ErrRuntimeStopped) {
		t.Errorf("StartReplica after Stop = %v, want ErrRuntimeStopped", err)
	}
}

// TestRuntimeReplicaLimit verifies per-function replica limits.
func TestRuntimeReplicaLimit(t *testing.T) {
	rt := NewRuntime(RuntimeConfig{
		HealthAddr:       []byte(":0"),
		ContainerRuntime: NewDefaultContainerRuntime(),
	})

	cfg := FunctionConfig{
		BinaryPath:  []byte("/opt/bin/testfunc"),
		MaxReplicas: 1,
	}

	rep1, err := rt.StartReplica([]byte("func-a"), cfg)
	if err != nil {
		t.Fatalf("StartReplica 1 = %v", err)
	}
	defer rep1.Stop()

	_, err = rt.StartReplica([]byte("func-a"), cfg)
	if err == nil {
		t.Error("StartReplica 2 should fail due to replica limit")
	}
}

// TestRuntimeHostReplicaLimit verifies host-level replica limits.
func TestRuntimeHostReplicaLimit(t *testing.T) {
	rt := NewRuntime(RuntimeConfig{
		HealthAddr:       []byte(":0"),
		ContainerRuntime: NewDefaultContainerRuntime(),
		HostLimits: HostResourceLimits{
			MaxReplicas: 1,
		},
	})

	cfg := FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	}

	rep1, err := rt.StartReplica([]byte("func-a"), cfg)
	if err != nil {
		t.Fatalf("StartReplica 1 = %v", err)
	}
	defer rep1.Stop()

	_, err = rt.StartReplica([]byte("func-b"), cfg)
	if err == nil {
		t.Error("StartReplica 2 should fail due to host replica limit")
	}
}

// TestRuntimeHostMemoryLimit verifies host-level memory limits.
func TestRuntimeHostMemoryLimit(t *testing.T) {
	rt := NewRuntime(RuntimeConfig{
		HealthAddr:       []byte(":0"),
		ContainerRuntime: NewDefaultContainerRuntime(),
		HostLimits: HostResourceLimits{
			MaxMemoryBytes: 100,
		},
	})

	cfg := FunctionConfig{
		BinaryPath:       []byte("/opt/bin/testfunc"),
		MemoryLimitBytes: 60,
	}

	rep1, err := rt.StartReplica([]byte("func-a"), cfg)
	if err != nil {
		t.Fatalf("StartReplica 1 = %v", err)
	}
	defer rep1.Stop()

	_, err = rt.StartReplica([]byte("func-b"), cfg)
	if err == nil {
		t.Error("StartReplica 2 should fail due to host memory limit")
	}
}

// TestRuntimeHostCPULimit verifies host-level CPU limits.
func TestRuntimeHostCPULimit(t *testing.T) {
	rt := NewRuntime(RuntimeConfig{
		HealthAddr:       []byte(":0"),
		ContainerRuntime: NewDefaultContainerRuntime(),
		HostLimits: HostResourceLimits{
			MaxCPUQuotaUsec: 100000,
		},
	})

	cfg := FunctionConfig{
		BinaryPath:   []byte("/opt/bin/testfunc"),
		CPUQuotaUsec: 60000,
	}

	rep1, err := rt.StartReplica([]byte("func-a"), cfg)
	if err != nil {
		t.Fatalf("StartReplica 1 = %v", err)
	}
	defer rep1.Stop()

	_, err = rt.StartReplica([]byte("func-b"), cfg)
	if err == nil {
		t.Error("StartReplica 2 should fail due to host CPU limit")
	}
}

// TestRuntimeStopCleansUpReplicas verifies Stop cleans up all replicas.
func TestRuntimeStopCleansUpReplicas(t *testing.T) {
	rt := NewRuntime(RuntimeConfig{
		HealthAddr:       []byte(":0"),
		ContainerRuntime: NewDefaultContainerRuntime(),
	})

	cfg := FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	}

	_, err := rt.StartReplica([]byte("func-a"), cfg)
	if err != nil {
		t.Fatalf("StartReplica = %v", err)
	}

	if err := rt.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}

	if rt.ReplicaCount() != 0 {
		t.Errorf("ReplicaCount() after Stop = %d, want 0", rt.ReplicaCount())
	}
}

// TestNewDefaultContainerRuntime verifies the noop runtime.
func TestNewDefaultContainerRuntime(t *testing.T) {
	rt := NewDefaultContainerRuntime()
	if err := rt.Create([]byte("test"), []byte("/bundle")); err != nil {
		t.Errorf("Create() = %v", err)
	}
	if err := rt.Start([]byte("test")); err != nil {
		t.Errorf("Start() = %v", err)
	}
	if err := rt.Kill([]byte("test"), 9); err != nil {
		t.Errorf("Kill() = %v", err)
	}
	if err := rt.Delete([]byte("test"), true); err != nil {
		t.Errorf("Delete() = %v", err)
	}
	state, err := rt.State([]byte("test"))
	if err != nil {
		t.Errorf("State() = %v", err)
	}
	if len(state) == 0 {
		t.Error("State() returned empty")
	}
	if err := rt.SetMemoryLimit([]byte("test"), 1024); err != nil {
		t.Errorf("SetMemoryLimit() = %v", err)
	}
	if err := rt.SetCPULimit([]byte("test"), 100, 100); err != nil {
		t.Errorf("SetCPULimit() = %v", err)
	}
}
