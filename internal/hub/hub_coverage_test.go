package hub

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	hubpb "github.com/asymmetric-effort/zombie/proto/hub"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type mockDialer struct {
	dialErr error
}

func (m *mockDialer) DialPeer(_ context.Context, _ []byte) (*grpc.ClientConn, error) {
	return nil, m.dialErr
}

type grpcDialer struct{ addr string }

func (d *grpcDialer) DialPeer(_ context.Context, _ []byte) (*grpc.ClientConn, error) {
	return grpc.NewClient(d.addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
}

func startTestServer(t *testing.T, g *GossipReplicator) (string, func()) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	hubpb.RegisterHubServer(srv, g)
	go func() { _ = srv.Serve(lis) }()
	return lis.Addr().String(), func() { srv.Stop() }
}

func TestGossipRoundNoPeers(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{HostID: []byte("h1")})
	g.gossipRound(context.Background())
}

func TestGossipDialerNil(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{HostID: []byte("h1")})
	if err := g.syncWithPeer(context.Background(), []byte("p")); err != nil {
		t.Error(err)
	}
}

func TestGossipDialFails(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	d := &mockDialer{dialErr: errors.New("refused")}
	g := NewGossipReplicator(s, vt, d, GossipConfig{HostID: []byte("h1")})
	if err := g.syncWithPeer(context.Background(), []byte("p")); err == nil {
		t.Error("expected error")
	}
}

func TestGossipRoundDialFail(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	d := &mockDialer{dialErr: errors.New("refused")}
	g := NewGossipReplicator(s, vt, d, GossipConfig{HostID: []byte("h1")})
	g.SetPeers([][]byte{[]byte("p1")})
	g.gossipRound(context.Background())
}

func TestGossipDefaultInterval(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{HostID: []byte("h1")})
	if g.cfg.Interval != 10*time.Second {
		t.Errorf("got %v", g.cfg.Interval)
	}
}

func TestGossipLoopStops(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{HostID: []byte("h1"), Interval: time.Millisecond})
	g.Start(context.Background())
	time.Sleep(5 * time.Millisecond)
	g.Stop()
}

func TestGossipLoopCtxCancel(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{HostID: []byte("h1"), Interval: time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	g.Start(ctx)
	time.Sleep(5 * time.Millisecond)
	cancel()
	time.Sleep(5 * time.Millisecond)
}

func TestGossipTransferDiffTargetMissing(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{HostID: []byte("h1")})
	var h [32]byte
	_, err := g.TransferDiff(context.Background(), &hubpb.DiffTransferRequest{FunctionId: []byte("x"), BaseHash: h[:], TargetHash: h[:]})
	if err == nil {
		t.Error("expected error")
	}
}

func TestGossipSyncFull(t *testing.T) {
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
	content := []byte("binary data")
	hash := sha256.Sum256(content)
	_ = ls.Store([]byte("fn.bin"), []byte("fn"), content, hash)
	lg.SetPeers([][]byte{[]byte(addr)})
	if err := lg.syncWithPeer(context.Background(), []byte(addr)); err != nil {
		t.Fatal(err)
	}
}

func TestGossipSyncDiff(t *testing.T) {
	peerDir := t.TempDir()
	ps, _ := NewStorage([]byte(peerDir))
	pvt := NewVersionTracker(1)
	pg := NewGossipReplicator(ps, pvt, nil, GossipConfig{HostID: []byte("peer")})
	v1 := []byte("version 1 of the function binary")
	h1 := sha256.Sum256(v1)
	_ = ps.Store([]byte("fn.bin"), []byte("fn"), v1, h1)
	addr, cleanup := startTestServer(t, pg)
	defer cleanup()
	localDir := t.TempDir()
	ls, _ := NewStorage([]byte(localDir))
	lvt := NewVersionTracker(1)
	d := &grpcDialer{addr: addr}
	lg := NewGossipReplicator(ls, lvt, d, GossipConfig{HostID: []byte("local")})
	_ = ls.Store([]byte("fn.bin"), []byte("fn"), v1, h1)
	v2 := []byte("version 2 of the function binary")
	h2 := sha256.Sum256(v2)
	_ = ls.Store([]byte("fn.bin"), []byte("fn"), v2, h2)
	lg.SetPeers([][]byte{[]byte(addr)})
	if err := lg.syncWithPeer(context.Background(), []byte(addr)); err != nil {
		t.Fatal(err)
	}
}

func TestGossipRoundCycle(t *testing.T) {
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
	content := []byte("test binary")
	hash := sha256.Sum256(content)
	_ = ls.Store([]byte("fn.bin"), []byte("fn"), content, hash)
	lg.SetPeers([][]byte{[]byte(addr)})
	lg.gossipRound(context.Background())
}

func TestGossipFallback(t *testing.T) {
	peerDir := t.TempDir()
	ps, _ := NewStorage([]byte(peerDir))
	pvt := NewVersionTracker(1)
	pg := NewGossipReplicator(ps, pvt, nil, GossipConfig{HostID: []byte("peer")})
	v1 := []byte("version 1")
	h1 := sha256.Sum256(v1)
	_ = ps.Store([]byte("fn.bin"), []byte("fn"), v1, h1)
	addr, cleanup := startTestServer(t, pg)
	defer cleanup()
	localDir := t.TempDir()
	ls, _ := NewStorage([]byte(localDir))
	lvt := NewVersionTracker(1)
	d := &grpcDialer{addr: addr}
	lg := NewGossipReplicator(ls, lvt, d, GossipConfig{HostID: []byte("local")})
	v2 := []byte("version 2")
	h2 := sha256.Sum256(v2)
	_ = ls.Store([]byte("fn.bin"), []byte("fn"), v2, h2)
	lg.SetPeers([][]byte{[]byte(addr)})
	if err := lg.syncWithPeer(context.Background(), []byte(addr)); err != nil {
		t.Fatal(err)
	}
}

func TestGossipNoPrior(t *testing.T) {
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
	content := []byte("brand new function")
	hash := sha256.Sum256(content)
	_ = ls.Store([]byte("fn.bin"), []byte("newFn"), content, hash)
	lg.SetPeers([][]byte{[]byte(addr)})
	if err := lg.syncWithPeer(context.Background(), []byte(addr)); err != nil {
		t.Fatal(err)
	}
}

func TestStorageScanDot(t *testing.T) {
	dir := t.TempDir()
	ld := filepath.Join(dir, "fn")
	_ = os.MkdirAll(ld, 0o700)
	_ = os.WriteFile(filepath.Join(ld, ".hidden"), []byte("s"), 0o600)
	s, _ := NewStorage([]byte(dir))
	if len(s.AllBinaries()) != 0 {
		t.Error("expected 0")
	}
}

func TestStorageScanSub(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "fn", "sub"), 0o700)
	s, _ := NewStorage([]byte(dir))
	if len(s.AllBinaries()) != 0 {
		t.Error("expected 0")
	}
}

func TestStorageScanBadHash(t *testing.T) {
	dir := t.TempDir()
	ld := filepath.Join(dir, "fn")
	_ = os.MkdirAll(ld, 0o700)
	_ = os.WriteFile(filepath.Join(ld, "nothash"), []byte("d"), 0o600)
	s, _ := NewStorage([]byte(dir))
	if len(s.AllBinaries()) != 0 {
		t.Error("expected 0")
	}
}

func TestStorageNoMeta(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	content := []byte("bin")
	hash := sha256.Sum256(content)
	_ = s.Store([]byte("fn.bin"), []byte("fn"), content, hash)
	_ = os.Remove(s.binaryPath([]byte("fn"), hash) + ".meta")
	s2, _ := NewStorage([]byte(dir))
	v := s2.Versions([]byte("fn"))
	if len(v) != 1 || len(v[0].FileName) != 0 {
		t.Error("expected empty FileName")
	}
}

func TestStorageSkipsMeta(t *testing.T) {
	dir := t.TempDir()
	ld := filepath.Join(dir, "fn")
	_ = os.MkdirAll(ld, 0o700)
	_ = os.WriteFile(filepath.Join(ld, "test.meta"), []byte("o"), 0o600)
	s, _ := NewStorage([]byte(dir))
	if len(s.AllBinaries()) != 0 {
		t.Error("expected 0")
	}
}

func TestNewStorageBad(t *testing.T) {
	if _, err := NewStorage([]byte("/dev/null/impossible")); err == nil {
		t.Error("expected error")
	}
}

func TestStorageScanBadRoot(t *testing.T) {
	dir := t.TempDir()
	s := &Storage{dir: []byte(filepath.Join(dir, "gone")), index: make(map[string][]BinaryMeta)}
	if err := s.scan(); err == nil {
		t.Error("expected error")
	}
}

func TestNewStorageScanFails(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "hub")
	_ = os.MkdirAll(sub, 0o700)
	_ = os.Chmod(sub, 0o000)
	defer func() { _ = os.Chmod(sub, 0o755) }()
	if _, err := NewStorage([]byte(sub)); err == nil {
		t.Error("expected error")
	}
}

func TestStoreWriteFail(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	content := []byte("t")
	hash := sha256.Sum256(content)
	ld := filepath.Join(dir, "fn")
	_ = os.MkdirAll(ld, 0o700)
	_ = os.Chmod(ld, 0o555)
	defer func() { _ = os.Chmod(ld, 0o755) }()
	if err := s.Store([]byte("fn.bin"), []byte("fn"), content, hash); err == nil {
		t.Error("expected error")
	}
}

func TestStoreMkdirFail(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	_ = os.WriteFile(filepath.Join(dir, "blocked"), []byte("x"), 0o600)
	content := []byte("t")
	hash := sha256.Sum256(content)
	if err := s.Store([]byte("fn.bin"), []byte("blocked"), content, hash); err == nil {
		t.Error("expected error")
	}
}

func TestStoreMetaBlocked(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	content := []byte("content for meta block test")
	hash := sha256.Sum256(content)
	name := []byte("metablock")
	ld := filepath.Join(dir, string(name))
	_ = os.MkdirAll(ld, 0o700)
	bp := s.binaryPath(name, hash)
	mp := bp + ".meta"
	_ = os.MkdirAll(mp, 0o700)
	err := s.Store([]byte("fn.bin"), name, content, hash)
	if err == nil {
		t.Error("expected error when meta path is a directory")
	}
}

func TestLoadOtherErr(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	content := []byte("bin")
	hash := sha256.Sum256(content)
	_ = s.Store([]byte("fn.bin"), []byte("fn"), content, hash)
	path := s.binaryPath([]byte("fn"), hash)
	_ = os.Remove(path)
	_ = os.MkdirAll(path, 0o700)
	defer func() { _ = os.RemoveAll(path) }()
	_, err := s.Load([]byte("fn"), hash)
	if err == nil || err == ErrNotFound {
		t.Error("expected non-ErrNotFound")
	}
}

func TestRemoveOSErr(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	content := []byte("bin")
	hash := sha256.Sum256(content)
	_ = s.Store([]byte("fn.bin"), []byte("fn"), content, hash)
	ld := filepath.Join(dir, "fn")
	_ = os.Chmod(ld, 0o555)
	defer func() { _ = os.Chmod(ld, 0o755) }()
	if err := s.Remove([]byte("fn"), hash); err == nil {
		t.Error("expected error")
	}
}

func TestHashHexUpper(t *testing.T) {
	h := sha256.Sum256([]byte("t"))
	hex := hashHex(h)
	upper := make([]byte, len(hex))
	for i, c := range []byte(hex) {
		if c >= 'a' && c <= 'f' {
			upper[i] = c - 32
		} else {
			upper[i] = c
		}
	}
	if p, ok := parseHashHex(string(upper)); !ok || p != h {
		t.Error("fail")
	}
}

func TestHexValAll(t *testing.T) {
	for _, tt := range []struct {
		in   byte
		want byte
		ok   bool
	}{
		{'0', 0, true}, {'9', 9, true}, {'a', 10, true}, {'f', 15, true},
		{'A', 10, true}, {'F', 15, true}, {'g', 0, false}, {' ', 0, false},
	} {
		got, ok := hexVal(tt.in)
		if ok != tt.ok || (ok && got != tt.want) {
			t.Errorf("hexVal(%q): (%d,%v) want (%d,%v)", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestParseHashBadSecond(t *testing.T) {
	s := "0g" + "0000000000000000000000000000000000000000000000000000000000000000"[:62]
	if _, ok := parseHashHex(s); ok {
		t.Error("expected false")
	}
}

func TestRollbackActiveLoadFail(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	n := []byte("fn")
	v1, v2 := []byte("v1"), []byte("v2")
	h1, h2 := sha256.Sum256(v1), sha256.Sum256(v2)
	_ = s.Store([]byte("f"), n, v1, h1)
	_ = s.Store([]byte("f"), n, v2, h2)
	vt.RecordVersion(n, h1, []byte("h"))
	vt.RecordVersion(n, h2, []byte("h"))
	rm := NewRollbackManager(s, vt, RollbackConfig{MaxOlderVersions: 1})
	_ = os.Remove(s.binaryPath(n, h2))
	if err := rm.ConvertToDiff(n, h1); err == nil {
		t.Error("expected error")
	}
}

func TestRollbackOldLoadFail(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	n := []byte("fn")
	v1, v2 := []byte("v1"), []byte("v2")
	h1, h2 := sha256.Sum256(v1), sha256.Sum256(v2)
	_ = s.Store([]byte("f"), n, v1, h1)
	_ = s.Store([]byte("f"), n, v2, h2)
	vt.RecordVersion(n, h1, []byte("h"))
	vt.RecordVersion(n, h2, []byte("h"))
	rm := NewRollbackManager(s, vt, RollbackConfig{MaxOlderVersions: 1})
	_ = os.Remove(s.binaryPath(n, h1))
	if err := rm.ConvertToDiff(n, h1); err == nil {
		t.Error("expected error")
	}
}

func TestRollbackCorrupt(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	n := []byte("fn")
	v1, v2 := []byte("v1"), []byte("v2")
	h1, h2 := sha256.Sum256(v1), sha256.Sum256(v2)
	_ = s.Store([]byte("f"), n, v1, h1)
	_ = s.Store([]byte("f"), n, v2, h2)
	vt.RecordVersion(n, h1, []byte("h"))
	vt.RecordVersion(n, h2, []byte("h"))
	rm := NewRollbackManager(s, vt, RollbackConfig{MaxOlderVersions: 1})
	_ = rm.ConvertToDiff(n, h1)
	_ = os.WriteFile(rm.diffPath(n, h2, h1), []byte("bad"), 0o600)
	if _, err := rm.Rollback(n); err == nil {
		t.Error("expected error")
	}
}

func TestRollbackActiveMissing(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	n := []byte("fn")
	v1, v2 := []byte("v1"), []byte("v2")
	h1, h2 := sha256.Sum256(v1), sha256.Sum256(v2)
	_ = s.Store([]byte("f"), n, v1, h1)
	_ = s.Store([]byte("f"), n, v2, h2)
	vt.RecordVersion(n, h1, []byte("h"))
	vt.RecordVersion(n, h2, []byte("h"))
	rm := NewRollbackManager(s, vt, RollbackConfig{MaxOlderVersions: 1})
	_ = rm.ConvertToDiff(n, h1)
	_ = os.Remove(s.binaryPath(n, h2))
	if _, err := rm.Rollback(n); err == nil {
		t.Error("expected error")
	}
}

func TestRollbackDiffReadErr(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	n := []byte("fn")
	v1 := []byte("version 1 binary content data")
	v2 := []byte("version 2 binary content data")
	h1, h2 := sha256.Sum256(v1), sha256.Sum256(v2)
	_ = s.Store([]byte("f"), n, v1, h1)
	_ = s.Store([]byte("f"), n, v2, h2)
	vt.RecordVersion(n, h1, []byte("h"))
	vt.RecordVersion(n, h2, []byte("h"))
	rm := NewRollbackManager(s, vt, RollbackConfig{MaxOlderVersions: 1})
	_ = rm.ConvertToDiff(n, h1)
	dp := rm.diffPath(n, h2, h1)
	_ = os.Chmod(dp, 0o000)
	defer func() { _ = os.Chmod(dp, 0o644) }()
	if _, err := rm.Rollback(n); err == nil {
		t.Error("expected error")
	}
}

func TestRollbackDiffWriteErr(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	n := []byte("fn")
	v1 := []byte("version 1 content data")
	v2 := []byte("version 2 content data")
	h1, h2 := sha256.Sum256(v1), sha256.Sum256(v2)
	_ = s.Store([]byte("f"), n, v1, h1)
	_ = s.Store([]byte("f"), n, v2, h2)
	vt.RecordVersion(n, h1, []byte("h"))
	vt.RecordVersion(n, h2, []byte("h"))
	rm := NewRollbackManager(s, vt, RollbackConfig{MaxOlderVersions: 1})
	dd := filepath.Join(dir, ".diffs")
	_ = os.MkdirAll(dd, 0o700)
	_ = os.Chmod(dd, 0o555)
	defer func() { _ = os.Chmod(dd, 0o755) }()
	if err := rm.ConvertToDiff(n, h1); err == nil {
		t.Error("expected error")
	}
}

func TestPruneNone(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	rm := NewRollbackManager(s, vt, RollbackConfig{MaxOlderVersions: 10})
	if err := rm.PruneOldVersions([]byte("fn")); err != nil {
		t.Error(err)
	}
}

func TestPruneExcess(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	n := []byte("fn")
	var vs [4][]byte
	var hs [4][32]byte
	for i := 0; i < 4; i++ {
		vs[i] = make([]byte, 10)
		for j := range vs[i] {
			vs[i][j] = byte(i*10 + j)
		}
		hs[i] = sha256.Sum256(vs[i])
		_ = s.Store([]byte("f"), n, vs[i], hs[i])
		vt.RecordVersion(n, hs[i], []byte("h"))
	}
	rm := NewRollbackManager(s, vt, RollbackConfig{MaxOlderVersions: 1})
	for i := 0; i < 3; i++ {
		if i > 0 {
			_ = s.Store([]byte("f"), n, vs[i], hs[i])
		}
		_ = rm.ConvertToDiff(n, hs[i])
	}
	if err := rm.PruneOldVersions(n); err != nil {
		t.Fatal(err)
	}
}

func TestVTSetQuorumMin(t *testing.T) {
	vt := NewVersionTracker(5)
	vt.SetQuorum(0)
	if vt.Quorum() != 1 {
		t.Error("expected 1")
	}
}

func TestVTVersionsEmpty(t *testing.T) {
	vt := NewVersionTracker(1)
	if len(vt.VersionsFor([]byte("x"))) != 0 {
		t.Error("expected 0")
	}
}

func TestApplyDiffBad(t *testing.T) {
	if _, err := ApplyDiff([]byte("b"), []byte("bad")); err == nil {
		t.Error("expected error")
	}
}

func TestZlibLarge(t *testing.T) {
	data := make([]byte, 100000)
	for i := range data {
		data[i] = byte(i % 256)
	}
	c, _ := zlibCompress(data)
	d, _ := zlibDecompress(c)
	if !bytes.Equal(d, data) {
		t.Error("mismatch")
	}
}

func TestZlibEmpty(t *testing.T) {
	c, _ := zlibCompress([]byte{})
	d, _ := zlibDecompress(c)
	if len(d) != 0 {
		t.Error("expected empty")
	}
}

func TestTransferFullDel(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{HostID: []byte("h1")})
	content := []byte("bin")
	hash := sha256.Sum256(content)
	_ = s.Store([]byte("f"), []byte("fn"), content, hash)
	_ = os.Remove(s.binaryPath([]byte("fn"), hash))
	if _, err := g.TransferFull(context.Background(), &hubpb.FullBinaryRequest{FunctionId: []byte("fn"), TargetHash: hash[:]}); err == nil {
		t.Error("expected error")
	}
}

func TestTransferDiffDel(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{HostID: []byte("h1")})
	base, target := []byte("base"), []byte("target data")
	bh, th := sha256.Sum256(base), sha256.Sum256(target)
	_ = s.Store([]byte("f"), []byte("fn"), base, bh)
	_ = s.Store([]byte("f"), []byte("fn"), target, th)
	_ = os.Remove(s.binaryPath([]byte("fn"), th))
	if _, err := g.TransferDiff(context.Background(), &hubpb.DiffTransferRequest{FunctionId: []byte("fn"), BaseHash: bh[:], TargetHash: th[:]}); err == nil {
		t.Error("expected error")
	}
}

func TestTransferFullHash(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	g := NewGossipReplicator(s, vt, nil, GossipConfig{HostID: []byte("h1")})
	content := []byte("check")
	hash := sha256.Sum256(content)
	_ = s.Store([]byte("f"), []byte("fn"), content, hash)
	resp, _ := g.TransferFull(context.Background(), &hubpb.FullBinaryRequest{FunctionId: []byte("fn"), TargetHash: hash[:]})
	var rh [32]byte
	copy(rh[:], resp.GetHash())
	if rh != hash {
		t.Error("hash mismatch")
	}
}

func TestScanReadDirErr(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	content := []byte("t")
	hash := sha256.Sum256(content)
	_ = s.Store([]byte("f"), []byte("fn"), content, hash)
	ld := filepath.Join(dir, "fn")
	_ = os.Chmod(ld, 0o000)
	defer func() { _ = os.Chmod(ld, 0o700) }()
	s2 := &Storage{dir: []byte(dir), index: make(map[string][]BinaryMeta)}
	_ = s2.scan()
}

func TestScanNonHex64(t *testing.T) {
	dir := t.TempDir()
	ld := filepath.Join(dir, "fn")
	_ = os.MkdirAll(ld, 0o700)
	n := "zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"
	_ = os.WriteFile(filepath.Join(ld, n), []byte("d"), 0o600)
	s, _ := NewStorage([]byte(dir))
	if len(s.AllBinaries()) != 0 {
		t.Error("expected 0")
	}
}

func TestScanNonDir(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "regular"), []byte("d"), 0o600)
	s, _ := NewStorage([]byte(dir))
	if len(s.AllBinaries()) != 0 {
		t.Error("expected 0")
	}
}

func TestStorageVersionsEmpty(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	if len(s.Versions([]byte("x"))) != 0 {
		t.Error("expected 0")
	}
}

func TestRollbackDiffDirBlock(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStorage([]byte(dir))
	vt := NewVersionTracker(1)
	n := []byte("fn")
	v1 := []byte("v1 content data longer")
	v2 := []byte("v2 content data longer")
	h1, h2 := sha256.Sum256(v1), sha256.Sum256(v2)
	_ = s.Store([]byte("f"), n, v1, h1)
	_ = s.Store([]byte("f"), n, v2, h2)
	vt.RecordVersion(n, h1, []byte("h"))
	vt.RecordVersion(n, h2, []byte("h"))
	dd := filepath.Join(dir, ".diffs")
	_ = os.RemoveAll(dd)
	_ = os.WriteFile(dd, []byte("blocker"), 0o600)
	defer func() { _ = os.Remove(dd) }()
	rm := &RollbackManager{storage: s, version: vt, cfg: RollbackConfig{MaxOlderVersions: 1}, diffDir: []byte(dd)}
	if err := rm.ConvertToDiff(n, h1); err == nil {
		t.Error("expected error when diff dir blocked")
	}
}
