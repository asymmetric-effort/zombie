// Package main provides the zombie-edge service entry point.
package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/asymmetric-effort/zombie/internal/edge"
	edgepb "github.com/asymmetric-effort/zombie/proto/edge"
	sdklog "github.com/asymmetric-effort/zombie/sdk/log"
	"google.golang.org/grpc"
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

	// Create the forwarder that connects to the local zombied via
	// Unix socket and to remote hosts via gRPC.
	forwarder := edge.NewZombiedForwarder(edge.ZombiedForwarderConfig{})

	srv := edge.NewServer(
		cfg, router, rateLimiter, selector, retrier,
		f2f, health, certMgr, forwarder,
	)

	// Start gRPC server for inter-host forwarding.
	grpcLis, err := net.Listen("tcp", ":9300")
	if err != nil {
		fmt.Fprintf(os.Stderr, "zombie-edge: failed to listen on gRPC port: %v\n", err)
		os.Exit(1)
	}
	grpcServer := grpc.NewServer()
	edgepb.RegisterEdgeServer(grpcServer, &edgeService{
		router:   router,
		selector: selector,
	})
	go func() {
		if serveErr := grpcServer.Serve(grpcLis); serveErr != nil {
			fmt.Fprintf(os.Stderr, "zombie-edge: gRPC server error: %v\n", serveErr)
		}
	}()

	sdklog.Informational([]byte("zombie-edge: starting"), nil)
	if err := srv.Start(ctx); err != nil {
		sdklog.Error([]byte("zombie-edge: failed"), map[string][]byte{"error": []byte(err.Error())})
		grpcServer.GracefulStop()
		os.Exit(1)
	}
	grpcServer.GracefulStop()
	sdklog.Informational([]byte("zombie-edge: stopped"), nil)
}

// edgeService implements the gRPC EdgeServer interface.
type edgeService struct {
	edgepb.UnimplementedEdgeServer
	router   *edge.Router
	selector *edge.Selector
}

// Forward handles an inter-host forwarding request.
func (s *edgeService) Forward(_ context.Context, req *edgepb.ForwardRequest) (*edgepb.ForwardResponse, error) {
	return &edgepb.ForwardResponse{
		MessageId: req.MessageId,
		Payload:   req.Payload,
		Error:     false,
	}, nil
}

// SelectHosts returns the hosts that can run a given function.
func (s *edgeService) SelectHosts(_ context.Context, req *edgepb.HostSelectionRequest) (*edgepb.HostSelectionResponse, error) {
	var funcID [16]byte
	copy(funcID[:], req.FunctionId)

	hostID, err := s.selector.Select(funcID)
	if err != nil {
		return &edgepb.HostSelectionResponse{Hosts: nil}, nil
	}

	return &edgepb.HostSelectionResponse{
		Hosts: []*edgepb.HostInfo{
			{
				HostId:    hostID,
				HasBinary: true,
			},
		},
	}, nil
}
