package stats

import (
	"os"
	"path/filepath"
	"testing"

	pb "github.com/asymmetric-effort/zombie/proto/stats"
)

func TestRouterNamespaceRouting(t *testing.T) {
	tmpDir := t.TempDir()

	router := NewRouter([]byte(tmpDir))
	defer router.Close()

	// Route messages to two different namespaces.
	msg1 := &pb.StatsMessage{
		Healthy:   true,
		Heartbeat: 1,
		Entries: []*pb.StatsEntry{
			{Key: []byte("cpu"), Value: &pb.StatsValue{Value: &pb.StatsValue_DoubleValue{DoubleValue: 0.5}}},
		},
	}
	msg2 := &pb.StatsMessage{
		Healthy:   true,
		Heartbeat: 2,
		Entries: []*pb.StatsEntry{
			{Key: []byte("mem"), Value: &pb.StatsValue{Value: &pb.StatsValue_Uint64Value{Uint64Value: 2048}}},
		},
	}

	router.Route([]byte("func-a"), msg1)
	router.Route([]byte("zombied"), msg2)

	if router.Received() != 2 {
		t.Errorf("expected 2 received, got %d", router.Received())
	}
	if router.NamespaceCount() != 2 {
		t.Errorf("expected 2 namespaces, got %d", router.NamespaceCount())
	}

	// Verify directories were created.
	for _, ns := range []string{"func-a", "zombied"} {
		dir := filepath.Join(tmpDir, ns)
		info, err := os.Stat(dir)
		if err != nil {
			t.Errorf("namespace dir %s not created: %v", ns, err)
		} else if !info.IsDir() {
			t.Errorf("%s is not a directory", ns)
		}
	}
}

func TestRouterRecordDropped(t *testing.T) {
	tmpDir := t.TempDir()
	router := NewRouter([]byte(tmpDir))
	defer router.Close()

	router.RecordDropped()
	router.RecordDropped()
	if router.Dropped() != 2 {
		t.Errorf("expected 2 dropped, got %d", router.Dropped())
	}
}

func TestRouterFlush(t *testing.T) {
	tmpDir := t.TempDir()
	router := NewRouter([]byte(tmpDir))
	defer router.Close()

	msg := &pb.StatsMessage{Healthy: true, Heartbeat: 1}
	router.Route([]byte("test-ns"), msg)

	// Flush should not error.
	router.Flush()
}

func TestRouterNamespacesNeverCollide(t *testing.T) {
	// Function and service namespace names never collide by design:
	// functions cannot use service names. This test verifies that routing
	// to both a function-like name and a service-like name creates separate
	// namespaces.
	tmpDir := t.TempDir()
	router := NewRouter([]byte(tmpDir))
	defer router.Close()

	msg := &pb.StatsMessage{Healthy: true, Heartbeat: 1}

	// Simulate service stats.
	router.Route([]byte("zombie-edge"), msg)
	// Simulate function stats.
	router.Route([]byte("my-function"), msg)

	if router.NamespaceCount() != 2 {
		t.Errorf("expected 2 namespaces, got %d", router.NamespaceCount())
	}

	// Verify separate directories.
	for _, ns := range []string{"zombie-edge", "my-function"} {
		if _, err := os.Stat(filepath.Join(tmpDir, ns)); err != nil {
			t.Errorf("missing namespace dir for %s: %v", ns, err)
		}
	}
}
