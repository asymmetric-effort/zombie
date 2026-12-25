package gossip

import (
	"context"
	"crypto/tls"
	"log"
	"sync"
	"time"

	"github.com/asymmetric-effort/zombie/internal/cfg/merkle"
	cfgpb "github.com/asymmetric-effort/zombie/proto/cfg"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	// DefaultGossipInterval is the default interval between gossip rounds.
	DefaultGossipInterval = time.Second

	// DefaultGossipFanout is the number of random peers contacted per round.
	DefaultGossipFanout = 3
)

// Engine drives the gossip protocol. Every interval it selects random peers
// and exchanges Merkle tree state with them via gRPC.
type Engine struct {
	mu        sync.Mutex
	peers     *PeerList
	store     *merkle.Store
	interval  time.Duration
	fanout    int
	stop      chan struct{}
	done      chan struct{}
	tlsConfig *tls.Config

	// dial overrides how gRPC connections are created (for testing).
	dial func(addr []byte) (cfgpb.CfgClient, func(), error)
}

// Config holds gossip engine configuration.
type Config struct {
	// Peers is the peer list to gossip with.
	Peers *PeerList

	// Store is the local Merkle-backed key/value store.
	Store *merkle.Store

	// Interval overrides the gossip interval (default 1s).
	Interval time.Duration

	// PeerCount overrides the number of random peers contacted per round
	// (default 3). If both PeerCount and Fanout are set, PeerCount takes
	// precedence. This is the preferred field name.
	PeerCount int

	// Fanout overrides the number of peers per round (default 3).
	// Deprecated: use PeerCount instead.
	Fanout int

	// TLSConfig provides mTLS configuration for inter-host gRPC connections.
	// If nil, insecure credentials are used (suitable for testing only).
	TLSConfig *tls.Config
}

// NewEngine creates a new gossip engine.
func NewEngine(cfg Config) *Engine {
	interval := cfg.Interval
	if interval == 0 {
		interval = DefaultGossipInterval
	}
	fanout := cfg.PeerCount
	if fanout == 0 {
		fanout = cfg.Fanout
	}
	if fanout == 0 {
		fanout = DefaultGossipFanout
	}

	e := &Engine{
		peers:     cfg.Peers,
		store:     cfg.Store,
		interval:  interval,
		fanout:    fanout,
		stop:      make(chan struct{}),
		done:      make(chan struct{}),
		tlsConfig: cfg.TLSConfig,
	}
	e.dial = e.defaultDial
	return e
}

// Start begins the gossip loop in a background goroutine.
func (e *Engine) Start() {
	go e.loop()
}

// Stop terminates the gossip loop and waits for it to finish.
func (e *Engine) Stop() {
	close(e.stop)
	<-e.done
}

// loop runs the gossip protocol at the configured interval.
func (e *Engine) loop() {
	defer close(e.done)

	ticker := time.NewTicker(e.interval)
	defer ticker.Stop()

	for {
		select {
		case <-e.stop:
			return
		case <-ticker.C:
			e.round()
		}
	}
}

// round performs one gossip round: select random peers, compare trees,
// and exchange differing keys.
func (e *Engine) round() {
	peers := e.peers.RandomN(e.fanout)
	for _, p := range peers {
		e.gossipWith(p)
	}
}

// gossipWith exchanges state with a single peer.
func (e *Engine) gossipWith(p Peer) {
	client, cleanup, err := e.dial(p.Address)
	if err != nil {
		return
	}
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	localRoot := e.store.RootHash()

	resp, err := client.CompareTrees(ctx, &cfgpb.CompareRequest{
		TreeId:   nil, // main config tree
		RootHash: localRoot[:],
	})
	if err != nil {
		return
	}

	if resp.Identical {
		return
	}

	// Trees differ — exchange all local keys.
	snap := e.store.Tree().Snapshot()
	entries := make([]*cfgpb.KeyExchangeEntry, 0, len(snap))
	for k, v := range snap {
		entries = append(entries, &cfgpb.KeyExchangeEntry{
			Key:   []byte(k),
			Value: v,
		})
	}

	_, _ = client.ExchangeKeys(ctx, &cfgpb.KeyExchangeRequest{
		TreeId:  nil,
		Entries: entries,
	})
}

// defaultDial creates a real gRPC connection to the peer. If TLSConfig
// is set, it uses mTLS credentials. Otherwise it falls back to insecure
// credentials and logs a warning.
func (e *Engine) defaultDial(addr []byte) (cfgpb.CfgClient, func(), error) {
	var creds grpc.DialOption
	if e.tlsConfig != nil {
		creds = grpc.WithTransportCredentials(credentials.NewTLS(e.tlsConfig))
	} else {
		log.Printf("gossip: WARNING: using insecure credentials for peer %s (no TLS config)", addr)
		creds = grpc.WithTransportCredentials(insecure.NewCredentials())
	}
	conn, err := grpc.NewClient(
		string(addr),
		creds,
	)
	if err != nil {
		return nil, nil, err
	}
	client := cfgpb.NewCfgClient(conn)
	return client, func() { conn.Close() }, nil
}

// TLSEnabled reports whether TLS is configured for this engine.
func (e *Engine) TLSEnabled() bool {
	return e.tlsConfig != nil
}

// PeerCount returns the configured number of peers contacted per round.
func (e *Engine) PeerCount() int {
	return e.fanout
}

// Interval returns the configured gossip interval.
func (e *Engine) Interval() time.Duration {
	return e.interval
}

// GossipOnce performs a single gossip round. This is useful for testing.
func (e *Engine) GossipOnce() {
	e.round()
}
