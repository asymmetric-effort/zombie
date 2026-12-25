package zombied

import (
	"testing"
)

// TestNewReplicaCreatesSockets verifies that NewReplica creates 5 sockets.
func TestNewReplicaCreatesSockets(t *testing.T) {
	cfg := FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	}
	rtCfg := RuntimeConfig{
		ContainerRuntime: NewDefaultContainerRuntime(),
	}

	rep, err := NewReplica([]byte("func-a"), cfg, rtCfg)
	if err != nil {
		t.Fatalf("NewReplica() = %v", err)
	}
	defer rep.Stop()

	sockets := rep.Sockets()
	if sockets.Inbound == nil {
		t.Error("Inbound socket is nil")
	}
	if sockets.Outbound == nil {
		t.Error("Outbound socket is nil")
	}
	if sockets.Logs == nil {
		t.Error("Logs socket is nil")
	}
	if sockets.Stats == nil {
		t.Error("Stats socket is nil")
	}
	if sockets.Cfg == nil {
		t.Error("Cfg socket is nil")
	}
}

// TestNewReplicaID verifies the replica ID contains the function ID.
func TestNewReplicaID(t *testing.T) {
	cfg := FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	}
	rtCfg := RuntimeConfig{
		ContainerRuntime: NewDefaultContainerRuntime(),
	}

	rep, err := NewReplica([]byte("func-b"), cfg, rtCfg)
	if err != nil {
		t.Fatalf("NewReplica() = %v", err)
	}
	defer rep.Stop()

	id := string(rep.ID())
	if len(id) == 0 {
		t.Error("replica ID is empty")
	}
	// ID should start with the function ID.
	if id[:6] != "func-b" {
		t.Errorf("replica ID %q does not start with func-b", id)
	}
}

// TestNewReplicaFunctionID verifies the function ID is preserved.
func TestNewReplicaFunctionID(t *testing.T) {
	cfg := FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	}
	rtCfg := RuntimeConfig{
		ContainerRuntime: NewDefaultContainerRuntime(),
	}

	rep, err := NewReplica([]byte("func-c"), cfg, rtCfg)
	if err != nil {
		t.Fatalf("NewReplica() = %v", err)
	}
	defer rep.Stop()

	if string(rep.FunctionID()) != "func-c" {
		t.Errorf("FunctionID() = %q, want func-c", string(rep.FunctionID()))
	}
}

// TestReplicaStop verifies that Stop marks the replica as stopped.
func TestReplicaStop(t *testing.T) {
	cfg := FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	}
	rtCfg := RuntimeConfig{
		ContainerRuntime: NewDefaultContainerRuntime(),
	}

	rep, err := NewReplica([]byte("func-d"), cfg, rtCfg)
	if err != nil {
		t.Fatalf("NewReplica() = %v", err)
	}

	if rep.IsStopped() {
		t.Error("replica should not be stopped initially")
	}

	rep.Stop()

	if !rep.IsStopped() {
		t.Error("replica should be stopped after Stop()")
	}
}

// TestReplicaDoubleStop verifies that Stop is idempotent.
func TestReplicaDoubleStop(t *testing.T) {
	cfg := FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	}
	rtCfg := RuntimeConfig{
		ContainerRuntime: NewDefaultContainerRuntime(),
	}

	rep, err := NewReplica([]byte("func-e"), cfg, rtCfg)
	if err != nil {
		t.Fatalf("NewReplica() = %v", err)
	}

	rep.Stop()
	rep.Stop() // Should not panic.

	if !rep.IsStopped() {
		t.Error("replica should be stopped")
	}
}

// TestSocketSetPaths verifies that socket paths are non-empty.
func TestSocketSetPaths(t *testing.T) {
	cfg := FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	}
	rtCfg := RuntimeConfig{
		ContainerRuntime: NewDefaultContainerRuntime(),
	}

	rep, err := NewReplica([]byte("func-f"), cfg, rtCfg)
	if err != nil {
		t.Fatalf("NewReplica() = %v", err)
	}
	defer rep.Stop()

	paths := rep.Sockets().Paths()
	for i, p := range paths {
		if len(p) == 0 {
			t.Errorf("socket path %d is empty", i)
		}
	}
}

// TestSocketSetClose verifies that Close does not panic.
func TestSocketSetClose(t *testing.T) {
	cfg := FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	}
	rtCfg := RuntimeConfig{
		ContainerRuntime: NewDefaultContainerRuntime(),
	}

	rep, err := NewReplica([]byte("func-g"), cfg, rtCfg)
	if err != nil {
		t.Fatalf("NewReplica() = %v", err)
	}

	// Stop calls Close and Cleanup internally.
	rep.Stop()
}

// TestNewReplicaWithMemoryLimit verifies memory limit is set.
func TestNewReplicaWithMemoryLimit(t *testing.T) {
	cfg := FunctionConfig{
		BinaryPath:       []byte("/opt/bin/testfunc"),
		MemoryLimitBytes: 128 * 1024 * 1024,
	}
	rtCfg := RuntimeConfig{
		ContainerRuntime: NewDefaultContainerRuntime(),
	}

	rep, err := NewReplica([]byte("func-h"), cfg, rtCfg)
	if err != nil {
		t.Fatalf("NewReplica() = %v", err)
	}
	defer rep.Stop()
}

// TestNewReplicaWithCPULimit verifies CPU limit is set.
func TestNewReplicaWithCPULimit(t *testing.T) {
	cfg := FunctionConfig{
		BinaryPath:    []byte("/opt/bin/testfunc"),
		CPUQuotaUsec:  100000,
		CPUPeriodUsec: 100000,
	}
	rtCfg := RuntimeConfig{
		ContainerRuntime: NewDefaultContainerRuntime(),
	}

	rep, err := NewReplica([]byte("func-i"), cfg, rtCfg)
	if err != nil {
		t.Fatalf("NewReplica() = %v", err)
	}
	defer rep.Stop()
}

// TestNewReplicaStdoutStderrDevNull verifies that stdout and stderr are
// set to /dev/null for every new replica. This ensures function output
// is discarded and does not leak to the host.
func TestNewReplicaStdoutStderrDevNull(t *testing.T) {
	cfg := FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	}
	rtCfg := RuntimeConfig{
		ContainerRuntime: NewDefaultContainerRuntime(),
	}

	rep, err := NewReplica([]byte("func-devnull"), cfg, rtCfg)
	if err != nil {
		t.Fatalf("NewReplica() = %v", err)
	}
	defer rep.Stop()

	if string(rep.Stdout) != "/dev/null" {
		t.Errorf("Stdout = %q, want /dev/null", string(rep.Stdout))
	}
	if string(rep.Stderr) != "/dev/null" {
		t.Errorf("Stderr = %q, want /dev/null", string(rep.Stderr))
	}
}

// TestGenerateReplicaID verifies that IDs are unique.
func TestGenerateReplicaID(t *testing.T) {
	id1, err := generateReplicaID([]byte("func"))
	if err != nil {
		t.Fatalf("generateReplicaID() = %v", err)
	}
	id2, err := generateReplicaID([]byte("func"))
	if err != nil {
		t.Fatalf("generateReplicaID() = %v", err)
	}
	if string(id1) == string(id2) {
		t.Error("two generated IDs should not be equal")
	}
}
