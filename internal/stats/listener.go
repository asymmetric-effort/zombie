package stats

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"log"
	"net"
	"os"
	"sync"

	pb "github.com/asymmetric-effort/zombie/proto/stats"
	"google.golang.org/protobuf/proto"
)

// SocketConfig describes a Unix socket to listen on and its rate limit.
type SocketConfig struct {
	// Path is the filesystem path of the Unix socket.
	Path []byte
	// Namespace is the logical name of the function or service that sends
	// stats on this socket.
	Namespace []byte
	// RateLimit is the maximum number of messages per second for this socket.
	RateLimit float64
}

// Listener accepts connections on Unix sockets, decodes protobuf StatsMessage
// messages, and forwards them to a Router.
type Listener struct {
	mu        sync.Mutex
	sockets   []SocketConfig
	listeners []net.Listener
	conns     []net.Conn
	router    *Router
	limiters  map[string]*RateLimiter
	wg        sync.WaitGroup
	cancel    context.CancelFunc
}

// NewListener creates a Listener that sends decoded messages to the given Router.
func NewListener(sockets []SocketConfig, router *Router) *Listener {
	limiters := make(map[string]*RateLimiter, len(sockets))
	for _, sc := range sockets {
		limiters[string(sc.Path)] = NewRateLimiter(sc.RateLimit)
	}
	return &Listener{
		sockets:  sockets,
		router:   router,
		limiters: limiters,
	}
}

// Start begins listening on all configured sockets. It blocks until ctx is
// cancelled or Stop is called.
func (l *Listener) Start(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	l.cancel = cancel

	l.mu.Lock()
	l.listeners = make([]net.Listener, 0, len(l.sockets))
	for _, sc := range l.sockets {
		path := string(sc.Path)
		// Remove any stale socket file.
		_ = os.Remove(path)
		ln, err := net.Listen("unix", path)
		if err != nil {
			l.mu.Unlock()
			cancel()
			return err
		}
		l.listeners = append(l.listeners, ln)
		l.wg.Add(1)
		go l.acceptLoop(ctx, ln, sc)
	}
	l.mu.Unlock()

	<-ctx.Done()
	return ctx.Err()
}

// Stop shuts down all listeners and active connections, then waits for
// goroutines to finish.
func (l *Listener) Stop() {
	if l.cancel != nil {
		l.cancel()
	}
	l.mu.Lock()
	for _, ln := range l.listeners {
		_ = ln.Close()
	}
	for _, c := range l.conns {
		_ = c.Close()
	}
	l.conns = nil
	l.mu.Unlock()
	l.wg.Wait()
}

func (l *Listener) acceptLoop(ctx context.Context, ln net.Listener, sc SocketConfig) {
	defer l.wg.Done()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			log.Printf("stats: accept error on %s: %v", sc.Path, err)
			continue
		}
		l.wg.Add(1)
		go l.handleConn(ctx, conn, sc)
	}
}

func (l *Listener) trackConn(conn net.Conn) {
	l.mu.Lock()
	l.conns = append(l.conns, conn)
	l.mu.Unlock()
}

func (l *Listener) untrackConn(conn net.Conn) {
	l.mu.Lock()
	for i, c := range l.conns {
		if c == conn {
			l.conns = append(l.conns[:i], l.conns[i+1:]...)
			break
		}
	}
	l.mu.Unlock()
}

func (l *Listener) handleConn(ctx context.Context, conn net.Conn, sc SocketConfig) {
	defer l.wg.Done()
	l.trackConn(conn)
	defer func() {
		l.untrackConn(conn)
		_ = conn.Close()
	}()

	limiter := l.limiters[string(sc.Path)]

	for {
		if ctx.Err() != nil {
			return
		}

		msg, err := readMessage(conn)
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) || ctx.Err() != nil {
				return
			}
			log.Printf("stats: read error on %s: %v", sc.Path, err)
			return
		}

		if !limiter.Allow() {
			l.router.RecordDropped()
			continue
		}

		l.router.Route(sc.Namespace, msg)
	}
}

// readMessage reads a length-prefixed protobuf message from r.
// The wire format is: 4-byte big-endian length, then the protobuf bytes.
func readMessage(r io.Reader) (*pb.StatsMessage, error) {
	var lenBuf [4]byte
	if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
		return nil, err
	}
	msgLen := binary.BigEndian.Uint32(lenBuf[:])
	if msgLen > 1<<20 { // 1 MiB sanity limit
		return nil, errors.New("stats: message too large")
	}
	buf := make([]byte, msgLen)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	msg := &pb.StatsMessage{}
	if err := proto.Unmarshal(buf, msg); err != nil {
		return nil, err
	}
	return msg, nil
}

// writeMessage writes a length-prefixed protobuf message to w.
// Exported for testing and for clients that send stats.
func writeMessage(w io.Writer, msg *pb.StatsMessage) error {
	data, err := proto.Marshal(msg)
	if err != nil {
		return err
	}
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(data)))
	if _, err := w.Write(lenBuf[:]); err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}
