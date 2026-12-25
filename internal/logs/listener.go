package logs

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"

	logpb "github.com/asymmetric-effort/zombie/proto/log"
	"google.golang.org/protobuf/proto"
)

// SocketConfig describes one Unix socket the listener should create.
type SocketConfig struct {
	// Path is the filesystem path of the Unix domain socket.
	Path []byte

	// RatePerSecond is the maximum number of log records accepted per
	// second on this socket.
	RatePerSecond float64

	// Burst is the maximum burst size for rate limiting.
	Burst int
}

// Listener accepts connections on Unix domain sockets and decodes
// protobuf LogWrapper messages. Each socket has its own rate limiter.
type Listener struct {
	mu        sync.Mutex
	listeners []net.Listener
	configs   []SocketConfig
	limiters  []*RateLimiter
	pipeline  *Pipeline
	metrics   *Metrics
	wg        sync.WaitGroup
	done      chan struct{}
}

// NewListener creates a Listener that will accept connections on the
// specified sockets. Call Start to begin listening.
func NewListener(configs []SocketConfig, pipeline *Pipeline, metrics *Metrics) *Listener {
	limiters := make([]*RateLimiter, len(configs))
	for i, c := range configs {
		limiters[i] = NewRateLimiter(c.RatePerSecond, c.Burst)
	}
	return &Listener{
		configs:  configs,
		limiters: limiters,
		pipeline: pipeline,
		metrics:  metrics,
		done:     make(chan struct{}),
	}
}

// Start creates the Unix sockets and begins accepting connections.
func (l *Listener) Start() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	for i, cfg := range l.configs {
		// Remove any stale socket file.
		_ = os.Remove(string(cfg.Path))

		ln, err := net.Listen("unix", string(cfg.Path))
		if err != nil {
			// Clean up already-opened listeners.
			for _, prev := range l.listeners {
				_ = prev.Close()
			}
			l.listeners = nil
			return fmt.Errorf("listen %s: %w", string(cfg.Path), err)
		}
		l.listeners = append(l.listeners, ln)

		idx := i
		l.wg.Add(1)
		go l.acceptLoop(ln, l.limiters[idx])
	}
	return nil
}

// Stop closes all listeners and waits for goroutines to finish.
func (l *Listener) Stop() {
	close(l.done)
	l.mu.Lock()
	for _, ln := range l.listeners {
		_ = ln.Close()
	}
	l.mu.Unlock()
	l.wg.Wait()
}

func (l *Listener) acceptLoop(ln net.Listener, rl *RateLimiter) {
	defer l.wg.Done()
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-l.done:
				return
			default:
				continue
			}
		}
		l.wg.Add(1)
		go l.handleConn(conn, rl)
	}
}

func (l *Listener) handleConn(conn net.Conn, rl *RateLimiter) {
	defer l.wg.Done()
	defer conn.Close()

	for {
		select {
		case <-l.done:
			return
		default:
		}

		wrapper, err := readLogWrapper(conn)
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
				return
			}
			return
		}

		records := wrapper.GetRecords()
		count := len(records)
		if count == 0 {
			continue
		}

		l.metrics.RecordsReceived.Add(int64(count))

		// Enforce: no log contains anything about encryption.
		blocked := SanitizeLogRecords(records)
		if blocked > 0 {
			l.metrics.RecordsSanitized.Add(int64(blocked))
		}

		if !rl.AllowN(count) {
			l.metrics.RecordsDropped.Add(int64(count))
			continue
		}

		l.pipeline.Send(wrapper.GetLoggerName(), records)
	}
}

// readLogWrapper reads a length-prefixed protobuf LogWrapper from r.
// The wire format is: 4-byte little-endian length, then the protobuf bytes.
func readLogWrapper(r io.Reader) (*logpb.LogWrapper, error) {
	var lenBuf [4]byte
	if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
		return nil, err
	}
	msgLen := binary.LittleEndian.Uint32(lenBuf[:])
	if msgLen > 16*1024*1024 { // 16 MiB sanity limit
		return nil, fmt.Errorf("message too large: %d bytes", msgLen)
	}

	buf := make([]byte, msgLen)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}

	wrapper := &logpb.LogWrapper{}
	if err := proto.Unmarshal(buf, wrapper); err != nil {
		return nil, fmt.Errorf("unmarshal LogWrapper: %w", err)
	}
	return wrapper, nil
}

// WriteLogWrapper writes a length-prefixed protobuf LogWrapper to w.
// This is the inverse of readLogWrapper and is used by clients.
func WriteLogWrapper(w io.Writer, wrapper *logpb.LogWrapper) error {
	data, err := proto.Marshal(wrapper)
	if err != nil {
		return fmt.Errorf("marshal LogWrapper: %w", err)
	}
	var lenBuf [4]byte
	binary.LittleEndian.PutUint32(lenBuf[:], uint32(len(data)))
	if _, err := w.Write(lenBuf[:]); err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}
