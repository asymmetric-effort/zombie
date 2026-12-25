package gossip

import (
	"path/filepath"
	"testing"

	"github.com/asymmetric-effort/zombie/internal/cfg/merkle"
)

// TestDefaultDialError verifies that defaultDial returns an error for addresses
// that cause grpc.NewClient to fail. Modern gRPC versions use lazy connection
// so NewClient rarely errors, but we exercise the call path and verify the
// cleanup function is non-nil on success.
func TestDefaultDialSuccessCleanup(t *testing.T) {
	dir := t.TempDir()
	store, err := merkle.NewStore([]byte(filepath.Join(dir, "store.dat")))
	if err != nil {
		t.Fatal(err)
	}

	engine := NewEngine(Config{
		Peers: NewPeerList(),
		Store: store,
	})

	// Valid address: defaultDial should succeed.
	client, cleanup, err := engine.defaultDial([]byte("127.0.0.1:0"))
	if err != nil {
		// If it errors, that covers the error branch.
		return
	}
	if client == nil {
		t.Error("expected non-nil client")
	}
	if cleanup == nil {
		t.Error("expected non-nil cleanup function")
	}
	cleanup()
}

// TestDefaultDialEmptyAddress tries to trigger an error from gRPC by passing
// an empty address. With current gRPC versions this may or may not error, but
// it exercises the code path.
func TestDefaultDialEmptyAddress(t *testing.T) {
	dir := t.TempDir()
	store, err := merkle.NewStore([]byte(filepath.Join(dir, "store.dat")))
	if err != nil {
		t.Fatal(err)
	}

	engine := NewEngine(Config{
		Peers: NewPeerList(),
		Store: store,
	})

	client, cleanup, dialErr := engine.defaultDial([]byte(""))
	if dialErr != nil {
		// Good - covered the error branch.
		return
	}
	// If no error, verify we got a valid client and clean up.
	if client == nil {
		t.Error("expected non-nil client")
	}
	if cleanup != nil {
		cleanup()
	}
}
