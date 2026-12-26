package internal

import (
	"encoding/binary"
	"net"
	"testing"

	framepb "github.com/asymmetric-effort/zombie/proto/frame"
	"google.golang.org/protobuf/proto"
)

// TestReadFrameWriteFrame verifies the length-prefixed framing over a real socket pair.
func TestReadFrameWriteFrame(t *testing.T) {
	a, b := socketPair(t)
	defer a.Close()
	defer b.Close()

	payload := []byte("hello world")
	done := make(chan error, 1)

	go func() {
		done <- WriteFrame(a, payload)
	}()

	got, err := ReadFrame(b)
	if err != nil {
		t.Fatalf("ReadFrame error: %v", err)
	}
	if string(got) != string(payload) {
		t.Errorf("expected %q, got %q", payload, got)
	}

	if err := <-done; err != nil {
		t.Fatalf("WriteFrame error: %v", err)
	}
}

// TestReadFrameEOF verifies that ReadFrame returns an error when the connection is closed.
func TestReadFrameEOF(t *testing.T) {
	a, b := socketPair(t)
	a.Close()

	_, err := ReadFrame(b)
	if err == nil {
		t.Fatal("expected error from ReadFrame on closed socket")
	}
}

// TestReadFrameShortLength verifies that ReadFrame returns an error on truncated length prefix.
func TestReadFrameShortLength(t *testing.T) {
	a, b := socketPair(t)
	defer b.Close()

	// net.Pipe is synchronous, so write in a goroutine and close after.
	go func() {
		_, _ = a.Write([]byte{0, 0})
		a.Close()
	}()

	_, err := ReadFrame(b)
	if err == nil {
		t.Fatal("expected error from ReadFrame on short length prefix")
	}
}

// TestReadFrameShortPayload verifies that ReadFrame returns an error on truncated payload.
func TestReadFrameShortPayload(t *testing.T) {
	a, b := socketPair(t)
	defer b.Close()

	// Write a length prefix claiming 100 bytes, but only send 5, then close.
	go func() {
		lenBuf := make([]byte, 4)
		binary.BigEndian.PutUint32(lenBuf, 100)
		_, _ = a.Write(lenBuf)
		_, _ = a.Write([]byte("short"))
		a.Close()
	}()

	_, err := ReadFrame(b)
	if err == nil {
		t.Fatal("expected error from ReadFrame on short payload")
	}
}

// TestWriteFrameProtoRoundTrip verifies writing and reading a full protobuf frame.
func TestWriteFrameProtoRoundTrip(t *testing.T) {
	a, b := socketPair(t)
	defer a.Close()
	defer b.Close()

	f := &framepb.Frame{
		Type:       framepb.FrameType_FRAME_TYPE_REQUEST,
		MessageId:  []byte("msg-1"),
		Data:       []byte("request body"),
		ChunkTotal: 1,
		FinalChunk: true,
	}
	frameBytes, err := proto.Marshal(f)
	if err != nil {
		t.Fatalf("proto.Marshal error: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- WriteFrame(a, frameBytes)
	}()

	got, err := ReadFrame(b)
	if err != nil {
		t.Fatalf("ReadFrame error: %v", err)
	}

	var decoded framepb.Frame
	if err := proto.Unmarshal(got, &decoded); err != nil {
		t.Fatalf("proto.Unmarshal error: %v", err)
	}

	if decoded.Type != framepb.FrameType_FRAME_TYPE_REQUEST {
		t.Errorf("expected REQUEST, got %v", decoded.Type)
	}
	if string(decoded.MessageId) != "msg-1" {
		t.Errorf("expected msg-1, got %q", decoded.MessageId)
	}
	if string(decoded.Data) != "request body" {
		t.Errorf("expected 'request body', got %q", decoded.Data)
	}

	if err := <-done; err != nil {
		t.Fatalf("WriteFrame error: %v", err)
	}
}

// TestMultipleFrames verifies reading and writing multiple frames in sequence.
func TestMultipleFrames(t *testing.T) {
	a, b := socketPair(t)
	defer a.Close()
	defer b.Close()

	messages := [][]byte{
		[]byte("first"),
		[]byte("second"),
		[]byte("third"),
	}

	done := make(chan error, 1)
	go func() {
		for _, msg := range messages {
			if err := WriteFrame(a, msg); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()

	for _, expected := range messages {
		got, err := ReadFrame(b)
		if err != nil {
			t.Fatalf("ReadFrame error: %v", err)
		}
		if string(got) != string(expected) {
			t.Errorf("expected %q, got %q", expected, got)
		}
	}

	if err := <-done; err != nil {
		t.Fatalf("WriteFrame error: %v", err)
	}
}

// TestWriteFrameEmptyPayload verifies that an empty payload is handled correctly.
func TestWriteFrameEmptyPayload(t *testing.T) {
	a, b := socketPair(t)
	defer a.Close()
	defer b.Close()

	done := make(chan error, 1)
	go func() {
		done <- WriteFrame(a, []byte{})
	}()

	got, err := ReadFrame(b)
	if err != nil {
		t.Fatalf("ReadFrame error: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("expected empty payload, got %d bytes", len(got))
	}

	if err := <-done; err != nil {
		t.Fatalf("WriteFrame error: %v", err)
	}
}

// socketPair creates a connected pair of in-memory connections.
func socketPair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()
	a, b := net.Pipe()
	return a, b
}
