package internal

import (
	"context"
	"io"
	"testing"
	"time"
)

func TestStart(t *testing.T) {
	ctx := context.Background()
	in := make(chan []byte, 1)
	out := make(chan []byte, 1)

	conn := Start(ctx, in, out)
	if conn == nil {
		t.Fatal("Start returned nil")
	}
	conn.SendAndClose(nil)
}

func TestConnReadFromSocket(t *testing.T) {
	ctx := context.Background()
	in := make(chan []byte, 1)
	out := make(chan []byte, 1)

	conn := Start(ctx, in, out)

	// Send data on the in channel.
	expected := []byte("hello")
	in <- expected

	data, err := conn.ReadFromSocket()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(data) != string(expected) {
		t.Errorf("expected %q, got %q", expected, data)
	}

	conn.SendAndClose(nil)
}

func TestConnReadFromSocketEOFOnClose(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	in := make(chan []byte, 1)
	out := make(chan []byte, 1)

	conn := Start(ctx, in, out)
	cancel()

	_, err := conn.ReadFromSocket()
	if err != io.EOF {
		t.Errorf("expected io.EOF, got %v", err)
	}
}

func TestConnReadFromSocketEOFOnChannelClose(t *testing.T) {
	ctx := context.Background()
	in := make(chan []byte)
	out := make(chan []byte, 1)

	conn := Start(ctx, in, out)
	close(in)

	_, err := conn.ReadFromSocket()
	if err != io.EOF {
		t.Errorf("expected io.EOF, got %v", err)
	}

	conn.SendAndClose(nil)
}

func TestConnWriteToSocket(t *testing.T) {
	ctx := context.Background()
	in := make(chan []byte, 1)
	out := make(chan []byte, 1)

	conn := Start(ctx, in, out)

	data := []byte("response")
	err := conn.WriteToSocket(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	received := <-out
	if string(received) != string(data) {
		t.Errorf("expected %q, got %q", data, received)
	}

	conn.SendAndClose(nil)
}

func TestConnWriteToSocketCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	in := make(chan []byte, 1)
	out := make(chan []byte) // unbuffered, will block

	conn := Start(ctx, in, out)
	cancel()

	// Give context cancellation time to propagate.
	time.Sleep(10 * time.Millisecond)

	err := conn.WriteToSocket([]byte("data"))
	if err == nil {
		t.Error("expected error on cancelled context")
	}
}

func TestSendAndCloseWithError(t *testing.T) {
	ctx := context.Background()
	in := make(chan []byte, 1)
	out := make(chan []byte, 1)

	conn := Start(ctx, in, out)

	testErr := io.ErrUnexpectedEOF
	conn.SendAndClose(testErr)

	// The error message should have been sent on the out channel.
	select {
	case msg := <-out:
		if string(msg) != testErr.Error() {
			t.Errorf("expected %q, got %q", testErr.Error(), msg)
		}
	default:
		t.Error("expected error message on out channel")
	}
}

func TestSendAndCloseNil(t *testing.T) {
	ctx := context.Background()
	in := make(chan []byte, 1)
	out := make(chan []byte, 1)

	conn := Start(ctx, in, out)
	conn.SendAndClose(nil)

	// No message should be on the out channel.
	select {
	case msg := <-out:
		t.Errorf("expected no message, got %q", msg)
	default:
		// Good — nothing sent.
	}
}
