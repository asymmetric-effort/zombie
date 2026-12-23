package request

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/asymmetric-effort/zombie/sdk/internal"
)

func setupScope(t *testing.T) (chan []byte, chan []byte) {
	t.Helper()
	ctx := context.Background()
	in := make(chan []byte, 10)
	out := make(chan []byte, 10)
	done := make(chan error, 1)
	internal.Bind(ctx, in, out, done)
	return in, out
}

func TestRead(t *testing.T) {
	in, _ := setupScope(t)
	defer internal.Reset()
	defer Reset()

	expected := []byte("request body")
	in <- expected

	data, err := Read()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(data) != string(expected) {
		t.Errorf("expected %q, got %q", expected, data)
	}
}

func TestReadEOFOnChannelClose(t *testing.T) {
	in, _ := setupScope(t)
	defer internal.Reset()
	defer Reset()

	close(in)

	_, err := Read()
	if err != io.EOF {
		t.Errorf("expected io.EOF, got %v", err)
	}
}

func TestReadEOFOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	in := make(chan []byte)
	out := make(chan []byte, 1)
	done := make(chan error, 1)
	internal.Bind(ctx, in, out, done)
	defer internal.Reset()
	defer Reset()

	cancel()

	_, err := Read()
	if err != io.EOF {
		t.Errorf("expected io.EOF, got %v", err)
	}
}

func TestReadShuttingDown(t *testing.T) {
	internal.Reset()
	defer Reset()

	_, err := Read()
	if err != ErrShuttingDown {
		t.Errorf("expected ErrShuttingDown, got %v", err)
	}
}

func TestProtocol(t *testing.T) {
	defer Reset()
	SetRequestDetails([]byte("HTTP/2"), nil, nil, nil, nil, nil, time.Time{}, false, nil, nil)
	p := Protocol()
	if string(p) != "HTTP/2" {
		t.Errorf("expected HTTP/2, got %q", p)
	}
}

func TestMethod(t *testing.T) {
	defer Reset()
	SetRequestDetails(nil, []byte("GET"), nil, nil, nil, nil, time.Time{}, false, nil, nil)
	m := Method()
	if string(m) != "GET" {
		t.Errorf("expected GET, got %q", m)
	}
}

func TestPath(t *testing.T) {
	defer Reset()
	SetRequestDetails(nil, nil, []byte("/api/orders?page=1"), nil, nil, nil, time.Time{}, false, nil, nil)
	p := Path()
	if string(p) != "/api/orders?page=1" {
		t.Errorf("expected /api/orders?page=1, got %q", p)
	}
}

func TestHost(t *testing.T) {
	defer Reset()
	SetRequestDetails(nil, nil, nil, []byte("example.com"), nil, nil, time.Time{}, false, nil, nil)
	h := Host()
	if string(h) != "example.com" {
		t.Errorf("expected example.com, got %q", h)
	}
}

func TestHeader(t *testing.T) {
	defer Reset()
	hdrs := map[string][][]byte{
		"Content-Type": {[]byte("application/json")},
		"Accept":       {[]byte("text/html"), []byte("application/json")},
	}
	SetRequestDetails(nil, nil, nil, nil, hdrs, nil, time.Time{}, false, nil, nil)

	ct := Header([]byte("Content-Type"))
	if len(ct) != 1 || string(ct[0]) != "application/json" {
		t.Errorf("unexpected Content-Type: %v", ct)
	}

	accept := Header([]byte("Accept"))
	if len(accept) != 2 {
		t.Errorf("expected 2 Accept values, got %d", len(accept))
	}

	missing := Header([]byte("X-Missing"))
	if missing != nil {
		t.Errorf("expected nil for missing header, got %v", missing)
	}
}

func TestHeaders(t *testing.T) {
	defer Reset()
	hdrs := map[string][][]byte{
		"Content-Type": {[]byte("application/json")},
	}
	SetRequestDetails(nil, nil, nil, nil, hdrs, nil, time.Time{}, false, nil, nil)

	all := Headers()
	if len(all) != 1 {
		t.Errorf("expected 1 header, got %d", len(all))
	}
}

func TestHeadersNil(t *testing.T) {
	defer Reset()
	all := Headers()
	if all != nil {
		t.Errorf("expected nil, got %v", all)
	}
}

func TestTrailers(t *testing.T) {
	defer Reset()
	trails := map[string][][]byte{
		"Checksum": {[]byte("abc123")},
	}
	SetRequestDetails(nil, nil, nil, nil, nil, trails, time.Time{}, false, nil, nil)

	all := Trailers()
	if len(all) != 1 {
		t.Errorf("expected 1 trailer, got %d", len(all))
	}
}

func TestTrailersNil(t *testing.T) {
	defer Reset()
	all := Trailers()
	if all != nil {
		t.Errorf("expected nil, got %v", all)
	}
}

func TestDeadline(t *testing.T) {
	defer Reset()
	dl := time.Now().Add(time.Hour)
	SetRequestDetails(nil, nil, nil, nil, nil, nil, dl, true, nil, nil)

	got, has := Deadline()
	if !has {
		t.Error("expected deadline to be set")
	}
	if !got.Equal(dl) {
		t.Errorf("expected %v, got %v", dl, got)
	}
}

func TestDeadlineNotSet(t *testing.T) {
	defer Reset()
	_, has := Deadline()
	if has {
		t.Error("expected no deadline")
	}
}

func TestClientAddress(t *testing.T) {
	defer Reset()
	addr := []byte("192.168.1.1:12345")
	SetRequestDetails(nil, nil, nil, nil, nil, nil, time.Time{}, false, addr, nil)
	got := ClientAddress()
	if string(got) != string(addr) {
		t.Errorf("expected %q, got %q", addr, got)
	}
}

func TestTLS(t *testing.T) {
	defer Reset()
	info := &TLSInfo{
		Version:     []byte("TLS 1.3"),
		CipherSuite: []byte("TLS_AES_256_GCM_SHA384"),
		ServerName:  []byte("example.com"),
	}
	SetRequestDetails(nil, nil, nil, nil, nil, nil, time.Time{}, false, nil, info)
	got := TLS()
	if got == nil {
		t.Fatal("expected TLS info")
	}
	if string(got.Version) != "TLS 1.3" {
		t.Errorf("expected TLS 1.3, got %q", got.Version)
	}
}

func TestTLSNil(t *testing.T) {
	defer Reset()
	got := TLS()
	if got != nil {
		t.Errorf("expected nil TLS info, got %v", got)
	}
}

func TestReset(t *testing.T) {
	SetRequestDetails(
		[]byte("HTTP/2"),
		[]byte("POST"),
		[]byte("/test"),
		[]byte("example.com"),
		map[string][][]byte{"X": {[]byte("1")}},
		map[string][][]byte{"T": {[]byte("2")}},
		time.Now(),
		true,
		[]byte("1.2.3.4:80"),
		&TLSInfo{},
	)
	Reset()

	if Protocol() != nil {
		t.Error("protocol not reset")
	}
	if Method() != nil {
		t.Error("method not reset")
	}
	if Path() != nil {
		t.Error("path not reset")
	}
	if Host() != nil {
		t.Error("host not reset")
	}
	if Headers() != nil {
		t.Error("headers not reset")
	}
	if Trailers() != nil {
		t.Error("trailers not reset")
	}
	_, has := Deadline()
	if has {
		t.Error("deadline not reset")
	}
	if ClientAddress() != nil {
		t.Error("clientAddress not reset")
	}
	if TLS() != nil {
		t.Error("TLS not reset")
	}
}
