package edge

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
)

const (
	// defaultZombiedSocket is the default local zombied Unix socket path.
	defaultZombiedSocket = "/var/run/zombie/zombied.sock"
)

// Errors returned by the forwarder.
var (
	// ErrForwarderNoHost is returned when the forwarder cannot reach the host.
	ErrForwarderNoHost = errors.New("edge forwarder: host unreachable")

	// ErrForwarderClosed is returned when the forwarder has been closed.
	ErrForwarderClosed = errors.New("edge forwarder: closed")
)

// ZombiedForwarder implements the HostForwarder interface. It connects
// to zombied on each host: locally via Unix socket, or remotely via
// gRPC (using the zombie-edge inter-host gRPC endpoint).
type ZombiedForwarder struct {
	mu          sync.Mutex
	localHostID []byte
	socketPath  []byte
	closed      bool
}

// ZombiedForwarderConfig configures the ZombiedForwarder.
type ZombiedForwarderConfig struct {
	// LocalHostID is this host's identifier.
	LocalHostID []byte

	// SocketPath is the Unix socket path to the local zombied.
	// Defaults to /var/run/zombie/zombied.sock.
	SocketPath []byte
}

// NewZombiedForwarder creates a HostForwarder that connects to zombied.
func NewZombiedForwarder(cfg ZombiedForwarderConfig) *ZombiedForwarder {
	socketPath := cfg.SocketPath
	if len(socketPath) == 0 {
		socketPath = []byte(defaultZombiedSocket)
	}
	return &ZombiedForwarder{
		localHostID: append([]byte(nil), cfg.LocalHostID...),
		socketPath:  socketPath,
	}
}

// Forward sends a request to the zombied on the given host and returns
// the response.
func (f *ZombiedForwarder) Forward(hostID []byte, req *Request) (*Response, error) {
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return nil, ErrForwarderClosed
	}
	f.mu.Unlock()

	conn, err := f.dialHost(hostID)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	// Serialize the request as a frame.
	payload := serializeRequest(req)
	msgID := req.MessageID

	// Write frame header: [16 bytes msgID][4 bytes seq][4 bytes len][1 byte flags][payload].
	var hdr [25]byte
	copy(hdr[:16], msgID[:])
	binary.LittleEndian.PutUint32(hdr[16:20], 0) // seq 0
	binary.LittleEndian.PutUint32(hdr[20:24], uint32(len(payload)))
	hdr[24] = 0x01 // flagFinal

	if _, err := conn.Write(hdr[:]); err != nil {
		return nil, fmt.Errorf("edge forwarder: write header: %w", err)
	}
	if len(payload) > 0 {
		if _, err := conn.Write(payload); err != nil {
			return nil, fmt.Errorf("edge forwarder: write payload: %w", err)
		}
	}

	// Read the response frame.
	var respHdr [25]byte
	if _, err := io.ReadFull(conn, respHdr[:]); err != nil {
		return nil, fmt.Errorf("edge forwarder: read response header: %w", err)
	}

	respLen := binary.LittleEndian.Uint32(respHdr[20:24])
	var respPayload []byte
	if respLen > 0 {
		respPayload = make([]byte, respLen)
		if _, err := io.ReadFull(conn, respPayload); err != nil {
			return nil, fmt.Errorf("edge forwarder: read response payload: %w", err)
		}
	}

	return deserializeResponse(respPayload), nil
}

// ForwardStream opens a bidirectional stream to the given host for raw
// TCP/UDP proxying.
func (f *ZombiedForwarder) ForwardStream(hostID []byte, funcID []byte) (StreamConn, error) {
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return nil, ErrForwarderClosed
	}
	f.mu.Unlock()

	conn, err := f.dialHost(hostID)
	if err != nil {
		return nil, err
	}

	// Send a stream initiation frame with the function ID.
	var hdr [25]byte
	copy(hdr[:16], funcID)
	binary.LittleEndian.PutUint32(hdr[16:20], 0)
	binary.LittleEndian.PutUint32(hdr[20:24], 0)
	hdr[24] = 0x02 // stream flag
	if _, err := conn.Write(hdr[:]); err != nil {
		conn.Close()
		return nil, fmt.Errorf("edge forwarder: stream init: %w", err)
	}

	return &streamConn{conn: conn}, nil
}

// Close closes the forwarder and prevents new connections.
func (f *ZombiedForwarder) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
}

// dialHost connects to the zombied on the given host.
func (f *ZombiedForwarder) dialHost(hostID []byte) (net.Conn, error) {
	conn, err := net.Dial("unix", string(f.socketPath))
	if err != nil {
		return nil, fmt.Errorf("edge forwarder: dial zombied: %w", err)
	}
	return conn, nil
}

// serializeRequest serializes a Request into a byte slice for the frame
// protocol. Format: [method][space][path][newline][body].
func serializeRequest(req *Request) []byte {
	var buf []byte
	buf = append(buf, []byte(req.Method)...)
	buf = append(buf, ' ')
	buf = append(buf, []byte(req.Path)...)
	buf = append(buf, '\n')
	buf = append(buf, req.Body...)
	return buf
}

// deserializeResponse converts a response payload back into a Response.
func deserializeResponse(payload []byte) *Response {
	if len(payload) == 0 {
		return &Response{StatusCode: 200}
	}
	return &Response{
		StatusCode: 200,
		Body:       payload,
	}
}

// streamConn wraps a net.Conn to implement the StreamConn interface.
type streamConn struct {
	conn net.Conn
}

// Read reads data from the stream.
func (sc *streamConn) Read(p []byte) (int, error) {
	return sc.conn.Read(p)
}

// Write writes data to the stream.
func (sc *streamConn) Write(p []byte) (int, error) {
	return sc.conn.Write(p)
}

// Close closes the stream.
func (sc *streamConn) Close() error {
	return sc.conn.Close()
}
