package edge

import (
	"io"
	"testing"
	"time"
)

func TestDefaultServerConfig(t *testing.T) {
	cfg := DefaultServerConfig()
	if cfg.HTTPSAddr != ":443" {
		t.Errorf("got %q", cfg.HTTPSAddr)
	}
	if cfg.ReadTimeout != 30*time.Second {
		t.Errorf("got %v", cfg.ReadTimeout)
	}
}

func TestNewServer(t *testing.T) {
	srv := NewServer(DefaultServerConfig(), NewRouter(nil), NewRateLimiter(), NewSelector(SelectorConfig{}), NewRetrier(), NewF2FRouter(), NewHealthChecker(), NewCertManager(CertManagerConfig{}), nil)
	if srv == nil {
		t.Fatal("nil server")
	}
}

func TestServer_StopWithoutStart(t *testing.T) {
	NewServer(DefaultServerConfig(), NewRouter(nil), NewRateLimiter(), NewSelector(SelectorConfig{}), NewRetrier(), NewF2FRouter(), NewHealthChecker(), NewCertManager(CertManagerConfig{}), nil).Stop()
}

func TestReadLimitedBody(t *testing.T) {
	body, err := readLimitedBody(&testReader{data: []byte("hello")}, 100)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "hello" {
		t.Errorf("got %q", body)
	}
}

func TestReadLimitedBody_TooLarge(t *testing.T) {
	if _, err := readLimitedBody(&testReader{data: []byte("hello world")}, 5); err == nil {
		t.Error("expected error")
	}
}

func TestReadLimitedBody_Zero(t *testing.T) {
	body, _ := readLimitedBody(&testReader{data: []byte("hi")}, 0)
	if string(body) != "hi" {
		t.Errorf("got %q", body)
	}
}

func TestGenerateMessageID(t *testing.T) {
	id1, _ := generateMessageID()
	id2, _ := generateMessageID()
	if id1 == id2 {
		t.Error("equal")
	}
	if id1 == [16]byte{} {
		t.Error("zero")
	}
}

type testReader struct {
	data []byte
	pos  int
}

func (r *testReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.pos:])
	r.pos += n
	if r.pos >= len(r.data) {
		return n, io.EOF
	}
	return n, nil
}
