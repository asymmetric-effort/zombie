package hub

import (
	"context"
	"crypto/sha256"
	"log"
	"sync"
	"time"

	hubpb "github.com/asymmetric-effort/zombie/proto/hub"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GossipConfig controls the gossip replication loop.
type GossipConfig struct {
	// Interval between gossip rounds.
	Interval time.Duration
	// HostID is this host's identifier.
	HostID []byte
}

// PeerDialer creates gRPC client connections to peer hosts.
type PeerDialer interface {
	// DialPeer returns a gRPC connection to the given peer address.
	DialPeer(ctx context.Context, addr []byte) (*grpc.ClientConn, error)
}

// GossipReplicator replicates binaries to all hosts by gossip using
// the proto/hub gRPC service. When the receiver has a prior version,
// the sender computes a compressed diff; otherwise the full binary is
// sent.
type GossipReplicator struct {
	hubpb.UnimplementedHubServer
	storage  *Storage
	version  *VersionTracker
	dialer   PeerDialer
	cfg      GossipConfig
	peers    [][]byte
	mu       sync.RWMutex
	stopOnce sync.Once
	stop     chan struct{}
}

// NewGossipReplicator creates a replicator backed by the given storage.
func NewGossipReplicator(storage *Storage, vt *VersionTracker, dialer PeerDialer, cfg GossipConfig) *GossipReplicator {
	if cfg.Interval <= 0 {
		cfg.Interval = 10 * time.Second
	}
	return &GossipReplicator{
		storage: storage,
		version: vt,
		dialer:  dialer,
		cfg:     cfg,
		stop:    make(chan struct{}),
	}
}

// SetPeers updates the list of peer addresses for gossip.
func (g *GossipReplicator) SetPeers(peers [][]byte) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.peers = make([][]byte, len(peers))
	for i, p := range peers {
		g.peers[i] = append([]byte(nil), p...)
	}
}

// Start begins the background gossip loop.
func (g *GossipReplicator) Start(ctx context.Context) {
	go g.loop(ctx)
}

// Stop signals the gossip loop to exit.
func (g *GossipReplicator) Stop() {
	g.stopOnce.Do(func() { close(g.stop) })
}

func (g *GossipReplicator) loop(ctx context.Context) {
	ticker := time.NewTicker(g.cfg.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-g.stop:
			return
		case <-ctx.Done():
			return
		case <-ticker.C:
			g.gossipRound(ctx)
		}
	}
}

func (g *GossipReplicator) gossipRound(ctx context.Context) {
	g.mu.RLock()
	peers := make([][]byte, len(g.peers))
	copy(peers, g.peers)
	g.mu.RUnlock()

	for _, peer := range peers {
		if err := g.syncWithPeer(ctx, peer); err != nil {
			log.Printf("hub: gossip to %s failed: %v", peer, err)
		}
	}
}

func (g *GossipReplicator) syncWithPeer(ctx context.Context, addr []byte) error {
	if g.dialer == nil {
		return nil
	}

	conn, err := g.dialer.DialPeer(ctx, addr)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()

	client := hubpb.NewHubClient(conn)

	// Ask peer what it has.
	resp, err := client.CheckAvailability(ctx, &hubpb.AvailabilityRequest{
		RequestingHostId: g.cfg.HostID,
	})
	if err != nil {
		return err
	}

	// Build set of what the peer has by logical name + hash.
	type key struct {
		logicalName string
		hash        [32]byte
	}
	peerHas := make(map[key]bool)
	for _, bi := range resp.GetBinaries() {
		var h [32]byte
		copy(h[:], bi.GetHash())
		peerHas[key{string(bi.GetLogicalName()), h}] = true
	}

	// Send binaries the peer doesn't have.
	for _, meta := range g.storage.AllBinaries() {
		k := key{string(meta.LogicalName), meta.Hash}
		if peerHas[k] {
			continue
		}
		if err := g.sendToPeer(ctx, client, meta, resp.GetBinaries()); err != nil {
			log.Printf("hub: failed sending %s to peer %s: %v", meta.LogicalName, addr, err)
		}
	}
	return nil
}

func (g *GossipReplicator) sendToPeer(ctx context.Context, client hubpb.HubClient, meta BinaryMeta, peerBinaries []*hubpb.BinaryInfo) error {
	content, err := g.storage.Load(meta.LogicalName, meta.Hash)
	if err != nil {
		return err
	}

	// Check if peer has a different version of same logical name (for diff).
	var baseHash [32]byte
	var peerHasBase bool
	for _, bi := range peerBinaries {
		if string(bi.GetLogicalName()) == string(meta.LogicalName) {
			copy(baseHash[:], bi.GetHash())
			if baseHash != meta.Hash {
				peerHasBase = true
			}
			break
		}
	}

	if peerHasBase {
		// Load our copy of the base version for diff computation.
		baseContent, err := g.storage.Load(meta.LogicalName, baseHash)
		if err == nil {
			diff, err := ComputeDiff(baseContent, content)
			if err == nil {
				_, err = client.TransferDiff(ctx, &hubpb.DiffTransferRequest{
					FunctionId: meta.LogicalName,
					BaseHash:   baseHash[:],
					TargetHash: meta.Hash[:],
					Data:       diff,
				})
				// If diff transfer fails or is unimplemented, fall through to full.
				if err == nil {
					return nil
				}
			}
		}
	}

	// Fall back to full binary transfer.
	compressed, _ := CompressFull(content)
	_, err = client.TransferFull(ctx, &hubpb.FullBinaryRequest{
		FunctionId: meta.LogicalName,
		TargetHash: compressed,
	})
	return err
}

// CheckAvailability implements the Hub gRPC service. It returns the
// binaries available on this host.
func (g *GossipReplicator) CheckAvailability(_ context.Context, req *hubpb.AvailabilityRequest) (*hubpb.AvailabilityResponse, error) {
	_ = req // accept any request
	all := g.storage.AllBinaries()
	resp := &hubpb.AvailabilityResponse{
		Binaries: make([]*hubpb.BinaryInfo, len(all)),
	}
	for i, m := range all {
		h := m.Hash
		resp.Binaries[i] = &hubpb.BinaryInfo{
			LogicalName: append([]byte(nil), m.LogicalName...),
			FileName:    append([]byte(nil), m.FileName...),
			Hash:        h[:],
		}
	}
	return resp, nil
}

// TransferDiff implements the Hub gRPC service. When the request carries
// diff data, the receiver applies it to reconstruct the target binary and
// stores it. When no data is included, it computes and returns the diff
// between base and target versions from local storage.
func (g *GossipReplicator) TransferDiff(_ context.Context, req *hubpb.DiffTransferRequest) (*hubpb.DiffTransferResponse, error) {
	logicalName := req.GetFunctionId()
	var baseHash, targetHash [32]byte
	copy(baseHash[:], req.GetBaseHash())
	copy(targetHash[:], req.GetTargetHash())

	// If the sender included diff data, apply it to reconstruct the target.
	if len(req.GetData()) > 0 {
		baseContent, err := g.storage.Load(logicalName, baseHash)
		if err != nil {
			return nil, status.Errorf(codes.NotFound, "base binary not found for diff apply")
		}

		targetContent, err := ApplyDiff(baseContent, req.GetData())
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "failed to apply diff: %v", err)
		}

		actual := sha256.Sum256(targetContent)
		if actual != targetHash {
			return nil, status.Errorf(codes.DataLoss, "diff apply produced wrong hash")
		}

		if err := g.storage.Store(logicalName, logicalName, targetContent, targetHash); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to store binary: %v", err)
		}

		th := targetHash
		return &hubpb.DiffTransferResponse{
			FunctionId: logicalName,
			TargetHash: th[:],
		}, nil
	}

	// Legacy path: compute and return a diff from local storage.
	targetContent, err := g.storage.Load(logicalName, targetHash)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "target binary not found")
	}

	baseContent, err := g.storage.Load(logicalName, baseHash)
	if err != nil {
		compressed, _ := CompressFull(targetContent)
		th := targetHash
		return &hubpb.DiffTransferResponse{
			FunctionId: logicalName,
			Data:       compressed,
			IsFull:     true,
			TargetHash: th[:],
		}, nil
	}

	diff, _ := ComputeDiff(baseContent, targetContent)
	th := targetHash
	return &hubpb.DiffTransferResponse{
		FunctionId: logicalName,
		Data:       diff,
		IsFull:     false,
		TargetHash: th[:],
	}, nil
}

// TransferFull implements the Hub gRPC service. It returns the full
// compressed binary for a function.
func (g *GossipReplicator) TransferFull(_ context.Context, req *hubpb.FullBinaryRequest) (*hubpb.FullBinaryResponse, error) {
	logicalName := req.GetFunctionId()
	var targetHash [32]byte
	copy(targetHash[:], req.GetTargetHash())

	content, err := g.storage.Load(logicalName, targetHash)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "binary not found")
	}

	compressed, _ := CompressFull(content)

	actual := sha256.Sum256(content)
	return &hubpb.FullBinaryResponse{
		FunctionId: logicalName,
		Data:       compressed,
		Hash:       actual[:],
	}, nil
}
