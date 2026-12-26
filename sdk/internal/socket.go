package internal

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"os"
	"sync"

	framepb "github.com/asymmetric-effort/zombie/proto/frame"
	"google.golang.org/protobuf/proto"
)

const (
	// File descriptor numbers passed by zombied per OCI convention.
	fdInbound  = 3
	fdOutbound = 4
	fdLogs     = 5
	fdStats    = 6
	fdCfg      = 7

	// frameLenSize is the number of bytes for the length prefix.
	frameLenSize = 4
)

// Conn represents a connection to zombied via Unix sockets.
// When file descriptors are available, it uses real socket I/O.
// Otherwise it falls back to in-process channels for testing.
type Conn struct {
	ctx    context.Context
	cancel context.CancelFunc
	in     <-chan []byte
	out    chan<- []byte

	// socketMode indicates whether real sockets are in use.
	socketMode bool

	// inConn is the inbound Unix socket connection.
	inConn net.Conn

	// outConn is the outbound Unix socket connection.
	outConn net.Conn

	// LogsConn is the logs Unix socket connection.
	LogsConn net.Conn

	// StatsConn is the stats Unix socket connection.
	StatsConn net.Conn

	// CfgConn is the cfg Unix socket connection.
	CfgConn net.Conn

	// CfgMu serialises request/response pairs on the cfg socket.
	CfgMu sync.Mutex
}

// Start creates goroutines that move data between Unix sockets and Go channels.
// If file descriptors 3-7 are available, it opens real Unix sockets and bridges
// them to the channels. Otherwise it falls back to the provided channels for testing.
func Start(ctx context.Context, in <-chan []byte, out chan<- []byte) *Conn {
	connCtx, cancel := context.WithCancel(ctx)
	c := &Conn{
		ctx:    connCtx,
		cancel: cancel,
		in:     in,
		out:    out,
	}

	// Try to open file descriptors from zombied.
	inConn, outConn, logsConn, statsConn, cfgConn, ok := openSocketFDs()
	if ok {
		c.socketMode = true
		c.inConn = inConn
		c.outConn = outConn
		c.LogsConn = logsConn
		c.StatsConn = statsConn
		c.CfgConn = cfgConn

		// Bridge inbound socket to channel.
		go c.readLoop()

		// Bridge channel to outbound socket.
		go c.writeLoop()
	}

	return c
}

// openSocketFDs attempts to open file descriptors 3-7 as Unix socket connections.
// Returns all five connections and true if successful, or nils and false if not.
func openSocketFDs() (inConn, outConn, logsConn, statsConn, cfgConn net.Conn, ok bool) {
	names := []string{"inbound", "outbound", "logs", "stats", "cfg"}
	fds := []uintptr{fdInbound, fdOutbound, fdLogs, fdStats, fdCfg}
	conns := make([]net.Conn, len(fds))

	for i, fd := range fds {
		f := os.NewFile(fd, names[i])
		if f == nil {
			// FD not available; close any already-opened connections.
			for j := 0; j < i; j++ {
				conns[j].Close()
			}
			return nil, nil, nil, nil, nil, false
		}

		conn, err := net.FileConn(f)
		f.Close() // FileConn dups the fd, so close the File.
		if err != nil {
			for j := 0; j < i; j++ {
				conns[j].Close()
			}
			return nil, nil, nil, nil, nil, false
		}
		conns[i] = conn
	}

	return conns[0], conns[1], conns[2], conns[3], conns[4], true
}

// readLoop reads length-prefixed protobuf frames from the inbound socket
// and sends the frame data on the out channel.
func (c *Conn) readLoop() {
	for {
		select {
		case <-c.ctx.Done():
			return
		default:
		}

		data, err := ReadFrame(c.inConn)
		if err != nil {
			return
		}

		// Deserialise the frame and extract the payload.
		var f framepb.Frame
		if err := proto.Unmarshal(data, &f); err != nil {
			continue
		}

		select {
		case <-c.ctx.Done():
			return
		case c.out <- f.Data:
		}
	}
}

// writeLoop reads from the in channel and writes length-prefixed protobuf
// frames to the outbound socket.
func (c *Conn) writeLoop() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case data, ok := <-c.in:
			if !ok {
				return
			}
			f := &framepb.Frame{
				Type:       framepb.FrameType_FRAME_TYPE_RESPONSE,
				Data:       data,
				ChunkTotal: 1,
				FinalChunk: true,
			}
			frameBytes, err := proto.Marshal(f)
			if err != nil {
				continue
			}
			if err := WriteFrame(c.outConn, frameBytes); err != nil {
				return
			}
		}
	}
}

// SendAndClose sends the final error (or nil for success) and closes the connection.
// For non-panic errors, it sends the error message on the out channel.
// A panic is not sent -- zombied handles it as a crash.
func (c *Conn) SendAndClose(err error) {
	if err != nil {
		// Send error response on the out channel (best effort).
		select {
		case c.out <- []byte(err.Error()):
		default:
		}
	}
	c.cancel()

	if c.socketMode {
		if c.inConn != nil {
			c.inConn.Close()
		}
		if c.outConn != nil {
			c.outConn.Close()
		}
		if c.LogsConn != nil {
			c.LogsConn.Close()
		}
		if c.StatsConn != nil {
			c.StatsConn.Close()
		}
		if c.CfgConn != nil {
			c.CfgConn.Close()
		}
	}
}

// ReadFromSocket reads data from the inbound socket (or channel in test mode).
// Returns io.EOF when the context is cancelled or the channel is closed.
func (c *Conn) ReadFromSocket() ([]byte, error) {
	select {
	case <-c.ctx.Done():
		return nil, io.EOF
	case data, ok := <-c.in:
		if !ok {
			return nil, io.EOF
		}
		return data, nil
	}
}

// WriteToSocket writes data to the outbound socket (or channel in test mode).
func (c *Conn) WriteToSocket(data []byte) error {
	select {
	case <-c.ctx.Done():
		return c.ctx.Err()
	case c.out <- data:
		return nil
	}
}

// ReadFrame reads a length-prefixed protobuf frame from a connection.
// The frame format is: 4 bytes big-endian length, then that many bytes of protobuf.
func ReadFrame(conn net.Conn) ([]byte, error) {
	lenBuf := make([]byte, frameLenSize)
	if _, err := io.ReadFull(conn, lenBuf); err != nil {
		return nil, err
	}
	length := binary.BigEndian.Uint32(lenBuf)
	data := make([]byte, length)
	if _, err := io.ReadFull(conn, data); err != nil {
		return nil, err
	}
	return data, nil
}

// WriteFrame writes a length-prefixed protobuf frame to a connection.
// The frame format is: 4 bytes big-endian length, then that many bytes of protobuf.
func WriteFrame(conn net.Conn, data []byte) error {
	lenBuf := make([]byte, frameLenSize)
	binary.BigEndian.PutUint32(lenBuf, uint32(len(data)))
	if _, err := conn.Write(lenBuf); err != nil {
		return err
	}
	if len(data) > 0 {
		if _, err := conn.Write(data); err != nil {
			return err
		}
	}
	return nil
}
