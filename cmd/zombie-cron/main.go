// Package main provides the zombie-cron service entry point.
//
// zombie-cron is the decentralized scheduler. It reads schedules from
// zombie-cfg, acquires claims through quorum grants, executes functions
// through zombied, and records results on a quorum. It communicates with
// other zombie-cron instances via gRPC for inter-host claims.
package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/asymmetric-effort/zombie/internal/cron"
	cronpb "github.com/asymmetric-effort/zombie/proto/cron"
	sdklog "github.com/asymmetric-effort/zombie/sdk/log"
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
		sdklog.Emergency([]byte("zombie-cron: failed to listen for health"), map[string][]byte{"error": []byte(err.Error())})
		fmt.Fprintf(os.Stderr, "zombie-cron: failed to listen for health: %v\n", err)
		os.Exit(1)
	}
	go func() {
		if serveErr := healthServer.Serve(healthListener); serveErr != nil && serveErr != http.ErrServerClosed {
			sdklog.Emergency([]byte("zombie-cron: health server error"), map[string][]byte{"error": []byte(serveErr.Error())})
			fmt.Fprintf(os.Stderr, "zombie-cron: health server error: %v\n", serveErr)
			os.Exit(1)
		}
	}()

	// Start the gRPC server for inter-host claim communication.
	grpcListener, err := net.Listen("tcp", ":9090")
	if err != nil {
		sdklog.Emergency([]byte("zombie-cron: failed to listen for gRPC"), map[string][]byte{"error": []byte(err.Error())})
		fmt.Fprintf(os.Stderr, "zombie-cron: failed to listen for gRPC: %v\n", err)
		os.Exit(1)
	}
	claimStore := cron.NewClaimStore(5 * time.Minute)
	grpcServer := grpc.NewServer()
	cronpb.RegisterCronServer(grpcServer, &cronService{
		hostID:     hostID,
		claimStore: claimStore,
	})
	go func() {
		if serveErr := grpcServer.Serve(grpcListener); serveErr != nil {
			sdklog.Emergency([]byte("zombie-cron: gRPC server error"), map[string][]byte{"error": []byte(serveErr.Error())})
			fmt.Fprintf(os.Stderr, "zombie-cron: gRPC server error: %v\n", serveErr)
			os.Exit(1)
		}
	}()

	// Initialize the scheduler.
	scheduler := cron.NewScheduler(hostID)

	// Inject dependencies into the scheduler.
	cfgReader := newCronCfgReader()
	scheduler.SetCfgReader(cfgReader)

	hubReader := newCronHubReader()
	scheduler.SetHubReader(hubReader)

	zombiedClient := newCronZombiedClient()
	scheduler.SetZombiedClient(zombiedClient)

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
func readHostID() [16]byte {
	var id [16]byte
	val := os.Getenv("ZOMBIE_HOST_ID")
	if len(val) >= 16 {
		copy(id[:], []byte(val)[:16])
	}
	return id
}

// cronService implements the gRPC CronServer interface.
type cronService struct {
	cronpb.UnimplementedCronServer
	hostID     [16]byte
	claimStore *cron.ClaimStore
}

// RequestClaim handles an incoming claim request from another host.
func (s *cronService) RequestClaim(_ context.Context, req *cronpb.ClaimRequest) (*cronpb.ClaimResponse, error) {
	var funcID [16]byte
	copy(funcID[:], req.FunctionId)
	var requesterID [16]byte
	copy(requesterID[:], req.RequestingHostId)

	key := cron.ClaimKey{
		FunctionID:    funcID,
		ScheduledTime: time.Unix(0, req.ScheduledTimeUnixNano),
	}

	err := s.claimStore.AddGrant(key, s.hostID, requesterID)
	if err != nil {
		return &cronpb.ClaimResponse{Granted: false}, nil
	}

	return &cronpb.ClaimResponse{
		Granted:        true,
		ExpiryUnixNano: time.Now().Add(5 * time.Minute).UnixNano(),
	}, nil
}

// RenewClaim renews an existing claim grant.
func (s *cronService) RenewClaim(_ context.Context, req *cronpb.RenewRequest) (*cronpb.RenewResponse, error) {
	var funcID [16]byte
	copy(funcID[:], req.FunctionId)
	key := cron.ClaimKey{
		FunctionID:    funcID,
		ScheduledTime: time.Unix(0, req.ScheduledTimeUnixNano),
	}

	claim := s.claimStore.GetClaim(key)
	if claim == nil {
		return &cronpb.RenewResponse{Renewed: false}, nil
	}

	var holderID [16]byte
	copy(holderID[:], req.HolderHostId)
	grant, ok := claim.Grants[s.hostID]
	if !ok || grant.GrantedTo != holderID {
		return &cronpb.RenewResponse{Renewed: false}, nil
	}

	newExpiry := time.Now().Add(5 * time.Minute)
	grant.ExpiresAt = newExpiry
	return &cronpb.RenewResponse{
		Renewed:        true,
		ExpiryUnixNano: newExpiry.UnixNano(),
	}, nil
}

// RecordInvocation records the state of an invocation.
func (s *cronService) RecordInvocation(_ context.Context, req *cronpb.InvocationRecord) (*cronpb.RecordResponse, error) {
	var funcID [16]byte
	copy(funcID[:], req.FunctionId)
	var hostID [16]byte
	copy(hostID[:], req.HostId)

	key := cron.ClaimKey{
		FunctionID:    funcID,
		ScheduledTime: time.Unix(0, req.ScheduledTimeUnixNano),
	}

	var state cron.ClaimState
	switch req.State {
	case cronpb.InvocationState_INVOCATION_STATE_STARTED:
		state = cron.ClaimStateStarted
	case cronpb.InvocationState_INVOCATION_STATE_COMPLETE:
		state = cron.ClaimStateComplete
	case cronpb.InvocationState_INVOCATION_STATE_FAILED:
		state = cron.ClaimStateFailed
	default:
		return &cronpb.RecordResponse{Accepted: false}, nil
	}

	if err := s.claimStore.SetState(key, hostID, state); err != nil {
		return &cronpb.RecordResponse{Accepted: false}, nil
	}
	return &cronpb.RecordResponse{Accepted: true}, nil
}

// cronCfgReader reads schedules and configuration from zombie-cfg via
// its Unix socket.
type cronCfgReader struct {
	socketPath []byte
}

func newCronCfgReader() *cronCfgReader {
	path := os.Getenv("ZOMBIE_CFG_SOCKET_PATH")
	if path == "" {
		path = "/var/run/zombie/cfg.sock"
	}
	return &cronCfgReader{socketPath: []byte(path)}
}

func (r *cronCfgReader) ReadSchedules() ([]cron.FunctionSchedule, error) {
	// Connect to zombie-cfg and read schedules. Returns empty until
	// the gRPC client is wired for production.
	return nil, nil
}

func (r *cronCfgReader) ReadClaimTTL() time.Duration {
	return 5 * time.Minute
}

func (r *cronCfgReader) ReadClaimDelay() time.Duration {
	return 2 * time.Second
}

func (r *cronCfgReader) IsFunctionLocked(_ [16]byte) bool {
	return false
}

// cronHubReader reads binary availability from zombie-hub via gRPC.
type cronHubReader struct{}

func newCronHubReader() *cronHubReader {
	return &cronHubReader{}
}

func (r *cronHubReader) HostsWithBinary(_ [16]byte) [][16]byte {
	// Connect to zombie-hub and query hosts. Returns empty until
	// the gRPC client is wired for production.
	return nil
}

// cronZombiedClient connects to the local zombied via Unix socket.
type cronZombiedClient struct {
	socketPath []byte
}

func newCronZombiedClient() *cronZombiedClient {
	path := os.Getenv("ZOMBIE_ZOMBIED_SOCKET_PATH")
	if path == "" {
		path = "/var/run/zombie/zombied.sock"
	}
	return &cronZombiedClient{socketPath: []byte(path)}
}

func (c *cronZombiedClient) StartFunction(_ [16]byte, _ cron.ClaimKey) error {
	// Connect to zombied and start the function. Returns nil until
	// the Unix socket client is wired for production.
	return nil
}

func (c *cronZombiedClient) StopFunction(_ [16]byte, _ cron.ClaimKey) error {
	return nil
}

func (c *cronZombiedClient) WaitResult(_ [16]byte, _ cron.ClaimKey) (int, error) {
	return 0, nil
}
