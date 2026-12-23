package internal

import (
	"context"
	"io"
)

// Conn represents a connection to zombied via Unix sockets.
// This is a placeholder: real socket I/O depends on zombied providing the sockets.
type Conn struct {
	ctx    context.Context
	cancel context.CancelFunc
	in     <-chan []byte
	out    chan<- []byte
}

// Start creates goroutines that move data between Unix sockets and Go channels.
// This is a placeholder implementation that works with in-process channels for testing.
// Real socket I/O will be wired when zombied provides the actual sockets.
func Start(ctx context.Context, in <-chan []byte, out chan<- []byte) *Conn {
	connCtx, cancel := context.WithCancel(ctx)
	c := &Conn{
		ctx:    connCtx,
		cancel: cancel,
		in:     in,
		out:    out,
	}
	return c
}

// SendAndClose sends the final error (or nil for success) and closes the connection.
// For non-panic errors, it sends the error message on the out channel.
// A panic is not sent — zombied handles it as a crash.
func (c *Conn) SendAndClose(err error) {
	if err != nil {
		// Send error response on the out channel (best effort).
		select {
		case c.out <- []byte(err.Error()):
		default:
		}
	}
	c.cancel()
}

// ReadFromSocket reads data from the inbound socket (placeholder).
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

// WriteToSocket writes data to the outbound socket (placeholder).
func (c *Conn) WriteToSocket(data []byte) error {
	select {
	case <-c.ctx.Done():
		return c.ctx.Err()
	case c.out <- data:
		return nil
	}
}
