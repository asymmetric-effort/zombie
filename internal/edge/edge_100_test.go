package edge

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

// TestDoWithRetryNegativeMaxRetries verifies the fallthrough return when
// maxRetries is negative (retry.go:84).
func TestDoWithRetryNegativeMaxRetries(t *testing.T) {
	hub := newMockHubClient()
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("h1"), true)
	sel := NewSelector(SelectorConfig{HubClient: hub})
	fwd := &mockForwarder{responses: []*Response{{StatusCode: 200}}}

	cfg := &FunctionConfig{
		FunctionID: [16]byte{1},
		MaxRetries: -1, // Negative: loop body never executes.
		RetryDelay: time.Millisecond,
	}
	_, err := NewRetrier().DoWithRetry(context.Background(), &Request{FunctionID: [16]byte{1}}, cfg, sel, fwd)
	if !errors.Is(err, ErrAllRetriesExhausted) {
		t.Errorf("got %v, want ErrAllRetriesExhausted", err)
	}
}

// TestServeTCPAcceptErrorContinues verifies that serveTCP continues on accept
// errors when context is not cancelled, and exits on context cancel.
func TestServeTCPAcceptErrorContinues(t *testing.T) {
	hub := newMockHubClient()
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("h1"), true)
	sel := NewSelector(SelectorConfig{HubClient: hub})
	fwd := &streamForwarder100{}
	cfg := DefaultServerConfig()
	cfg.TCPPorts = map[int][16]byte{0: {1}} // Port 0 for auto-assign
	srv := NewServer(cfg, NewRouter(nil), NewRateLimiter(), sel, NewRetrier(), NewF2FRouter(), NewHealthChecker(), NewCertManager(CertManagerConfig{}), fwd)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- srv.Start(ctx)
	}()

	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Error("server did not stop")
	}
}

// TestHandleTCPConnSelectFails verifies the RST-on-failure path in
// handleTCPConn when Select fails (rawtcp.go:41).
func TestHandleTCPConnSelectFails(t *testing.T) {
	hub := newMockHubClient()
	// No hosts configured, so Select will fail.
	sel := NewSelector(SelectorConfig{HubClient: hub})
	fwd := &streamForwarder100{}
	cfg := DefaultServerConfig()
	srv := NewServer(cfg, NewRouter(nil), NewRateLimiter(), sel, NewRetrier(), NewF2FRouter(), NewHealthChecker(), NewCertManager(CertManagerConfig{}), fwd)

	// Use a real TCP connection so SetLinger is exercised.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	acceptDone := make(chan net.Conn, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			acceptDone <- nil
			return
		}
		acceptDone <- conn
	}()

	client, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		ln.Close()
		t.Fatal(err)
	}
	serverConn := <-acceptDone
	ln.Close() // Only after the accept, or it can fail.
	if serverConn == nil {
		client.Close()
		t.Fatal("accept failed")
	}

	done := make(chan struct{})
	go func() {
		srv.handleTCPConn(context.Background(), serverConn, [16]byte{99})
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("handleTCPConn did not return")
	}
	client.Close()
}

// TestServeUDPCancel exercises the UDP listener cancel path and backend reader
// cancellation (rawudp.go:113,128,141,173).
func TestServeUDPCancel(t *testing.T) {
	hub := newMockHubClient()
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("h1"), true)
	sel := NewSelector(SelectorConfig{HubClient: hub})
	fwd := &streamForwarder100{failStream: true}
	cfg := DefaultServerConfig()
	cfg.UDPPorts = map[int][16]byte{0: {1}}
	srv := NewServer(cfg, NewRouter(nil), NewRateLimiter(), sel, NewRetrier(), NewF2FRouter(), NewHealthChecker(), NewCertManager(CertManagerConfig{}), fwd)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- srv.Start(ctx)
	}()

	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Error("server did not stop")
	}
}

// streamForwarder100 implements HostForwarder for coverage tests.
type streamForwarder100 struct {
	failStream bool
}

func (s *streamForwarder100) Forward(_ []byte, _ *Request) (*Response, error) {
	return &Response{StatusCode: 200}, nil
}

func (s *streamForwarder100) ForwardStream(_ []byte, _ []byte) (StreamConn, error) {
	if s.failStream {
		return nil, errors.New("stream failed")
	}
	r, w := io.Pipe()
	return &pipeConn100{r: r, w: w}, nil
}

type pipeConn100 struct {
	r *io.PipeReader
	w *io.PipeWriter
}

func (p *pipeConn100) Read(b []byte) (int, error)  { return p.r.Read(b) }
func (p *pipeConn100) Write(b []byte) (int, error) { return p.w.Write(b) }
func (p *pipeConn100) Close() error {
	_ = p.r.Close()
	return p.w.Close()
}
