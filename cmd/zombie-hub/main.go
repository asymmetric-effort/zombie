// Package main provides the zombie-hub service entry point.
//
// zombie-hub stores and replicates function binaries across the cluster
// using gossip-based replication with compressed binary diffs. It tracks
// version availability, manages quorum-based version switching, and
// supports rollback to previous versions.
//
// Configuration is via environment variables:
//
//	ZOMBIE_HUB_DATA_DIR        — directory for binary storage (default /var/lib/zombie/hub)
//	ZOMBIE_HUB_HEALTH_PORT     — HTTP port for health endpoint (default 9103)
//	ZOMBIE_HUB_GRPC_PORT       — gRPC port for inter-host communication (default 9104)
//	ZOMBIE_HUB_QUORUM          — number of hosts needed to activate a version (default 1)
//	ZOMBIE_HUB_GOSSIP_INTERVAL — interval between gossip rounds (default 10s)
//	ZOMBIE_HUB_HOST_ID         — this host's identifier (default: hostname)
//	ZOMBIE_HUB_PEERS           — comma-separated peer addresses for gossip
//	ZOMBIE_HUB_MAX_OLD_VERSIONS — number of older versions to keep as diffs (default 1)
package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/asymmetric-effort/zombie/internal/hub"
	hubpb "github.com/asymmetric-effort/zombie/proto/hub"
	sdklog "github.com/asymmetric-effort/zombie/sdk/log"
	"google.golang.org/grpc"
)

func main() {
	cfg := loadConfig()

	storage, err := hub.NewStorage(cfg.dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "zombie-hub: failed to init storage: %v\n", err)
		os.Exit(1)
	}

	versionTracker := hub.NewVersionTracker(cfg.quorum)
	health := hub.NewHealthChecker()
	_ = hub.NewAvailabilityReporter(storage, versionTracker)
	_ = hub.NewRollbackManager(storage, versionTracker, hub.RollbackConfig{
		MaxOlderVersions: cfg.maxOldVersions,
	})

	gossip := hub.NewGossipReplicator(storage, versionTracker, nil, hub.GossipConfig{
		Interval: cfg.gossipInterval,
		HostID:   cfg.hostID,
	})
	if len(cfg.peers) > 0 {
		peerBytes := make([][]byte, len(cfg.peers))
		for i, p := range cfg.peers {
			peerBytes[i] = []byte(p)
		}
		gossip.SetPeers(peerBytes)
	}

	// Start gRPC server.
	grpcLis, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.grpcPort))
	if err != nil {
		fmt.Fprintf(os.Stderr, "zombie-hub: failed to listen on gRPC port: %v\n", err)
		os.Exit(1)
	}
	grpcServer := grpc.NewServer()
	hubpb.RegisterHubServer(grpcServer, gossip)
	go func() {
		if err := grpcServer.Serve(grpcLis); err != nil {
			fmt.Fprintf(os.Stderr, "zombie-hub: gRPC server error: %v\n", err)
		}
	}()

	// Start gossip replication.
	ctx, cancel := context.WithCancel(context.Background())
	gossip.Start(ctx)

	// Start HTTP health server.
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", hub.HealthHandler(health))

	httpServer := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.healthPort),
		Handler: mux,
	}
	go func() {
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Fprintf(os.Stderr, "zombie-hub: http server error: %v\n", err)
		}
	}()

	sdklog.Informational([]byte("zombie-hub: started"), nil)

	// Wait for shutdown signal.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	sdklog.Informational([]byte("zombie-hub: shutting down"), nil)
	health.SetHealthy(false)
	cancel()
	gossip.Stop()
	grpcServer.GracefulStop()
	_ = httpServer.Close()
}

type config struct {
	dataDir        []byte
	healthPort     int
	grpcPort       int
	quorum         int
	gossipInterval time.Duration
	hostID         []byte
	peers          []string
	maxOldVersions int
}

func loadConfig() config {
	c := config{
		dataDir:        []byte("/var/lib/zombie/hub"),
		healthPort:     9103,
		grpcPort:       9104,
		quorum:         1,
		gossipInterval: 10 * time.Second,
		maxOldVersions: 1,
	}

	if hostname, err := os.Hostname(); err == nil {
		c.hostID = []byte(hostname)
	} else {
		c.hostID = []byte("unknown")
	}

	if v := os.Getenv("ZOMBIE_HUB_DATA_DIR"); v != "" {
		c.dataDir = []byte(v)
	}
	if v := os.Getenv("ZOMBIE_HUB_HEALTH_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.healthPort = n
		}
	}
	if v := os.Getenv("ZOMBIE_HUB_GRPC_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.grpcPort = n
		}
	}
	if v := os.Getenv("ZOMBIE_HUB_QUORUM"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.quorum = n
		}
	}
	if v := os.Getenv("ZOMBIE_HUB_GOSSIP_INTERVAL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.gossipInterval = d
		}
	}
	if v := os.Getenv("ZOMBIE_HUB_HOST_ID"); v != "" {
		c.hostID = []byte(v)
	}
	if v := os.Getenv("ZOMBIE_HUB_PEERS"); v != "" {
		c.peers = splitComma(v)
	}
	if v := os.Getenv("ZOMBIE_HUB_MAX_OLD_VERSIONS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.maxOldVersions = n
		}
	}

	return c
}

// splitComma splits a string by commas, trimming whitespace.
func splitComma(s string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ',' {
			part := trimSpace(s[start:i])
			if len(part) > 0 {
				out = append(out, part)
			}
			start = i + 1
		}
	}
	return out
}

// trimSpace trims leading and trailing whitespace without strings package.
func trimSpace(s string) string {
	start := 0
	for start < len(s) && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	end := len(s)
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	return s[start:end]
}
