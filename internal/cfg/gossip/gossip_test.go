package gossip

import (
	"context"
	"crypto/tls"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/asymmetric-effort/zombie/internal/cfg/merkle"
	cfgpb "github.com/asymmetric-effort/zombie/proto/cfg"
	"google.golang.org/grpc"
)

// TestPeerListAddRemove verifies basic peer management.
func TestPeerListAddRemove(t *testing.T) {
	pl := NewPeerList()

	id := [16]byte{1}
	pl.Add(Peer{ID: id, Address: []byte("localhost:9000")})

	if pl.Len() != 1 {
		t.Errorf("Len = %d, want 1", pl.Len())
	}

	p := pl.Get(id)
	if p == nil {
		t.Fatal("expected peer, got nil")
	}
	if string(p.Address) != "localhost:9000" {
		t.Errorf("Address = %q, want %q", p.Address, "localhost:9000")
	}

	pl.Remove(id)
	if pl.Len() != 0 {
		t.Errorf("Len = %d after remove, want 0", pl.Len())
	}
}

// TestPeerListGetMissing verifies Get returns nil for unknown peers.
func TestPeerListGetMissing(t *testing.T) {
	pl := NewPeerList()
	if p := pl.Get([16]byte{99}); p != nil {
		t.Error("expected nil for missing peer")
	}
}

// TestPeerListRandomN verifies random peer selection.
func TestPeerListRandomN(t *testing.T) {
	pl := NewPeerList()
	for i := byte(0); i < 10; i++ {
		pl.Add(Peer{ID: [16]byte{i}, Address: []byte("addr")})
	}

	selected := pl.RandomN(3)
	if len(selected) != 3 {
		t.Errorf("selected %d peers, want 3", len(selected))
	}

	// All returned peers must be unique.
	seen := make(map[[16]byte]bool)
	for _, p := range selected {
		if seen[p.ID] {
			t.Error("duplicate peer in selection")
		}
		seen[p.ID] = true
	}
}

// TestPeerListRandomNFewerThanRequested verifies that RandomN returns all
// peers when fewer than n are available.
func TestPeerListRandomNFewerThanRequested(t *testing.T) {
	pl := NewPeerList()
	pl.Add(Peer{ID: [16]byte{1}, Address: []byte("a")})

	selected := pl.RandomN(5)
	if len(selected) != 1 {
		t.Errorf("selected %d, want 1", len(selected))
	}
}

// TestPeerListAll verifies All returns all peers.
func TestPeerListAll(t *testing.T) {
	pl := NewPeerList()
	pl.Add(Peer{ID: [16]byte{1}, Address: []byte("a")})
	pl.Add(Peer{ID: [16]byte{2}, Address: []byte("b")})

	all := pl.All()
	if len(all) != 2 {
		t.Errorf("All returned %d, want 2", len(all))
	}
}

// fakeCfgClient implements cfgpb.CfgClient for testing.
type fakeCfgClient struct {
	cfgpb.CfgClient
	compareCount  atomic.Int64
	exchangeCount atomic.Int64
	identical     bool
}

func (f *fakeCfgClient) CompareTrees(_ context.Context, _ *cfgpb.CompareRequest, _ ...grpc.CallOption) (*cfgpb.CompareResponse, error) {
	f.compareCount.Add(1)
	return &cfgpb.CompareResponse{Identical: f.identical}, nil
}

func (f *fakeCfgClient) ExchangeKeys(_ context.Context, _ *cfgpb.KeyExchangeRequest, _ ...grpc.CallOption) (*cfgpb.KeyExchangeResponse, error) {
	f.exchangeCount.Add(1)
	return &cfgpb.KeyExchangeResponse{Accepted: true}, nil
}

// TestGossipRound verifies that a gossip round contacts peers.
func TestGossipRound(t *testing.T) {
	dir := t.TempDir()
	store, err := merkle.NewStore([]byte(filepath.Join(dir, "store.dat")))
	if err != nil {
		t.Fatal(err)
	}
	_ = store.Set([]byte("key"), []byte("val"))

	fake := &fakeCfgClient{identical: false}

	pl := NewPeerList()
	pl.Add(Peer{ID: [16]byte{1}, Address: []byte("peer1:9000")})
	pl.Add(Peer{ID: [16]byte{2}, Address: []byte("peer2:9000")})

	engine := NewEngine(Config{
		Peers:  pl,
		Store:  store,
		Fanout: 2,
	})
	engine.dial = func(addr []byte) (cfgpb.CfgClient, func(), error) {
		return fake, func() {}, nil
	}

	engine.GossipOnce()

	if fake.compareCount.Load() != 2 {
		t.Errorf("compare count = %d, want 2", fake.compareCount.Load())
	}
	if fake.exchangeCount.Load() != 2 {
		t.Errorf("exchange count = %d, want 2", fake.exchangeCount.Load())
	}
}

// TestGossipRoundIdentical verifies no exchange when trees are identical.
func TestGossipRoundIdentical(t *testing.T) {
	dir := t.TempDir()
	store, err := merkle.NewStore([]byte(filepath.Join(dir, "store.dat")))
	if err != nil {
		t.Fatal(err)
	}

	fake := &fakeCfgClient{identical: true}

	pl := NewPeerList()
	pl.Add(Peer{ID: [16]byte{1}, Address: []byte("peer1:9000")})

	engine := NewEngine(Config{
		Peers:  pl,
		Store:  store,
		Fanout: 1,
	})
	engine.dial = func(addr []byte) (cfgpb.CfgClient, func(), error) {
		return fake, func() {}, nil
	}

	engine.GossipOnce()

	if fake.exchangeCount.Load() != 0 {
		t.Errorf("exchange count = %d, want 0 (trees identical)", fake.exchangeCount.Load())
	}
}

// TestGossipPeerCountAndInterval verifies that the engine uses the configured
// PeerCount and Interval values, and that exactly PeerCount peers are
// contacted per round.
func TestGossipPeerCountAndInterval(t *testing.T) {
	dir := t.TempDir()
	store, err := merkle.NewStore([]byte(filepath.Join(dir, "store.dat")))
	if err != nil {
		t.Fatal(err)
	}

	pl := NewPeerList()
	for i := byte(0); i < 10; i++ {
		pl.Add(Peer{ID: [16]byte{i}, Address: []byte("addr")})
	}

	engine := NewEngine(Config{
		Peers:     pl,
		Store:     store,
		PeerCount: 3,
		Interval:  time.Second,
	})

	// Verify accessor values.
	if engine.PeerCount() != 3 {
		t.Errorf("PeerCount() = %d, want 3", engine.PeerCount())
	}
	if engine.Interval() != time.Second {
		t.Errorf("Interval() = %v, want 1s", engine.Interval())
	}

	// Count how many peers are contacted in one round.
	var contacted int64
	fake := &fakeCfgClient{identical: true}
	engine.dial = func(addr []byte) (cfgpb.CfgClient, func(), error) {
		atomic.AddInt64(&contacted, 1)
		return fake, func() {}, nil
	}

	engine.GossipOnce()

	if contacted != 3 {
		t.Errorf("contacted %d peers, want exactly 3", contacted)
	}
}

// TestGossipPeerCountDefaultsToFanout verifies that PeerCount=0 falls back
// to Fanout and then to DefaultGossipFanout.
func TestGossipPeerCountDefaultsToFanout(t *testing.T) {
	dir := t.TempDir()
	store, err := merkle.NewStore([]byte(filepath.Join(dir, "store.dat")))
	if err != nil {
		t.Fatal(err)
	}

	// PeerCount=0, Fanout=5 -> should use 5.
	engine := NewEngine(Config{
		Peers:     NewPeerList(),
		Store:     store,
		PeerCount: 0,
		Fanout:    5,
	})
	if engine.PeerCount() != 5 {
		t.Errorf("PeerCount() = %d, want 5 (from Fanout)", engine.PeerCount())
	}

	// PeerCount=0, Fanout=0 -> should use DefaultGossipFanout (3).
	engine2 := NewEngine(Config{
		Peers: NewPeerList(),
		Store: store,
	})
	if engine2.PeerCount() != DefaultGossipFanout {
		t.Errorf("PeerCount() = %d, want %d (default)", engine2.PeerCount(), DefaultGossipFanout)
	}
}

// TestTLSConfigUsed verifies that when TLSConfig is set, TLSEnabled returns
// true and the engine stores the config.
func TestTLSConfigUsed(t *testing.T) {
	dir := t.TempDir()
	store, err := merkle.NewStore([]byte(filepath.Join(dir, "store.dat")))
	if err != nil {
		t.Fatal(err)
	}

	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS13,
	}

	engine := NewEngine(Config{
		Peers:     NewPeerList(),
		Store:     store,
		TLSConfig: tlsCfg,
	})

	if !engine.TLSEnabled() {
		t.Error("TLSEnabled() = false, want true when TLSConfig is set")
	}
}

// TestNoTLSConfigFallback verifies that without TLSConfig, TLSEnabled returns false.
func TestNoTLSConfigFallback(t *testing.T) {
	dir := t.TempDir()
	store, err := merkle.NewStore([]byte(filepath.Join(dir, "store.dat")))
	if err != nil {
		t.Fatal(err)
	}

	engine := NewEngine(Config{
		Peers: NewPeerList(),
		Store: store,
	})

	if engine.TLSEnabled() {
		t.Error("TLSEnabled() = true, want false when TLSConfig is nil")
	}
}

// TestEngineStartStop verifies start and stop lifecycle.
func TestEngineStartStop(t *testing.T) {
	dir := t.TempDir()
	store, err := merkle.NewStore([]byte(filepath.Join(dir, "store.dat")))
	if err != nil {
		t.Fatal(err)
	}

	engine := NewEngine(Config{
		Peers: NewPeerList(),
		Store: store,
	})
	engine.Start()
	engine.Stop()
	// No deadlock or panic means success.
}
