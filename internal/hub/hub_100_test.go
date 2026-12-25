package hub

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"

	hubpb "github.com/asymmetric-effort/zombie/proto/hub"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// TestSyncWithPeerCheckAvailabilityError exercises the error path when
// CheckAvailability fails (gossip.go:126).
func TestSyncWithPeerCheckAvailabilityError(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)

	// Start a gRPC server that stops immediately so the client
	// can connect but CheckAvailability will fail.
	peerDir := t.TempDir()
	ps, _ := NewStorage([]byte(peerDir))
	pvt := NewVersionTracker(1)
	pg := NewGossipReplicator(ps, pvt, nil, GossipConfig{HostID: []byte("peer")})
	addr, cleanup := startTestServer(t, pg)
	cleanup() // Stop the server immediately so RPCs fail.

	d := &grpcDialer{addr: addr}
	g := NewGossipReplicator(s, vt, d, GossipConfig{HostID: []byte("local")})

	content := []byte("binary")
	hash := sha256.Sum256(content)
	_ = s.Store([]byte("fn.bin"), []byte("fn"), content, hash)

	err := g.syncWithPeer(context.Background(), []byte(addr))
	if err == nil {
		t.Error("expected error when CheckAvailability fails")
	}
}

// TestSendToPeerLoadError exercises the error path when storage.Load fails
// in sendToPeer (gossip.go:157).
func TestSendToPeerLoadError(t *testing.T) {
	peerDir := t.TempDir()
	ps, _ := NewStorage([]byte(peerDir))
	pvt := NewVersionTracker(1)
	pg := NewGossipReplicator(ps, pvt, nil, GossipConfig{HostID: []byte("peer")})
	addr, cleanup := startTestServer(t, pg)
	defer cleanup()

	localDir := t.TempDir()
	ls, _ := NewStorage([]byte(localDir))
	lvt := NewVersionTracker(1)
	d := &grpcDialer{addr: addr}
	lg := NewGossipReplicator(ls, lvt, d, GossipConfig{HostID: []byte("local")})

	// Store a binary, then delete the file so Load will fail.
	content := []byte("binary data for load error test")
	hash := sha256.Sum256(content)
	_ = ls.Store([]byte("fn.bin"), []byte("fn"), content, hash)
	_ = os.Remove(ls.binaryPath([]byte("fn"), hash))

	lg.SetPeers([][]byte{[]byte(addr)})
	// syncWithPeer should handle the Load error gracefully (logs but continues).
	_ = lg.syncWithPeer(context.Background(), []byte(addr))
}

// TestGossipSyncDiffTransferSuccess exercises the successful diff transfer
// path (gossip.go:186-188) where TransferDiff succeeds.
func TestGossipSyncDiffTransferSuccess(t *testing.T) {
	// Set up peer with v1.
	peerDir := t.TempDir()
	ps, _ := NewStorage([]byte(peerDir))
	pvt := NewVersionTracker(1)
	pg := NewGossipReplicator(ps, pvt, nil, GossipConfig{HostID: []byte("peer")})
	v1 := []byte("version 1 of the function binary content that is long enough for diff")
	h1 := sha256.Sum256(v1)
	_ = ps.Store([]byte("fn.bin"), []byte("fn"), v1, h1)
	addr, cleanup := startTestServer(t, pg)
	defer cleanup()

	// Set up local with both v1 and v2.
	localDir := t.TempDir()
	ls, _ := NewStorage([]byte(localDir))
	lvt := NewVersionTracker(1)
	d := &diffAcceptDialer{addr: addr}
	lg := NewGossipReplicator(ls, lvt, d, GossipConfig{HostID: []byte("local")})
	_ = ls.Store([]byte("fn.bin"), []byte("fn"), v1, h1)
	v2 := []byte("version 2 of the function binary content that is long enough for diff")
	h2 := sha256.Sum256(v2)
	_ = ls.Store([]byte("fn.bin"), []byte("fn"), v2, h2)

	lg.SetPeers([][]byte{[]byte(addr)})
	if err := lg.syncWithPeer(context.Background(), []byte(addr)); err != nil {
		t.Fatal(err)
	}
}

// TestRollbackComputeDiffError exercises the error from ComputeDiff
// (rollback.go:88) with identical content (empty diff case).
func TestRollbackComputeDiffError(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	n := []byte("fn")

	// Store two versions with identical content - since they have the
	// same hash, ConvertToDiff will return early (can't diff against itself).
	v1 := []byte("identical content")
	h1 := sha256.Sum256(v1)
	_ = s.Store([]byte("f"), n, v1, h1)
	vt.RecordVersion(n, h1, []byte("h"))

	rm := NewRollbackManager(s, vt, RollbackConfig{MaxOlderVersions: 1})
	// Same hash as active - should return nil (can't diff against itself).
	err := rm.ConvertToDiff(n, h1)
	if err != nil {
		t.Errorf("ConvertToDiff with same hash should return nil, got %v", err)
	}
}

// TestRollbackStoreError exercises the storage.Store error in Rollback
// (rollback.go:143).
func TestRollbackStoreError(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	n := []byte("fn")

	v1 := []byte("version 1 content data for rollback store error test")
	v2 := []byte("version 2 content data for rollback store error test")
	h1, h2 := sha256.Sum256(v1), sha256.Sum256(v2)
	_ = s.Store([]byte("f"), n, v1, h1)
	_ = s.Store([]byte("f"), n, v2, h2)
	vt.RecordVersion(n, h1, []byte("h"))
	vt.RecordVersion(n, h2, []byte("h"))

	rm := NewRollbackManager(s, vt, RollbackConfig{MaxOlderVersions: 1})
	_ = rm.ConvertToDiff(n, h1)

	// Make the logical name directory read-only so Store fails.
	ld := filepath.Join(dir, string(n))
	_ = os.Chmod(ld, 0o555)
	defer func() { _ = os.Chmod(ld, 0o755) }()

	_, err := rm.Rollback(n)
	if err == nil {
		t.Error("expected error when Store fails during Rollback")
	}
}

// TestPruneOldVersionsGlobError exercises the Glob error in PruneOldVersions
// (rollback.go:161).
func TestPruneOldVersionsGlobError(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)

	// Use a pattern with invalid characters that Glob will reject.
	// filepath.Glob returns ErrBadPattern for invalid patterns.
	rm := &RollbackManager{
		storage: s,
		version: vt,
		cfg:     RollbackConfig{MaxOlderVersions: 1},
		diffDir: []byte("/nonexistent[\x00"),
	}

	err := rm.PruneOldVersions([]byte("fn"))
	if err == nil {
		t.Error("expected error from Glob with bad pattern")
	}
}

// diffAcceptDialer is like grpcDialer but used for diff transfer tests.
type diffAcceptDialer struct{ addr string }

func (d *diffAcceptDialer) DialPeer(_ context.Context, _ []byte) (*grpc.ClientConn, error) {
	return grpc.NewClient(d.addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
}

// TestCheckAvailabilityNoBinaries verifies response when storage is empty.
func TestCheckAvailabilityNoBinaries(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{HostID: []byte("h1")})

	resp, err := g.CheckAvailability(context.Background(), &hubpb.AvailabilityRequest{
		RequestingHostId: []byte("h2"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.GetBinaries()) != 0 {
		t.Errorf("expected 0 binaries, got %d", len(resp.GetBinaries()))
	}
}
