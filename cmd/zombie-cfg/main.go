// Package main provides the zombie-cfg service entry point.
//
// zombie-cfg is the distributed configuration store for the Zombie cluster.
// It uses Merkle trees for data integrity, gossip for replication, and
// implements multiple lock types to ensure configuration consistency.
//
// Configuration is via environment variables:
//
//	ZOMBIE_CFG_HOST_ID       — this host's UUID (required)
//	ZOMBIE_CFG_DATA_DIR      — data directory (default /var/lib/zombie/cfg)
//	ZOMBIE_CFG_GRPC_ADDR     — gRPC listen address for inter-host (default :9200)
//	ZOMBIE_CFG_HEALTH_PORT   — HTTP health/stats port (default 9201)
//	ZOMBIE_CFG_SOCKET_PATH   — Unix socket path for local services (default /var/run/zombie/cfg.sock)
//	ZOMBIE_CFG_PEERS         — comma-separated peer addresses (host:port)
//	ZOMBIE_CFG_TOTAL_HOSTS   — total hosts in cluster (default 1)
//	ZOMBIE_CFG_QUORUM_LOCK   — quorum lock duration (default 5m)
//	ZOMBIE_CFG_HOST_LOCK     — host lock duration (default 10m)
//	ZOMBIE_CFG_FASTMAP_TTL   — fast map TTL (default 30s)
//	ZOMBIE_CFG_TOMBSTONE_TTL — tombstone offline TTL (default 10m)
//	ZOMBIE_CFG_PARTITION_TTL — long partition TTL (default 30m)
//	ZOMBIE_CFG_CLUSTER_KEY   — hex-encoded 32-byte cluster encryption key
package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/asymmetric-effort/zombie/internal/cfg/fastmap"
	"github.com/asymmetric-effort/zombie/internal/cfg/gossip"
	"github.com/asymmetric-effort/zombie/internal/cfg/health"
	"github.com/asymmetric-effort/zombie/internal/cfg/history"
	"github.com/asymmetric-effort/zombie/internal/cfg/lock"
	"github.com/asymmetric-effort/zombie/internal/cfg/merkle"
	"github.com/asymmetric-effort/zombie/internal/cfg/namespace"
	"github.com/asymmetric-effort/zombie/internal/cfg/partition"
	"github.com/asymmetric-effort/zombie/internal/cfg/secret"
	"github.com/asymmetric-effort/zombie/internal/cfg/tombstone"
	cfgpb "github.com/asymmetric-effort/zombie/proto/cfg"
	sdklog "github.com/asymmetric-effort/zombie/sdk/log"
	"google.golang.org/grpc"
)

func main() {
	cfg := loadConfig()

	// Initialise the Merkle-backed config store.
	store, err := merkle.NewStore([]byte(filepath.Join(string(cfg.dataDir), "config.dat")))
	if err != nil {
		fmt.Fprintf(os.Stderr, "zombie-cfg: failed to open store: %v\n", err)
		os.Exit(1)
	}

	// Fast map table.
	fmTable := fastmap.NewTable(cfg.fastmapTTL)

	// Lock subsystems.
	quorumLock := lock.NewQuorumLock(cfg.totalHosts, cfg.quorumLock)
	hostLock := lock.NewHostLock(cfg.hostLock)
	operatorLock := lock.NewOperatorLock()
	functionLock := lock.NewFunctionLock()

	// Host comes online.
	hostLock.SetOnline()
	var hostID [16]byte
	copy(hostID[:], cfg.hostID)
	quorumLock.HostOnline(hostID)

	// Tombstone manager.
	tombMgr := tombstone.NewManager(cfg.tombstoneTTL)

	// Partition recovery.
	partRecovery := partition.NewRecovery(cfg.partitionTTL)

	// Function namespaces.
	nsMgr := namespace.NewManager()

	// Encrypted secret storage.
	var secretStorage *secret.Storage
	if len(cfg.clusterKey) == secret.KeySize {
		km, keyErr := secret.NewKeyManager(cfg.clusterKey)
		if keyErr == nil {
			secretStorage = secret.NewStorage(km)
		}
	}

	// Apply history.
	historyTable := history.NewTable()

	// Schedule store.
	schedStore, err := history.NewScheduleStore([]byte(filepath.Join(string(cfg.dataDir), "schedules")))
	if err != nil {
		fmt.Fprintf(os.Stderr, "zombie-cfg: failed to open schedule store: %v\n", err)
		os.Exit(1)
	}

	// Peer list and gossip engine.
	peers := gossip.NewPeerList()
	for _, addr := range cfg.peers {
		if addr == "" {
			continue
		}
		var peerID [16]byte
		copy(peerID[:], []byte(addr))
		peers.Add(gossip.Peer{
			ID:      peerID,
			Address: []byte(addr),
		})
	}

	engine := gossip.NewEngine(gossip.Config{
		Peers: peers,
		Store: store,
	})
	engine.Start()

	// Health and stats.
	checker := health.NewChecker()
	clusterStats := health.NewClusterStats()

	// Periodic stats update.
	statsStop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-statsStop:
				return
			case <-ticker.C:
				clusterStats.Update(
					tombMgr.Count(),
					nsMgr.Count(),
					peers.Len(),
					quorumLock.IsLocked(),
					hostLock.IsLocked(),
					operatorLock.IsLocked(),
					functionLock.Count(),
					historyTable.Len(),
					schedStore.Len(),
				)
			}
		}
	}()

	// gRPC server for inter-host communication.
	grpcLis, err := net.Listen("tcp", string(cfg.grpcAddr))
	if err != nil {
		fmt.Fprintf(os.Stderr, "zombie-cfg: failed to listen on %s: %v\n", cfg.grpcAddr, err)
		os.Exit(1)
	}

	svc := &cfgService{
		store:         store,
		fm:            fmTable,
		partRecovery:  partRecovery,
		secretStorage: secretStorage,
		nsMgr:         nsMgr,
	}

	grpcServer := grpc.NewServer()
	cfgpb.RegisterCfgServer(grpcServer, svc)

	go func() {
		if serveErr := grpcServer.Serve(grpcLis); serveErr != nil {
			fmt.Fprintf(os.Stderr, "zombie-cfg: gRPC serve error: %v\n", serveErr)
		}
	}()

	// Unix socket for local services.
	socketPath := string(cfg.socketPath)
	_ = os.Remove(socketPath)
	if err := os.MkdirAll(filepath.Dir(socketPath), 0o700); err != nil {
		fmt.Fprintf(os.Stderr, "zombie-cfg: failed to create socket dir: %v\n", err)
		os.Exit(1)
	}

	unixLis, err := net.Listen("unix", socketPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "zombie-cfg: failed to listen on %s: %v\n", socketPath, err)
		os.Exit(1)
	}

	localServer := grpc.NewServer()
	cfgpb.RegisterCfgServer(localServer, svc)

	go func() {
		if serveErr := localServer.Serve(unixLis); serveErr != nil {
			fmt.Fprintf(os.Stderr, "zombie-cfg: local gRPC serve error: %v\n", serveErr)
		}
	}()

	// HTTP health and stats endpoints.
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", health.Handler(checker))
	mux.HandleFunc("/stats", health.StatsHandler(clusterStats))

	httpServer := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.healthPort),
		Handler: mux,
	}
	go func() {
		if httpErr := httpServer.ListenAndServe(); httpErr != nil && httpErr != http.ErrServerClosed {
			fmt.Fprintf(os.Stderr, "zombie-cfg: http server error: %v\n", httpErr)
		}
	}()

	sdklog.Informational([]byte("zombie-cfg: started"), nil)

	// Wait for shutdown signal.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	sdklog.Informational([]byte("zombie-cfg: shutting down"), nil)
	checker.SetHealthy(false)
	close(statsStop)
	engine.Stop()
	grpcServer.GracefulStop()
	localServer.GracefulStop()
	_ = httpServer.Close()
}

// cfgService implements the gRPC CfgServer interface.
type cfgService struct {
	cfgpb.UnimplementedCfgServer
	store         *merkle.Store
	fm            *fastmap.Table
	partRecovery  *partition.Recovery
	secretStorage *secret.Storage
	nsMgr         *namespace.Manager
}

func (s *cfgService) CompareTrees(_ context.Context, req *cfgpb.CompareRequest) (*cfgpb.CompareResponse, error) {
	localRoot := s.store.RootHash()

	var remoteRoot [32]byte
	copy(remoteRoot[:], req.RootHash)

	if localRoot == remoteRoot {
		return &cfgpb.CompareResponse{
			Identical: true,
			RootHash:  localRoot[:],
		}, nil
	}

	return &cfgpb.CompareResponse{
		Identical: false,
		RootHash:  localRoot[:],
	}, nil
}

func (s *cfgService) ExchangeKeys(_ context.Context, req *cfgpb.KeyExchangeRequest) (*cfgpb.KeyExchangeResponse, error) {
	var applied uint32
	for _, entry := range req.Entries {
		if err := s.store.Set(entry.Key, entry.Value); err == nil {
			applied++
		}
	}
	return &cfgpb.KeyExchangeResponse{
		Accepted:     true,
		AppliedCount: applied,
	}, nil
}

func (s *cfgService) SyncFastMap(_ context.Context, req *cfgpb.FastMapUpdate) (*cfgpb.FastMapResponse, error) {
	for _, row := range req.Rows {
		var rowID, fnID, hostID [16]byte
		copy(rowID[:], row.RowId)
		copy(fnID[:], row.FunctionId)
		copy(hostID[:], row.HostId)

		if !s.fm.Touch(rowID, row.RefreshCounter) {
			s.fm.Insert(rowID, fnID, hostID, row.RefreshCounter)
		}
	}
	return &cfgpb.FastMapResponse{Accepted: true}, nil
}

func (s *cfgService) PropagateChange(_ context.Context, req *cfgpb.ConfigChange) (*cfgpb.ConfigChangeResponse, error) {
	for _, entry := range req.Entries {
		_ = s.store.Set(entry.Key, entry.Value)
	}

	rootHash := s.store.RootHash()
	return &cfgpb.ConfigChangeResponse{
		Accepted:    true,
		VersionHash: rootHash[:],
	}, nil
}

type config struct {
	hostID       []byte
	dataDir      []byte
	grpcAddr     []byte
	healthPort   int
	socketPath   []byte
	peers        []string
	totalHosts   int
	quorumLock   time.Duration
	hostLock     time.Duration
	fastmapTTL   time.Duration
	tombstoneTTL time.Duration
	partitionTTL time.Duration
	clusterKey   []byte
}

func loadConfig() config {
	c := config{
		hostID:       []byte("default-host"),
		dataDir:      []byte("/var/lib/zombie/cfg"),
		grpcAddr:     []byte(":9200"),
		healthPort:   9201,
		socketPath:   []byte("/var/run/zombie/cfg.sock"),
		totalHosts:   1,
		quorumLock:   5 * time.Minute,
		hostLock:     10 * time.Minute,
		fastmapTTL:   30 * time.Second,
		tombstoneTTL: 10 * time.Minute,
		partitionTTL: 30 * time.Minute,
	}

	if v := os.Getenv("ZOMBIE_CFG_HOST_ID"); v != "" {
		c.hostID = []byte(v)
	}
	if v := os.Getenv("ZOMBIE_CFG_DATA_DIR"); v != "" {
		c.dataDir = []byte(v)
	}
	if v := os.Getenv("ZOMBIE_CFG_GRPC_ADDR"); v != "" {
		c.grpcAddr = []byte(v)
	}
	if v := os.Getenv("ZOMBIE_CFG_HEALTH_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.healthPort = n
		}
	}
	if v := os.Getenv("ZOMBIE_CFG_SOCKET_PATH"); v != "" {
		c.socketPath = []byte(v)
	}
	if v := os.Getenv("ZOMBIE_CFG_PEERS"); v != "" {
		c.peers = strings.Split(v, ",")
	}
	if v := os.Getenv("ZOMBIE_CFG_TOTAL_HOSTS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.totalHosts = n
		}
	}
	if v := os.Getenv("ZOMBIE_CFG_QUORUM_LOCK"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.quorumLock = d
		}
	}
	if v := os.Getenv("ZOMBIE_CFG_HOST_LOCK"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.hostLock = d
		}
	}
	if v := os.Getenv("ZOMBIE_CFG_FASTMAP_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.fastmapTTL = d
		}
	}
	if v := os.Getenv("ZOMBIE_CFG_TOMBSTONE_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.tombstoneTTL = d
		}
	}
	if v := os.Getenv("ZOMBIE_CFG_PARTITION_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.partitionTTL = d
		}
	}
	if v := os.Getenv("ZOMBIE_CFG_CLUSTER_KEY"); v != "" {
		if b, err := hex.DecodeString(v); err == nil {
			c.clusterKey = b
		}
	}

	return c
}
