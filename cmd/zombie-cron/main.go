// Package main provides the zombie-cron service entry point.
//
// zombie-cron is the decentralized scheduler. It reads schedules from
// zombie-cfg, acquires claims through quorum grants, executes functions
// through zombied, and records results on a quorum. It communicates with
// other zombie-cron instances via gRPC for inter-host claims.
package main

import (
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/asymmetric-effort/zombie/internal/cron"
	"google.golang.org/grpc"
)

func main() {
	// Read host ID from environment or configuration.
	hostID := readHostID()

	// Initialize the health checker.
	health := cron.NewHealthChecker()

	// Start the health endpoint.
	healthMux := http.NewServeMux()
	healthMux.HandleFunc("/healthz", cron.HealthHandler(health))
	healthServer := &http.Server{
		Handler:     healthMux,
		ReadTimeout: 5 * time.Second,
	}

	healthListener, err := net.Listen("tcp", ":8080")
	if err != nil {
		log.Fatalf("zombie-cron: failed to listen for health: %v", err)
	}
	go func() {
		if serveErr := healthServer.Serve(healthListener); serveErr != nil && serveErr != http.ErrServerClosed {
			log.Fatalf("zombie-cron: health server error: %v", serveErr)
		}
	}()

	// Start the gRPC server for inter-host claim communication.
	grpcListener, err := net.Listen("tcp", ":9090")
	if err != nil {
		log.Fatalf("zombie-cron: failed to listen for gRPC: %v", err)
	}
	grpcServer := grpc.NewServer()
	go func() {
		if serveErr := grpcServer.Serve(grpcListener); serveErr != nil {
			log.Fatalf("zombie-cron: gRPC server error: %v", serveErr)
		}
	}()

	// Initialize the scheduler.
	scheduler := cron.NewScheduler(hostID)

	// Mark as healthy once initialization is complete.
	health.SetHealthy(true)

	// Start the scheduler loop.
	go scheduler.Run()

	// Wait for shutdown signal.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	<-sigCh

	// Graceful shutdown.
	health.SetHealthy(false)
	scheduler.Stop()
	grpcServer.GracefulStop()
	_ = healthServer.Close()
}

// readHostID reads the host ID from the ZOMBIE_HOST_ID environment variable.
// In production, this would be read from zombie-cfg.
func readHostID() [16]byte {
	var id [16]byte
	val := os.Getenv("ZOMBIE_HOST_ID")
	if len(val) >= 16 {
		copy(id[:], []byte(val)[:16])
	}
	return id
}
