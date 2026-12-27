package edge

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"

	framepb "github.com/asymmetric-effort/zombie/proto/frame"
	"google.golang.org/protobuf/proto"
)

const (
	// defaultZombiedSocket is the default local zombied Unix socket path.
	defaultZombiedSocket = "/var/run/zombie/zombied.sock"

	// frameLenSize is the size of the length prefix (4 bytes, big-endian).
	frameLenSize = 4

	// maxFrameSize is the maximum size of an encoded frame: a payload of
	// 64 KiB and the other fields. zombied has the same limit.
	maxFrameSize = 64*1024 + 1024
)

// Errors returned by the forwarder.
var (
	// ErrForwarderNoHost is returned when the forwarder cannot reach the host.
	ErrForwarderNoHost = errors.New("edge forwarder: host unreachable")

	// ErrForwarderClosed is returned when the forwarder has been closed.
	ErrForwarderClosed = errors.New("edge forwarder: closed")

	// ErrFrameTooLarge is returned when a peer announces a frame that is
	// larger than maxFrameSize.
	ErrFrameTooLarge = errors.New("edge forwarder: frame too large")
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

// writeProtoFrame writes a length-prefixed protobuf frame to a connection.
func writeProtoFrame(conn net.Conn, f *framepb.Frame) error {
	data, err := proto.Marshal(f)
	if err != nil {
		return fmt.Errorf("marshal frame: %w", err)
	}
	lenBuf := make([]byte, frameLenSize)
	binary.BigEndian.PutUint32(lenBuf, uint32(len(data)))
	if _, err := conn.Write(lenBuf); err != nil {
		return err
	}
	_, err = conn.Write(data)
	return err
}

// readProtoFrame reads a length-prefixed protobuf frame from a connection.
func readProtoFrame(conn net.Conn) (*framepb.Frame, error) {
	lenBuf := make([]byte, frameLenSize)
	if _, err := io.ReadFull(conn, lenBuf); err != nil {
		return nil, err
	}
	length := binary.BigEndian.Uint32(lenBuf)
	if length > maxFrameSize {
		return nil, ErrFrameTooLarge
	}
	data := make([]byte, length)
	if _, err := io.ReadFull(conn, data); err != nil {
		return nil, err
	}
	var f framepb.Frame
	if err := proto.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("unmarshal frame: %w", err)
	}
	return &f, nil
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

	// Build a protobuf frame with the request payload.
	payload := serializeRequest(req)
	pf := &framepb.Frame{
		Type:       framepb.FrameType_FRAME_TYPE_REQUEST,
		MessageId:  req.MessageID[:],
		Data:       payload,
		ChunkTotal: 1,
		FinalChunk: true,
	}

	if err := writeProtoFrame(conn, pf); err != nil {
		return nil, fmt.Errorf("edge forwarder: write: %w", err)
	}

	// Read the response frame.
	respFrame, err := readProtoFrame(conn)
	if err != nil {
		return nil, fmt.Errorf("edge forwarder: read: %w", err)
	}

	return deserializeResponse(respFrame.Data), nil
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
	pf := &framepb.Frame{
		Type:       framepb.FrameType_FRAME_TYPE_REQUEST,
		MessageId:  funcID,
		FinalChunk: false, // stream, not single request
	}

	if err := writeProtoFrame(conn, pf); err != nil {
		conn.Close()
		return nil, fmt.Errorf("edge forwarder: stream init: %w", err)
	}

	return &streamConn{conn: conn}, nil
}

// dialHost connects to zombied on the given host. For the local host,
// it uses the Unix socket. For remote hosts, it would use gRPC but
// currently only local forwarding is implemented.
func (f *ZombiedForwarder) dialHost(hostID []byte) (net.Conn, error) {
	// For now, always use the local socket. Remote forwarding will
	// go through the zombie-edge gRPC Forward RPC on the target host.
	conn, err := net.Dial("unix", string(f.socketPath))
	if err != nil {
		return nil, fmt.Errorf("edge forwarder: dial zombied: %w", err)
	}
	return conn, nil
}

// Close shuts down the forwarder.
func (f *ZombiedForwarder) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
}

// serializeRequest converts a Request to a byte payload for the frame.
// Format: [16B functionID][method\n][path\n][host\n][body]
func serializeRequest(req *Request) []byte {
	var buf []byte
	buf = append(buf, req.FunctionID[:]...)
	buf = append(buf, []byte(req.Method)...)
	buf = append(buf, '\n')
	buf = append(buf, []byte(req.Path)...)
	buf = append(buf, '\n')
	buf = append(buf, []byte(req.Host)...)
	buf = append(buf, '\n')
	// Headers as key: value\n pairs, terminated by empty line
	for k, vals := range req.Headers {
		for _, v := range vals {
			buf = append(buf, []byte(k+": "+v)...)
			buf = append(buf, '\n')
		}
	}
	buf = append(buf, '\n')
	buf = append(buf, req.Body...)
	return buf
}

// deserializeResponse converts a byte payload from a frame to a Response.
func deserializeResponse(data []byte) *Response {
	if len(data) == 0 {
		return &Response{StatusCode: 200}
	}
	// For now, the response body is the entire payload.
	// A more complete implementation would parse status code and headers.
	return &Response{
		StatusCode: 200,
		Body:       data,
	}
}

// streamConn wraps a net.Conn for bidirectional streaming.
type streamConn struct {
	conn net.Conn
}

func (s *streamConn) Read(p []byte) (int, error)  { return s.conn.Read(p) }
func (s *streamConn) Write(p []byte) (int, error) { return s.conn.Write(p) }
func (s *streamConn) Close() error                { return s.conn.Close() }
