// Package main provides the zombie-edge service entry point.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/asymmetric-effort/zombie/internal/edge"
	sdklog "github.com/asymmetric-effort/zombie/sdk/log"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		sdklog.Informational([]byte("zombie-edge: received shutdown signal"), nil)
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

	sdklog.Informational([]byte("zombie-edge: starting"), nil)
	if err := srv.Start(ctx); err != nil {
		sdklog.Error([]byte("zombie-edge: failed"), map[string][]byte{"error": []byte(err.Error())})
		os.Exit(1)
	}
	sdklog.Informational([]byte("zombie-edge: stopped"), nil)
}
