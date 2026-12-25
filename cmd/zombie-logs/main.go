// Package main provides the zombie-logs service entry point.
//
// zombie-logs receives structured log records from all services and
// functions over Unix domain sockets, applies per-socket rate limiting,
// batches them per logger, writes Parquet files, and enforces
// time-based retention.
//
// Configuration is via environment variables:
//
//	ZOMBIE_LOGS_SOCKETS     — comma-separated socket paths (one per service)
//	ZOMBIE_LOGS_RATE        — records per second per socket (default 10000)
//	ZOMBIE_LOGS_BURST       — burst size per socket (default 5000)
//	ZOMBIE_LOGS_DATA_DIR    — directory for Parquet files (default /var/lib/zombie/logs)
//	ZOMBIE_LOGS_RETENTION   — retention duration (default 168h = 7 days)
//	ZOMBIE_LOGS_BATCH_SIZE  — records per batch (default 1000)
//	ZOMBIE_LOGS_FLUSH_INTERVAL — flush interval (default 5s)
//	ZOMBIE_LOGS_HEALTH_PORT — HTTP port for health/metrics (default 9100)
package main

import (
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/asymmetric-effort/zombie/internal/logs"
	sdklog "github.com/asymmetric-effort/zombie/sdk/log"
)

func main() {
	cfg := loadConfig()

	metrics := &logs.Metrics{}
	health := logs.NewHealthChecker()

	pipelineCfg := logs.PipelineConfig{
		BatchSize:     cfg.batchSize,
		FlushInterval: cfg.flushInterval,
		DataDir:       cfg.dataDir,
	}
	pipeline := logs.NewPipeline(pipelineCfg, metrics)

	socketConfigs := make([]logs.SocketConfig, len(cfg.sockets))
	for i, s := range cfg.sockets {
		socketConfigs[i] = logs.SocketConfig{
			Path:          []byte(s),
			RatePerSecond: cfg.rate,
			Burst:         cfg.burst,
		}
	}

	listener := logs.NewListener(socketConfigs, pipeline, metrics)
	if err := listener.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "zombie-logs: failed to start listener: %v\n", err)
		os.Exit(1)
	}

	retentionDone := make(chan struct{})
	logs.StartRetention(logs.RetentionConfig{
		DataDir:      cfg.dataDir,
		MaxAge:       cfg.retention,
		ScanInterval: time.Minute,
	}, retentionDone)

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", logs.HealthHandler(health))
	mux.HandleFunc("/metrics", logs.MetricsHandler(metrics))

	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.healthPort),
		Handler: mux,
	}
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Fprintf(os.Stderr, "zombie-logs: http server error: %v\n", err)
		}
	}()

	sdklog.Informational([]byte("zombie-logs: started"), nil)

	// Wait for shutdown signal.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	sdklog.Informational([]byte("zombie-logs: shutting down"), nil)
	health.SetHealthy(false)
	listener.Stop()
	close(retentionDone)
	pipeline.Stop()
	_ = server.Close()
}

type config struct {
	sockets       []string
	rate          float64
	burst         int
	dataDir       []byte
	retention     time.Duration
	batchSize     int
	flushInterval time.Duration
	healthPort    int
}

func loadConfig() config {
	c := config{
		rate:          10000,
		burst:         5000,
		dataDir:       []byte("/var/lib/zombie/logs"),
		retention:     168 * time.Hour,
		batchSize:     1000,
		flushInterval: 5 * time.Second,
		healthPort:    9100,
	}

	if v := os.Getenv("ZOMBIE_LOGS_SOCKETS"); v != "" {
		c.sockets = strings.Split(v, ",")
	}
	if v := os.Getenv("ZOMBIE_LOGS_RATE"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			c.rate = f
		}
	}
	if v := os.Getenv("ZOMBIE_LOGS_BURST"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.burst = n
		}
	}
	if v := os.Getenv("ZOMBIE_LOGS_DATA_DIR"); v != "" {
		c.dataDir = []byte(v)
	}
	if v := os.Getenv("ZOMBIE_LOGS_RETENTION"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.retention = d
		}
	}
	if v := os.Getenv("ZOMBIE_LOGS_BATCH_SIZE"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.batchSize = n
		}
	}
	if v := os.Getenv("ZOMBIE_LOGS_FLUSH_INTERVAL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.flushInterval = d
		}
	}
	if v := os.Getenv("ZOMBIE_LOGS_HEALTH_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.healthPort = n
		}
	}

	return c
}
