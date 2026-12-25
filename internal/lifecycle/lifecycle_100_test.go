package lifecycle

import (
	"context"
	"testing"
	"time"
)

// TestRemoveHostDrainError verifies that RemoveHost returns the error from
// Drain when the drain sequence fails.
func TestRemoveHostDrainError(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	svc := newTestHostServices([]byte("h1"))

	// Make Drain fail by having edge.StopIngress return an error.
	svc.Edge.(*mockEdge).stopIngressFn = func() error { return errMock }

	result, err := ds.RemoveHost(context.Background(), svc, DrainConfig{
		Force:        true,
		DrainTimeout: time.Second,
	})
	if err == nil {
		t.Fatal("expected error from drain failure during RemoveHost")
	}
	if result == nil {
		t.Fatal("expected non-nil result even on drain error")
	}
}
