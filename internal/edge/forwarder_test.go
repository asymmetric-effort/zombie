package edge

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	framepb "github.com/asymmetric-effort/zombie/proto/frame"
	"google.golang.org/protobuf/proto"
)

// forwarderDeadline is the time after which a test stops waiting.
const forwarderDeadline = 10 * time.Second

// startZombied listens on a Unix socket in place of zombied, and calls serve
// with the first connection. It returns a forwarder to that socket.
func startZombied(t *testing.T, serve func(net.Conn)) *ZombiedForwarder {
	t.Helper()
	// The path of t.TempDir is too long for a Unix socket on some systems.
	dir, err := os.MkdirTemp("", "z")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "zombied.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(forwarderDeadline))
		serve(conn)
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		<-done
		_ = os.RemoveAll(dir)
	})
	return NewZombiedForwarder(ZombiedForwarderConfig{SocketPath: []byte(path)})
}

// testRequest returns a request with a value in each field that is forwarded.
func testRequest() *Request {
	return &Request{
		MessageID:  [16]byte{1, 2, 3},
		FunctionID: [16]byte([]byte("function-0000001")),
		Method:     "POST",
		Path:       "/orders",
		Host:       "shop.example.com",
		Headers:    map[string][]string{"Accept": {"text/html", "text/plain"}},
		Body:       []byte("line 1\n\nline 2"),
	}
}

// TestForwarderForward verifies that zombied receives the complete request, and
// that the caller receives the body of the response.
func TestForwarderForward(t *testing.T) {
	received := make(chan *framepb.Frame, 1)
	forwarder := startZombied(t, func(conn net.Conn) {
		frame, err := readProtoFrame(conn)
		if err != nil {
			t.Errorf("zombied: read: %v", err)
			close(received)
			return
		}
		received <- frame
		if err := writeProtoFrame(conn, &framepb.Frame{MessageId: frame.MessageId, Data: []byte("answer")}); err != nil {
			t.Errorf("zombied: write: %v", err)
		}
	})
	request := testRequest()
	response, err := forwarder.Forward([]byte("host"), request)
	if err != nil {
		t.Fatalf("Forward() = %v", err)
	}
	if string(response.Body) != "answer" {
		t.Errorf("body = %q, want %q", response.Body, "answer")
	}
	frame := <-received
	if frame == nil {
		t.Fatal("zombied received no frame")
	}
	if frame.Type != framepb.FrameType_FRAME_TYPE_REQUEST || !frame.FinalChunk || frame.ChunkTotal != 1 {
		t.Errorf("frame = %v, want one complete request", frame)
	}
	if !bytes.Equal(frame.MessageId, request.MessageID[:]) {
		t.Errorf("message ID = %x, want %x", frame.MessageId, request.MessageID)
	}
	want := "function-0000001POST\n/orders\nshop.example.com\nAccept: text/html\nAccept: text/plain\n\nline 1\n\nline 2"
	if string(frame.Data) != want {
		t.Errorf("payload = %q, want %q", frame.Data, want)
	}
}

// TestForwarderEmptyResponse verifies that an empty frame is a response without
// a body.
func TestForwarderEmptyResponse(t *testing.T) {
	forwarder := startZombied(t, func(conn net.Conn) {
		if _, err := readProtoFrame(conn); err != nil {
			t.Errorf("zombied: read: %v", err)
		}
		if err := writeProtoFrame(conn, &framepb.Frame{}); err != nil {
			t.Errorf("zombied: write: %v", err)
		}
	})
	response, err := forwarder.Forward(nil, testRequest())
	if err != nil {
		t.Fatalf("Forward() = %v", err)
	}
	if len(response.Body) != 0 {
		t.Errorf("body = %q, want none", response.Body)
	}
}

// TestForwarderBadResponse verifies that Forward fails if zombied does not
// return a valid frame.
func TestForwarderBadResponse(t *testing.T) {
	// A peer must not be able to make zombie-edge allocate 4 GiB.
	huge := binary.BigEndian.AppendUint32(nil, 1<<32-1)
	tests := []struct {
		name string
		raw  []byte
		want error
	}{
		{"no response", nil, io.EOF},
		{"short length", []byte{0, 0}, io.ErrUnexpectedEOF},
		{"short frame", []byte{0, 0, 0, 9, 1}, io.ErrUnexpectedEOF},
		{"frame too large", huge, ErrFrameTooLarge},
		{"not protobuf", []byte{0, 0, 0, 1, 0xff}, proto.Error},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			forwarder := startZombied(t, func(conn net.Conn) {
				if _, err := readProtoFrame(conn); err != nil {
					t.Errorf("zombied: read: %v", err)
				}
				_, _ = conn.Write(tt.raw)
			})
			response, err := forwarder.Forward(nil, testRequest())
			if !errors.Is(err, tt.want) {
				t.Errorf("Forward() = %v, %v, want error %v", response, err, tt.want)
			}
		})
	}
}

// TestForwarderFrameLimit verifies that a frame of the maximum size is accepted.
func TestForwarderFrameLimit(t *testing.T) {
	body := bytes.Repeat([]byte("x"), 64*1024)
	forwarder := startZombied(t, func(conn net.Conn) {
		if _, err := readProtoFrame(conn); err != nil {
			t.Errorf("zombied: read: %v", err)
		}
		if err := writeProtoFrame(conn, &framepb.Frame{MessageId: make([]byte, 16), Data: body}); err != nil {
			t.Errorf("zombied: write: %v", err)
		}
	})
	response, err := forwarder.Forward(nil, testRequest())
	if err != nil {
		t.Fatalf("Forward() = %v", err)
	}
	if !bytes.Equal(response.Body, body) {
		t.Errorf("body has %d bytes, want %d", len(response.Body), len(body))
	}
}

// TestForwarderStream verifies that a stream starts with the identifier of the
// function, and then moves data in both directions.
func TestForwarderStream(t *testing.T) {
	forwarder := startZombied(t, func(conn net.Conn) {
		frame, err := readProtoFrame(conn)
		if err != nil {
			t.Errorf("zombied: read: %v", err)
			return
		}
		if string(frame.MessageId) != "function-0000001" || frame.FinalChunk {
			t.Errorf("first frame = %v, want the start of a stream", frame)
		}
		_, _ = io.Copy(conn, conn)
	})
	stream, err := forwarder.ForwardStream(nil, []byte("function-0000001"))
	if err != nil {
		t.Fatalf("ForwardStream() = %v", err)
	}
	if _, err := stream.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	answer := make([]byte, 4)
	if _, err := io.ReadFull(stream, answer); err != nil || string(answer) != "ping" {
		t.Errorf("read %q, %v, want %q", answer, err, "ping")
	}
	if err := stream.Close(); err != nil {
		t.Errorf("Close() = %v", err)
	}
	if _, err := stream.Write([]byte("ping")); !errors.Is(err, net.ErrClosed) {
		t.Errorf("write after Close = %v, want net.ErrClosed", err)
	}
}

// TestForwarderNoZombied verifies the error if zombied does not listen.
func TestForwarderNoZombied(t *testing.T) {
	path := filepath.Join(t.TempDir(), "none.sock")
	forwarder := NewZombiedForwarder(ZombiedForwarderConfig{SocketPath: []byte(path)})
	if _, err := forwarder.Forward(nil, testRequest()); err == nil {
		t.Error("Forward() succeeded")
	}
	if _, err := forwarder.ForwardStream(nil, nil); err == nil {
		t.Error("ForwardStream() succeeded")
	}
}

// TestForwarderClosed verifies that a closed forwarder forwards nothing.
func TestForwarderClosed(t *testing.T) {
	forwarder := NewZombiedForwarder(ZombiedForwarderConfig{})
	if string(forwarder.socketPath) != defaultZombiedSocket {
		t.Errorf("socket path = %q, want the default", forwarder.socketPath)
	}
	forwarder.Close()
	if _, err := forwarder.Forward(nil, testRequest()); !errors.Is(err, ErrForwarderClosed) {
		t.Errorf("Forward() = %v, want ErrForwarderClosed", err)
	}
	if _, err := forwarder.ForwardStream(nil, nil); !errors.Is(err, ErrForwarderClosed) {
		t.Errorf("ForwardStream() = %v, want ErrForwarderClosed", err)
	}
}

// TestWriteProtoFrameErrors verifies that writeProtoFrame reports a closed
// connection, before and after the length.
func TestWriteProtoFrameErrors(t *testing.T) {
	near, far := net.Pipe()
	defer near.Close()
	go func() {
		_, _ = io.ReadFull(far, make([]byte, frameLenSize))
		_ = far.Close()
	}()
	for _, when := range []string{"after the length", "before the length"} {
		if err := writeProtoFrame(near, &framepb.Frame{Data: []byte("data")}); !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("connection closed %s: %v, want io.ErrClosedPipe", when, err)
		}
	}
}
