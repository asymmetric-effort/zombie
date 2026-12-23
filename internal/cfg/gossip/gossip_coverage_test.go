package gossip

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/asymmetric-effort/zombie/internal/cfg/merkle"
	cfgpb "github.com/asymmetric-effort/zombie/proto/cfg"
	"google.golang.org/grpc"
)

// TestCopyBytesNil verifies copyBytes returns nil for nil input.
func TestCopyBytesNil(t *testing.T) {
	if got := copyBytes(nil); got != nil {
		t.Errorf("copyBytes(nil) = %v, want nil", got)
	}
}

// TestCopyBytesEmpty verifies copyBytes returns empty slice for empty input.
func TestCopyBytesEmpty(t *testing.T) {
	got := copyBytes([]byte{})
	if got == nil || len(got) != 0 {
		t.Errorf("copyBytes([]byte{}) = %v, want empty", got)
	}
}

// TestCopyBytesIsolation verifies the copy is independent.
func TestCopyBytesIsolation(t *testing.T) {
	orig := []byte("hello")
	cp := copyBytes(orig)
	cp[0] = 'X'
	if orig[0] == 'X' {
		t.Error("modifying copy affected original")
	}
}

// TestEngineStartStopWithInterval verifies lifecycle with custom interval.
func TestEngineStartStopWithInterval(t *testing.T) {
	dir := t.TempDir()
	store, err := merkle.NewStore([]byte(filepath.Join(dir, "store.dat")))
	if err != nil {
		t.Fatal(err)
	}

	engine := NewEngine(Config{
		Peers:    NewPeerList(),
		Store:    store,
		Interval: 10 * time.Millisecond,
		Fanout:   1,
	})
	engine.Start()
	time.Sleep(50 * time.Millisecond)
	engine.Stop()
}

// TestGossipWithDialError verifies that dial errors are handled gracefully.
func TestGossipWithDialError(t *testing.T) {
	dir := t.TempDir()
	store, err := merkle.NewStore([]byte(filepath.Join(dir, "store.dat")))
	if err != nil {
		t.Fatal(err)
	}

	pl := NewPeerList()
	pl.Add(Peer{ID: [16]byte{1}, Address: []byte("peer1:9000")})

	engine := NewEngine(Config{
		Peers:  pl,
		Store:  store,
		Fanout: 1,
	})
	engine.dial = func(addr []byte) (cfgpb.CfgClient, func(), error) {
		return nil, nil, fmt.Errorf("dial failed")
	}

	// Should not panic.
	engine.GossipOnce()
}

// TestGossipWithCompareError verifies that CompareTree errors are handled.
func TestGossipWithCompareError(t *testing.T) {
	dir := t.TempDir()
	store, err := merkle.NewStore([]byte(filepath.Join(dir, "store.dat")))
	if err != nil {
		t.Fatal(err)
	}

	pl := NewPeerList()
	pl.Add(Peer{ID: [16]byte{1}, Address: []byte("peer1:9000")})

	engine := NewEngine(Config{
		Peers:  pl,
		Store:  store,
		Fanout: 1,
	})

	engine.dial = func(addr []byte) (cfgpb.CfgClient, func(), error) {
		return &errorCfgClient{}, func() {}, nil
	}

	// Should not panic.
	engine.GossipOnce()
}

// errorCfgClient returns errors for all RPC calls.
type errorCfgClient struct {
	cfgpb.CfgClient
}

func (e *errorCfgClient) CompareTrees(_ context.Context, _ *cfgpb.CompareRequest, _ ...grpc.CallOption) (*cfgpb.CompareResponse, error) {
	return nil, fmt.Errorf("compare failed")
}

// TestGossipRoundNoPeers verifies no panic when peer list is empty.
func TestGossipRoundNoPeers(t *testing.T) {
	dir := t.TempDir()
	store, err := merkle.NewStore([]byte(filepath.Join(dir, "store.dat")))
	if err != nil {
		t.Fatal(err)
	}

	engine := NewEngine(Config{
		Peers:  NewPeerList(),
		Store:  store,
		Fanout: 3,
	})

	// Should not panic.
	engine.GossipOnce()
}

// TestDefaultGossipConstants verifies default values.
func TestDefaultGossipConstants(t *testing.T) {
	if DefaultGossipInterval != time.Second {
		t.Errorf("DefaultGossipInterval = %v", DefaultGossipInterval)
	}
	if DefaultGossipFanout != 3 {
		t.Errorf("DefaultGossipFanout = %d", DefaultGossipFanout)
	}
}

// TestNewEngineDefaults verifies default interval and fanout.
func TestNewEngineDefaults(t *testing.T) {
	dir := t.TempDir()
	store, err := merkle.NewStore([]byte(filepath.Join(dir, "store.dat")))
	if err != nil {
		t.Fatal(err)
	}

	engine := NewEngine(Config{
		Peers: NewPeerList(),
		Store: store,
	})

	if engine.interval != DefaultGossipInterval {
		t.Errorf("interval = %v, want %v", engine.interval, DefaultGossipInterval)
	}
	if engine.fanout != DefaultGossipFanout {
		t.Errorf("fanout = %d, want %d", engine.fanout, DefaultGossipFanout)
	}
}

// TestDefaultDialInvalidAddress verifies defaultDial handles connection errors.
func TestDefaultDialInvalidAddress(t *testing.T) {
	dir := t.TempDir()
	store, err := merkle.NewStore([]byte(filepath.Join(dir, "store.dat")))
	if err != nil {
		t.Fatal(err)
	}

	engine := NewEngine(Config{
		Peers: NewPeerList(),
		Store: store,
	})

	// defaultDial creates a gRPC client which may not fail on NewClient
	// but will fail on actual RPC calls. Test that it returns non-nil.
	client, cleanup, err := engine.defaultDial([]byte("localhost:0"))
	if err != nil {
		// Some implementations may return error for invalid addresses.
		return
	}
	if client == nil {
		t.Error("expected non-nil client")
	}
	if cleanup != nil {
		cleanup()
	}
}
