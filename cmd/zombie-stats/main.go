// Package main provides the zombie-stats service entry point.
//
// zombie-stats receives protobuf stats messages from all services and functions
// on a host, organizes them by namespace, and writes them as Parquet files.
//
// Configuration via environment variables:
//
//	ZOMBIE_STATS_DATA_DIR      — directory for Parquet files (default: /var/lib/zombie/stats)
//	ZOMBIE_STATS_HEALTH_ADDR   — health/metrics listen address (default: :9102)
//	ZOMBIE_STATS_RETENTION     — retention duration (default: 168h = 7 days)
//	ZOMBIE_STATS_SOCKETS       — comma-separated socket configs: path:namespace:rateLimit
//	ZOMBIE_STATS_FLUSH_INTERVAL — Parquet flush interval (default: 10s)
//	ZOMBIE_STATS_RETENTION_INTERVAL — retention scan interval (default: 60s)
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/asymmetric-effort/zombie/internal/stats"
	sdklog "github.com/asymmetric-effort/zombie/sdk/log"
)

func main() {
	dataDir := envOrDefault([]byte("ZOMBIE_STATS_DATA_DIR"), []byte("/var/lib/zombie/stats"))
	healthAddr := envOrDefault([]byte("ZOMBIE_STATS_HEALTH_ADDR"), []byte(":9102"))
	retentionStr := envOrDefault([]byte("ZOMBIE_STATS_RETENTION"), []byte("168h"))
	socketsStr := os.Getenv("ZOMBIE_STATS_SOCKETS")
	flushStr := envOrDefault([]byte("ZOMBIE_STATS_FLUSH_INTERVAL"), []byte("10s"))
	retIntervalStr := envOrDefault([]byte("ZOMBIE_STATS_RETENTION_INTERVAL"), []byte("60s"))

	retention, err := time.ParseDuration(string(retentionStr))
	if err != nil {
		log.Fatalf("stats: invalid retention: %v", err)
	}

	flushInterval, err := time.ParseDuration(string(flushStr))
	if err != nil {
		log.Fatalf("stats: invalid flush interval: %v", err)
	}

	retInterval, err := time.ParseDuration(string(retIntervalStr))
	if err != nil {
		log.Fatalf("stats: invalid retention interval: %v", err)
	}

	sockets := parseSockets(socketsStr)

	if err := os.MkdirAll(string(dataDir), 0o700); err != nil {
		log.Fatalf("stats: create data dir: %v", err)
	}

	router := stats.NewRouter(dataDir)
	listener := stats.NewListener(sockets, router)
	ret := stats.NewRetention(dataDir, retention)

	// HTTP health and metrics
	mux := http.NewServeMux()
	mux.Handle("/healthz", stats.NewHealthHandler(router))
	mux.Handle("/metrics", stats.NewMetricsHandler(router))
	httpServer := &http.Server{
		Addr:    string(healthAddr),
		Handler: mux,
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	// Start HTTP server.
	go func() {
		log.Printf("stats: health/metrics listening on %s", healthAddr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("stats: http error: %v", err)
		}
	}()

	// Start retention loop.
	go ret.Run(done, retInterval)

	// Start flush loop.
	go router.FlushPeriodically(done, flushInterval)

	// Start listener (blocks until cancelled).
	go func() {
		if err := listener.Start(ctx); err != nil && ctx.Err() == nil {
			log.Printf("stats: listener error: %v", err)
		}
	}()

	// Wait for shutdown signal.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	sdklog.Informational([]byte("zombie-stats: shutting down"), nil)
	log.Printf("stats: shutting down")
	cancel()
	close(done)
	listener.Stop()
	router.Flush()
	router.Close()

	shutCtx, shutCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutCancel()
	_ = httpServer.Shutdown(shutCtx)
	log.Printf("stats: stopped")
}

func envOrDefault(key []byte, defaultVal []byte) []byte {
	v := os.Getenv(string(key))
	if v == "" {
		return defaultVal
	}
	return []byte(v)
}

func parseSockets(s string) []stats.SocketConfig {
	if s == "" {
		return defaultSockets()
	}
	var configs []stats.SocketConfig
	parts := strings.Split(s, ",")
	for _, p := range parts {
		fields := strings.SplitN(strings.TrimSpace(p), ":", 3)
		if len(fields) != 3 {
			log.Fatalf("stats: invalid socket config: %q (expected path:namespace:rateLimit)", p)
		}
		rate, err := strconv.ParseFloat(fields[2], 64)
		if err != nil {
			log.Fatalf("stats: invalid rate limit in %q: %v", p, err)
		}
		configs = append(configs, stats.SocketConfig{
			Path:      []byte(fields[0]),
			Namespace: []byte(fields[1]),
			RateLimit: rate,
		})
	}
	return configs
}

func defaultSockets() []stats.SocketConfig {
	services := [][]byte{
		[]byte("zombied"),
		[]byte("zombie-edge"),
		[]byte("zombie-cron"),
		[]byte("zombie-cfg"),
		[]byte("zombie-hub"),
	}
	configs := make([]stats.SocketConfig, 0, len(services))
	for _, svc := range services {
		configs = append(configs, stats.SocketConfig{
			Path:      []byte(fmt.Sprintf("/run/zombie/stats-%s.sock", svc)),
			Namespace: svc,
			RateLimit: 1000, // default 1000 msgs/sec
		})
	}
	return configs
}
