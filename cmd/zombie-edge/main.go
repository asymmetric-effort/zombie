// Package main provides the zombie-edge service entry point.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/asymmetric-effort/zombie/internal/edge"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		log.Println("zombie-edge: received shutdown signal")
		cancel()
	}()

	health := edge.NewHealthChecker()
	router := edge.NewRouter(nil)
	rateLimiter := edge.NewRateLimiter()
	selector := edge.NewSelector(edge.SelectorConfig{})
	retrier := edge.NewRetrier()
	f2f := edge.NewF2FRouter()
	certMgr := edge.NewCertManager(edge.CertManagerConfig{})
	cfg := edge.DefaultServerConfig()

	srv := edge.NewServer(
		cfg, router, rateLimiter, selector, retrier,
		f2f, health, certMgr, nil,
	)

	log.Println("zombie-edge: starting")
	if err := srv.Start(ctx); err != nil {
		log.Printf("zombie-edge: %v", err)
		os.Exit(1)
	}
	log.Println("zombie-edge: stopped")
}
