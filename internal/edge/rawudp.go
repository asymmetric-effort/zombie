package edge

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"
)

const defaultUDPIdleTimeout = 60 * time.Second
const defaultUDPBufSize = 65535

type udpSession struct {
	mu         sync.Mutex
	clientAddr *net.UDPAddr
	hostID     []byte
	funcID     [16]byte
	backend    StreamConn
	lastActive time.Time
	closed     bool
}

func (s *udpSession) touch() { s.mu.Lock(); s.lastActive = time.Now(); s.mu.Unlock() }

func (s *udpSession) isIdle(timeout time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.lastActive) > timeout
}

func (s *udpSession) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed && s.backend != nil {
		_ = s.backend.Close()
		s.closed = true
	}
}

// UDPSessionTable tracks active UDP sessions keyed by client address.
type UDPSessionTable struct {
	mu          sync.Mutex
	sessions    map[string]*udpSession
	idleTimeout time.Duration
}

// NewUDPSessionTable creates a session table with the given idle timeout.
func NewUDPSessionTable(idleTimeout time.Duration) *UDPSessionTable {
	return &UDPSessionTable{sessions: make(map[string]*udpSession), idleTimeout: idleTimeout}
}

// GetOrCreate returns an existing session or creates a new one.
func (t *UDPSessionTable) GetOrCreate(addr *net.UDPAddr, funcID [16]byte) (*udpSession, bool) {
	key := addr.String()
	t.mu.Lock()
	defer t.mu.Unlock()
	if sess, ok := t.sessions[key]; ok {
		sess.touch()
		return sess, false
	}
	sess := &udpSession{clientAddr: addr, funcID: funcID, lastActive: time.Now()}
	t.sessions[key] = sess
	return sess, true
}

// Remove removes a session from the table.
func (t *UDPSessionTable) Remove(addr string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if sess, ok := t.sessions[addr]; ok {
		sess.close()
		delete(t.sessions, addr)
	}
}

// ExpireIdle removes idle sessions.
func (t *UDPSessionTable) ExpireIdle() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	removed := 0
	for key, sess := range t.sessions {
		if sess.isIdle(t.idleTimeout) {
			sess.close()
			delete(t.sessions, key)
			removed++
		}
	}
	return removed
}

// Count returns the number of active sessions.
func (t *UDPSessionTable) Count() int { t.mu.Lock(); defer t.mu.Unlock(); return len(t.sessions) }

// CloseAll closes all sessions.
func (t *UDPSessionTable) CloseAll() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for key, sess := range t.sessions {
		sess.close()
		delete(t.sessions, key)
	}
}

func (s *Server) serveUDP(ctx context.Context, port int, funcID [16]byte) error {
	addr := fmt.Sprintf(":%d", port)
	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return fmt.Errorf("rawudp: resolve %s: %w", addr, err)
	}
	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return fmt.Errorf("rawudp: listen %s: %w", addr, err)
	}
	s.mu.Lock()
	s.udpConns[port] = conn
	s.mu.Unlock()
	sessions := NewUDPSessionTable(defaultUDPIdleTimeout)
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				sessions.CloseAll()
				return
			case <-ticker.C:
				sessions.ExpireIdle()
			}
		}
	}()
	go func() { <-ctx.Done(); _ = conn.Close() }()
	buf := make([]byte, defaultUDPBufSize)
	for {
		n, clientAddr, readErr := conn.ReadFromUDP(buf)
		if readErr != nil {
			select {
			case <-ctx.Done():
				return nil
			default:
				continue
			}
		}
		data := make([]byte, n)
		copy(data, buf[:n])
		sess, isNew := sessions.GetOrCreate(clientAddr, funcID)
		if isNew {
			hostID, selectErr := s.selector.Select(funcID)
			if selectErr != nil {
				sessions.Remove(clientAddr.String())
				continue
			}
			sess.hostID = hostID
			backend, streamErr := s.forwarder.ForwardStream(hostID, funcID[:])
			if streamErr != nil {
				sessions.Remove(clientAddr.String())
				continue
			}
			sess.backend = backend
			go s.udpBackendReader(ctx, conn, sess, sessions)
		}
		if sess.backend != nil {
			_, _ = sess.backend.Write(data)
		}
	}
}

func (s *Server) udpBackendReader(ctx context.Context, conn *net.UDPConn, sess *udpSession, sessions *UDPSessionTable) {
	buf := make([]byte, defaultUDPBufSize)
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		n, err := sess.backend.Read(buf)
		if err != nil {
			sessions.Remove(sess.clientAddr.String())
			return
		}
		if n > 0 {
			sess.touch()
			_, _ = conn.WriteToUDP(buf[:n], sess.clientAddr)
		}
	}
}
