package hub

import (
	"context"
	"crypto/sha256"
	"testing"

	hubpb "github.com/asymmetric-effort/zombie/proto/hub"
)

// TestGossipCheckAvailability verifies the gRPC CheckAvailability handler.
func TestGossipCheckAvailability(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(3)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{
		HostID: []byte("host-1"),
	})

	content := []byte("binary")
	hash := sha256.Sum256(content)
	_ = s.Store([]byte("fn.bin"), []byte("myFunc"), content, hash)

	resp, err := g.CheckAvailability(context.Background(), &hubpb.AvailabilityRequest{
		RequestingHostId: []byte("host-2"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.GetBinaries()) != 1 {
		t.Fatalf("got %d binaries, want 1", len(resp.GetBinaries()))
	}
	bi := resp.GetBinaries()[0]
	if string(bi.GetLogicalName()) != "myFunc" {
		t.Errorf("logicalName = %q, want %q", bi.GetLogicalName(), "myFunc")
	}
}

// TestGossipTransferFull verifies the gRPC TransferFull handler.
func TestGossipTransferFull(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(3)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{
		HostID: []byte("host-1"),
	})

	content := []byte("full binary data")
	hash := sha256.Sum256(content)
	_ = s.Store([]byte("fn.bin"), []byte("myFunc"), content, hash)

	resp, err := g.TransferFull(context.Background(), &hubpb.FullBinaryRequest{
		FunctionId: []byte("myFunc"),
		TargetHash: hash[:],
	})
	if err != nil {
		t.Fatal(err)
	}

	decompressed, err := DecompressFull(resp.GetData())
	if err != nil {
		t.Fatal(err)
	}
	if string(decompressed) != string(content) {
		t.Errorf("content = %q, want %q", decompressed, content)
	}
}

// TestGossipTransferFullNotFound verifies error for missing binary.
func TestGossipTransferFullNotFound(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(3)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{
		HostID: []byte("host-1"),
	})

	var hash [32]byte
	_, err = g.TransferFull(context.Background(), &hubpb.FullBinaryRequest{
		FunctionId: []byte("missing"),
		TargetHash: hash[:],
	})
	if err == nil {
		t.Error("expected error for missing binary")
	}
}

// TestGossipTransferDiff verifies the gRPC TransferDiff handler.
func TestGossipTransferDiff(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(3)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{
		HostID: []byte("host-1"),
	})

	base := []byte("version 1 content")
	target := []byte("version 2 content")
	baseHash := sha256.Sum256(base)
	targetHash := sha256.Sum256(target)
	_ = s.Store([]byte("fn.bin"), []byte("myFunc"), base, baseHash)
	_ = s.Store([]byte("fn.bin"), []byte("myFunc"), target, targetHash)

	resp, err := g.TransferDiff(context.Background(), &hubpb.DiffTransferRequest{
		FunctionId: []byte("myFunc"),
		BaseHash:   baseHash[:],
		TargetHash: targetHash[:],
	})
	if err != nil {
		t.Fatal(err)
	}

	if resp.GetIsFull() {
		t.Error("expected diff, got full")
	}

	recovered, err := ApplyDiff(base, resp.GetData())
	if err != nil {
		t.Fatal(err)
	}
	// The recovered may be padded; check prefix since XOR pads to max length.
	if len(recovered) < len(target) {
		t.Fatalf("recovered too short: %d < %d", len(recovered), len(target))
	}
	if string(recovered[:len(target)]) != string(target) {
		t.Errorf("recovered = %q, want %q", recovered[:len(target)], target)
	}
}

// TestGossipTransferDiffNoBase verifies fallback to full when base is missing.
func TestGossipTransferDiffNoBase(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(3)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{
		HostID: []byte("host-1"),
	})

	target := []byte("target content")
	targetHash := sha256.Sum256(target)
	_ = s.Store([]byte("fn.bin"), []byte("myFunc"), target, targetHash)

	var missingHash [32]byte
	resp, err := g.TransferDiff(context.Background(), &hubpb.DiffTransferRequest{
		FunctionId: []byte("myFunc"),
		BaseHash:   missingHash[:],
		TargetHash: targetHash[:],
	})
	if err != nil {
		t.Fatal(err)
	}

	if !resp.GetIsFull() {
		t.Error("expected full binary when base is missing")
	}

	decompressed, err := DecompressFull(resp.GetData())
	if err != nil {
		t.Fatal(err)
	}
	if string(decompressed) != string(target) {
		t.Errorf("content = %q, want %q", decompressed, target)
	}
}

// TestGossipSetPeers verifies peer list management.
func TestGossipSetPeers(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(3)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{
		HostID: []byte("host-1"),
	})

	g.SetPeers([][]byte{[]byte("peer1:8080"), []byte("peer2:8080")})
	g.mu.RLock()
	defer g.mu.RUnlock()
	if len(g.peers) != 2 {
		t.Errorf("got %d peers, want 2", len(g.peers))
	}
}

// TestGossipStartStop verifies start and stop of the gossip loop.
func TestGossipStartStop(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(3)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{
		HostID: []byte("host-1"),
	})

	ctx, cancel := context.WithCancel(context.Background())
	g.Start(ctx)
	cancel()
	g.Stop()
	// Double stop should not panic.
	g.Stop()
}

// TestGossipCheckAvailabilityEmpty verifies empty response when no binaries stored.
func TestGossipCheckAvailabilityEmpty(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(3)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{
		HostID: []byte("host-1"),
	})

	resp, err := g.CheckAvailability(context.Background(), &hubpb.AvailabilityRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.GetBinaries()) != 0 {
		t.Errorf("got %d binaries, want 0", len(resp.GetBinaries()))
	}
}
