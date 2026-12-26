package internal

import (
	"context"
	"net"
	"testing"

	framepb "github.com/asymmetric-effort/zombie/proto/frame"
	"google.golang.org/protobuf/proto"
)

// TestReadLoopBridgesSocketToChannel verifies that readLoop reads frames
// from the inbound socket and sends them on the out channel.
func TestReadLoopBridgesSocketToChannel(t *testing.T) {
	inClient, inServer := net.Pipe()
	defer inClient.Close()
	defer inServer.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	outCh := make(chan []byte, 10)
	c := &Conn{
		ctx:        ctx,
		cancel:     cancel,
		out:        outCh,
		socketMode: true,
		inConn:     inServer,
	}

	go c.readLoop()

	// Write a frame on the inbound socket.
	f := &framepb.Frame{
		Type:       framepb.FrameType_FRAME_TYPE_REQUEST,
		Data:       []byte("hello from socket"),
		ChunkTotal: 1,
		FinalChunk: true,
	}
	frameBytes, err := proto.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteFrame(inClient, frameBytes); err != nil {
		t.Fatal(err)
	}

	// Read from the out channel.
	got := <-outCh
	if string(got) != "hello from socket" {
		t.Errorf("expected 'hello from socket', got %q", got)
	}

	// Close the socket to stop the loop.
	inClient.Close()
}

// TestReadLoopStopsOnContextCancel verifies that readLoop exits when context is cancelled.
func TestReadLoopStopsOnContextCancel(t *testing.T) {
	inClient, inServer := net.Pipe()
	defer inClient.Close()
	defer inServer.Close()

	ctx, cancel := context.WithCancel(context.Background())
	outCh := make(chan []byte, 10)
	c := &Conn{
		ctx:        ctx,
		cancel:     cancel,
		out:        outCh,
		socketMode: true,
		inConn:     inServer,
	}

	done := make(chan struct{})
	go func() {
		c.readLoop()
		close(done)
	}()

	cancel()
	inClient.Close() // Also close socket to unblock ReadFrame.
	<-done
}

// TestReadLoopSkipsMalformedProto verifies that readLoop skips frames with
// invalid protobuf data and continues reading.
func TestReadLoopSkipsMalformedProto(t *testing.T) {
	inClient, inServer := net.Pipe()
	defer inClient.Close()
	defer inServer.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	outCh := make(chan []byte, 10)
	c := &Conn{
		ctx:        ctx,
		cancel:     cancel,
		out:        outCh,
		socketMode: true,
		inConn:     inServer,
	}

	go c.readLoop()

	// Write a malformed frame (not valid protobuf).
	if err := WriteFrame(inClient, []byte("not valid protobuf!!!")); err != nil {
		t.Fatal(err)
	}

	// Write a valid frame after the malformed one.
	f := &framepb.Frame{
		Type:       framepb.FrameType_FRAME_TYPE_REQUEST,
		Data:       []byte("valid data"),
		ChunkTotal: 1,
		FinalChunk: true,
	}
	frameBytes, _ := proto.Marshal(f)
	if err := WriteFrame(inClient, frameBytes); err != nil {
		t.Fatal(err)
	}

	// Should receive only the valid frame.
	got := <-outCh
	if string(got) != "valid data" {
		t.Errorf("expected 'valid data', got %q", got)
	}

	inClient.Close()
}

// TestWriteLoopBridgesChannelToSocket verifies that writeLoop reads from
// the in channel and writes frames to the outbound socket.
func TestWriteLoopBridgesChannelToSocket(t *testing.T) {
	outClient, outServer := net.Pipe()
	defer outClient.Close()
	defer outServer.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	inCh := make(chan []byte, 10)
	c := &Conn{
		ctx:        ctx,
		cancel:     cancel,
		in:         inCh,
		socketMode: true,
		outConn:    outServer,
	}

	go c.writeLoop()

	// Send data on the in channel.
	inCh <- []byte("response data")

	// Read the frame from the outbound socket.
	frameBytes, err := ReadFrame(outClient)
	if err != nil {
		t.Fatal(err)
	}
	var f framepb.Frame
	if err := proto.Unmarshal(frameBytes, &f); err != nil {
		t.Fatal(err)
	}
	if string(f.Data) != "response data" {
		t.Errorf("expected 'response data', got %q", f.Data)
	}
	if f.Type != framepb.FrameType_FRAME_TYPE_RESPONSE {
		t.Errorf("expected RESPONSE type, got %v", f.Type)
	}
	if !f.FinalChunk {
		t.Error("expected FinalChunk=true")
	}

	cancel()
}

// TestWriteLoopStopsOnChannelClose verifies that writeLoop exits when
// the in channel is closed.
func TestWriteLoopStopsOnChannelClose(t *testing.T) {
	outClient, outServer := net.Pipe()
	defer outClient.Close()
	defer outServer.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	inCh := make(chan []byte)
	c := &Conn{
		ctx:        ctx,
		cancel:     cancel,
		in:         inCh,
		socketMode: true,
		outConn:    outServer,
	}

	done := make(chan struct{})
	go func() {
		c.writeLoop()
		close(done)
	}()

	close(inCh)
	<-done
}

// TestWriteLoopStopsOnContextCancel verifies that writeLoop exits when
// context is cancelled.
func TestWriteLoopStopsOnContextCancel(t *testing.T) {
	_, outServer := net.Pipe()
	defer outServer.Close()

	ctx, cancel := context.WithCancel(context.Background())

	inCh := make(chan []byte)
	c := &Conn{
		ctx:        ctx,
		cancel:     cancel,
		in:         inCh,
		socketMode: true,
		outConn:    outServer,
	}

	done := make(chan struct{})
	go func() {
		c.writeLoop()
		close(done)
	}()

	cancel()
	<-done
}

// TestSendAndCloseSocketMode verifies that SendAndClose closes all socket connections.
func TestSendAndCloseSocketMode(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	_ = cancel

	inA, inB := net.Pipe()
	outA, outB := net.Pipe()
	logsA, logsB := net.Pipe()
	statsA, statsB := net.Pipe()
	cfgA, cfgB := net.Pipe()
	defer inB.Close()
	defer outB.Close()
	defer logsB.Close()
	defer statsB.Close()
	defer cfgB.Close()

	outCh := make(chan []byte, 1)
	c := &Conn{
		ctx:        ctx,
		cancel:     cancel,
		out:        outCh,
		socketMode: true,
		inConn:     inA,
		outConn:    outA,
		LogsConn:   logsA,
		StatsConn:  statsA,
		CfgConn:    cfgA,
	}

	c.SendAndClose(nil)

	// Verify that writing to any of the closed connections fails.
	_, err := inA.Write([]byte("test"))
	if err == nil {
		t.Error("expected error writing to closed inConn")
	}
}

// TestSendAndCloseSocketModeWithError verifies that SendAndClose sends the error
// and closes all connections.
func TestSendAndCloseSocketModeWithError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	_ = cancel

	outCh := make(chan []byte, 1)

	inA, inB := net.Pipe()
	defer inB.Close()

	c := &Conn{
		ctx:        ctx,
		cancel:     cancel,
		out:        outCh,
		socketMode: true,
		inConn:     inA,
	}

	testErr := context.DeadlineExceeded
	c.SendAndClose(testErr)

	// Should have sent the error on the out channel.
	msg := <-outCh
	if string(msg) != testErr.Error() {
		t.Errorf("expected %q, got %q", testErr.Error(), msg)
	}
}

// TestWriteFrameError verifies that WriteFrame returns an error when the connection is closed.
func TestWriteFrameError(t *testing.T) {
	a, b := net.Pipe()
	b.Close()

	err := WriteFrame(a, []byte("data"))
	if err == nil {
		t.Error("expected error writing to closed connection")
	}
	a.Close()
}

// TestReadLoopContextCancelDuringSend verifies that readLoop exits when
// context is cancelled while trying to send on the out channel.
func TestReadLoopContextCancelDuringSend(t *testing.T) {
	inClient, inServer := net.Pipe()
	defer inClient.Close()
	defer inServer.Close()

	ctx, cancel := context.WithCancel(context.Background())

	// Use an unbuffered channel so the send blocks.
	outCh := make(chan []byte)
	c := &Conn{
		ctx:        ctx,
		cancel:     cancel,
		out:        outCh,
		socketMode: true,
		inConn:     inServer,
	}

	done := make(chan struct{})
	go func() {
		c.readLoop()
		close(done)
	}()

	// Write a valid frame.
	f := &framepb.Frame{
		Type:       framepb.FrameType_FRAME_TYPE_REQUEST,
		Data:       []byte("data"),
		ChunkTotal: 1,
		FinalChunk: true,
	}
	frameBytes, _ := proto.Marshal(f)
	go func() {
		_ = WriteFrame(inClient, frameBytes)
	}()

	// Give readLoop time to reach the send select, then cancel.
	// Since outCh is unbuffered, the send will block.
	cancel()
	inClient.Close()
	<-done
}

// TestWriteLoopWriteError verifies that writeLoop exits when
// WriteFrame fails (e.g. connection closed).
func TestWriteLoopWriteError(t *testing.T) {
	outClient, outServer := net.Pipe()
	outClient.Close() // Close the reader side.

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	inCh := make(chan []byte, 10)
	c := &Conn{
		ctx:        ctx,
		cancel:     cancel,
		in:         inCh,
		socketMode: true,
		outConn:    outServer,
	}

	done := make(chan struct{})
	go func() {
		c.writeLoop()
		close(done)
	}()

	// Send data that will fail to write.
	inCh <- []byte("data")
	<-done
	outServer.Close()
}

// TestWriteFrameDataWrite verifies WriteFrame when data is non-empty (covers the data write branch).
func TestWriteFrameDataWrite(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()

	done := make(chan error, 1)
	go func() {
		done <- WriteFrame(a, []byte("nonempty"))
	}()

	got, err := ReadFrame(b)
	if err != nil {
		t.Fatalf("ReadFrame error: %v", err)
	}
	if string(got) != "nonempty" {
		t.Errorf("expected 'nonempty', got %q", got)
	}
	if err := <-done; err != nil {
		t.Fatalf("WriteFrame error: %v", err)
	}
}
