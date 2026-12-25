package edge

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"
)

func (s *Server) serveTCP(ctx context.Context, port int, funcID [16]byte) error {
	addr := fmt.Sprintf(":%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("rawtcp: listen %s: %w", addr, err)
	}
	s.mu.Lock()
	s.tcpLns[port] = ln
	s.mu.Unlock()
	go func() { <-ctx.Done(); _ = ln.Close() }()
	for {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			select {
			case <-ctx.Done():
				return nil
			default:
				continue
			}
		}
		go s.handleTCPConn(ctx, conn, funcID)
	}
}

func (s *Server) handleTCPConn(ctx context.Context, conn net.Conn, funcID [16]byte) {
	failed := true
	defer func() {
		if failed {
			// Send RST on failure (not FIN).
			if tc, ok := conn.(*net.TCPConn); ok {
				_ = tc.SetLinger(0)
			}
		}
		_ = conn.Close()
	}()
	hostID, err := s.selector.Select(funcID)
	if err != nil {
		return
	}
	backend, streamErr := s.forwarder.ForwardStream(hostID, funcID[:])
	if streamErr != nil {
		return
	}
	defer func() { _ = backend.Close() }()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _, _ = io.Copy(writerOnly{backend}, conn) }()
	go func() { defer wg.Done(); _, _ = io.Copy(conn, readerOnly{backend}) }()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
		failed = false // Normal close sends FIN.
	case <-ctx.Done():
	}
}

// TCPProxy handles raw TCP proxying for a single connection.
type TCPProxy struct {
	funcID    [16]byte
	hostID    []byte
	selector  *Selector
	forwarder HostForwarder
}

// NewTCPProxy creates a TCPProxy for the given function.
func NewTCPProxy(funcID [16]byte, selector *Selector, forwarder HostForwarder) *TCPProxy {
	return &TCPProxy{funcID: funcID, selector: selector, forwarder: forwarder}
}

// Proxy handles a single TCP connection.
func (tp *TCPProxy) Proxy(ctx context.Context, conn net.Conn) error {
	defer func() { _ = conn.Close() }()
	hostID, err := tp.selector.Select(tp.funcID)
	if err != nil {
		return fmt.Errorf("rawtcp: no host: %w", err)
	}
	tp.hostID = hostID
	backend, streamErr := tp.forwarder.ForwardStream(hostID, tp.funcID[:])
	if streamErr != nil {
		return fmt.Errorf("rawtcp: stream: %w", streamErr)
	}
	defer func() { _ = backend.Close() }()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _, _ = io.Copy(writerOnly{backend}, conn) }()
	go func() { defer wg.Done(); _, _ = io.Copy(conn, readerOnly{backend}) }()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type writerOnly struct{ io.Writer }
type readerOnly struct{ io.Reader }
