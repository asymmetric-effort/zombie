package response

import (
	"context"
	"testing"

	"github.com/asymmetric-effort/zombie/sdk/internal"
)

func setupScope(t *testing.T) chan []byte {
	t.Helper()
	ctx := context.Background()
	in := make(chan []byte, 10)
	out := make(chan []byte, 10)
	done := make(chan error, 1)
	internal.Bind(ctx, in, out, done)
	return out
}

func TestWrite(t *testing.T) {
	out := setupScope(t)
	defer internal.Reset()
	defer Reset()

	data := []byte("response body")
	err := Write(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	received := <-out
	if string(received) != string(data) {
		t.Errorf("expected %q, got %q", data, received)
	}
}

func TestWriteShuttingDown(t *testing.T) {
	internal.Reset()
	defer Reset()

	err := Write([]byte("data"))
	if err != ErrShuttingDown {
		t.Errorf("expected ErrShuttingDown, got %v", err)
	}
}

func TestWriteContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	in := make(chan []byte, 1)
	out := make(chan []byte) // unbuffered
	done := make(chan error, 1)
	internal.Bind(ctx, in, out, done)
	defer internal.Reset()
	defer Reset()

	cancel()

	err := Write([]byte("data"))
	if err == nil {
		t.Error("expected error on cancelled context")
	}
}

func TestStatus(t *testing.T) {
	defer Reset()

	err := Status(200, []byte("OK"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	code, msg := GetStatus()
	if code != 200 {
		t.Errorf("expected 200, got %d", code)
	}
	if string(msg) != "OK" {
		t.Errorf("expected OK, got %q", msg)
	}
}

func TestStatusAfterWrite(t *testing.T) {
	_ = setupScope(t)
	defer internal.Reset()
	defer Reset()

	err := Write([]byte("data"))
	if err != nil {
		t.Fatalf("unexpected Write error: %v", err)
	}

	err = Status(404, []byte("Not Found"))
	if err != ErrStatusAlreadySet {
		t.Errorf("expected ErrStatusAlreadySet, got %v", err)
	}
}

func TestHeaderBeforeWrite(t *testing.T) {
	defer Reset()

	err := Header([]byte("Content-Type"), []byte("application/json"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	hdrs := GetHeaders()
	ct := hdrs["Content-Type"]
	if len(ct) != 1 || string(ct[0]) != "application/json" {
		t.Errorf("unexpected Content-Type: %v", ct)
	}
}

func TestHeaderAfterWrite(t *testing.T) {
	_ = setupScope(t)
	defer internal.Reset()
	defer Reset()

	err := Write([]byte("data"))
	if err != nil {
		t.Fatalf("unexpected Write error: %v", err)
	}

	err = Header([]byte("Content-Type"), []byte("application/json"))
	if err != ErrHeadersAlreadySent {
		t.Errorf("expected ErrHeadersAlreadySent, got %v", err)
	}
}

func TestTrailer(t *testing.T) {
	defer Reset()

	err := Trailer([]byte("Checksum"), []byte("abc123"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	trails := GetTrailers()
	cs := trails["Checksum"]
	if len(cs) != 1 || string(cs[0]) != "abc123" {
		t.Errorf("unexpected Checksum trailer: %v", cs)
	}
}

func TestTrailerAfterWrite(t *testing.T) {
	_ = setupScope(t)
	defer internal.Reset()
	defer Reset()

	// Trailers can be set at any time.
	err := Write([]byte("data"))
	if err != nil {
		t.Fatalf("unexpected Write error: %v", err)
	}

	err = Trailer([]byte("Checksum"), []byte("abc123"))
	if err != nil {
		t.Errorf("expected no error for trailer after write, got %v", err)
	}
}

func TestMultipleHeaders(t *testing.T) {
	defer Reset()

	err := Header([]byte("Accept"), []byte("text/html"), []byte("application/json"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	hdrs := GetHeaders()
	accept := hdrs["Accept"]
	if len(accept) != 2 {
		t.Errorf("expected 2 Accept values, got %d", len(accept))
	}
}

func TestGetHeadersNil(t *testing.T) {
	defer Reset()
	hdrs := GetHeaders()
	if hdrs != nil {
		t.Errorf("expected nil, got %v", hdrs)
	}
}

func TestGetTrailersNil(t *testing.T) {
	defer Reset()
	trails := GetTrailers()
	if trails != nil {
		t.Errorf("expected nil, got %v", trails)
	}
}

func TestReset(t *testing.T) {
	_ = setupScope(t)
	defer internal.Reset()

	_ = Status(200, []byte("OK"))
	_ = Header([]byte("X-Test"), []byte("1"))
	_ = Write([]byte("data"))
	_ = Trailer([]byte("T"), []byte("2"))

	Reset()

	code, msg := GetStatus()
	if code != 0 || msg != nil {
		t.Error("status not reset")
	}
	if GetHeaders() != nil {
		t.Error("headers not reset")
	}
	if GetTrailers() != nil {
		t.Error("trailers not reset")
	}

	// Should be able to set status again after reset.
	err := Status(201, []byte("Created"))
	if err != nil {
		t.Errorf("expected no error after reset, got %v", err)
	}
}

func TestStatusBeforeFirstWriteAllowed(t *testing.T) {
	defer Reset()

	// Multiple Status calls before Write are allowed (last one wins).
	err := Status(200, []byte("OK"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	err = Status(201, []byte("Created"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	code, msg := GetStatus()
	if code != 201 {
		t.Errorf("expected 201, got %d", code)
	}
	if string(msg) != "Created" {
		t.Errorf("expected Created, got %q", msg)
	}
}
