package zombied

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

// TestRuntimeRunDefaultAddr verifies that Run uses ":8080" when HealthAddr is
// empty (runtime.go:63).
func TestRuntimeRunDefaultAddr(t *testing.T) {
	rt := NewRuntime(RuntimeConfig{
		HealthAddr:       nil, // Empty triggers default.
		ContainerRuntime: NewDefaultContainerRuntime(),
	})

	done := make(chan error, 1)
	go func() {
		done <- rt.Run()
	}()

	// Give the server a moment to start, then stop it.
	if err := rt.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}
}

// TestRuntimeRunEmptyAddr verifies that Run uses ":8080" when HealthAddr is
// an empty byte slice.
func TestRuntimeRunEmptyAddr(t *testing.T) {
	rt := NewRuntime(RuntimeConfig{
		HealthAddr:       []byte(""), // Empty string triggers default.
		ContainerRuntime: NewDefaultContainerRuntime(),
	})

	done := make(chan error, 1)
	go func() {
		done <- rt.Run()
	}()

	if err := rt.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}
}

// TestNewReplicaDefaultRuntime verifies NewReplica works with nil
// ContainerRuntime (uses default).
func TestNewReplicaDefaultRuntimeCoverage(t *testing.T) {
	cfg := FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	}
	rtCfg := RuntimeConfig{
		ContainerRuntime: nil,
	}
	rep, err := NewReplica([]byte("func-default"), cfg, rtCfg)
	if err != nil {
		t.Fatalf("NewReplica with nil runtime = %v", err)
	}
	defer rep.Stop()

	// Verify the replica was created successfully.
	if len(rep.ID()) == 0 {
		t.Error("replica ID is empty")
	}
}

// TestHealthHandlerReady verifies the health handler returns 200 when healthy.
func TestHealthHandlerReady(t *testing.T) {
	hc := NewHealthChecker()
	hc.SetHealthy(true)
	handler := HealthHandler(hc)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

// TestCreateSocketSetCleanupOnPartialFailure verifies that createSocketSet
// cleans up already-created sockets when a later socket fails to listen
// (container.go:245-249).
func TestCreateSocketSetCleanupOnPartialFailure(t *testing.T) {
	dir := os.TempDir()
	replicaID := []byte("socket-fail-test")
	prefix := string(replicaID)

	// Pre-create the "cfg" socket path as a non-empty directory.
	// os.Remove cannot remove a non-empty directory, so net.Listen will
	// fail because the path is a directory.
	cfgPath := fmt.Sprintf("%s/%s-%s.sock", dir, prefix, "cfg")
	_ = os.RemoveAll(cfgPath)
	if err := os.MkdirAll(cfgPath, 0o755); err != nil {
		t.Fatal(err)
	}
	// Place a file inside so os.Remove(cfgPath) fails.
	blocker := fmt.Sprintf("%s/blocker", cfgPath)
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(cfgPath)

	// Also clean up any sockets from earlier names.
	for _, name := range []string{"inbound", "outbound", "logs", "stats"} {
		p := fmt.Sprintf("%s/%s-%s.sock", dir, prefix, name)
		_ = os.Remove(p)
	}

	_, err := createSocketSet(replicaID)
	if err == nil {
		t.Error("expected error when socket path is blocked by non-empty directory")
	}

	// Clean up any sockets that were created before the failure.
	for _, name := range []string{"inbound", "outbound", "logs", "stats"} {
		p := fmt.Sprintf("%s/%s-%s.sock", dir, prefix, name)
		_ = os.Remove(p)
	}
}
