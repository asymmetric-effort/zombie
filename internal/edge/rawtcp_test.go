package edge

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

type mockStreamConn struct {
	readData []byte
	readIdx  int
	written  []byte
	closed   bool
	readErr  error
}

func (m *mockStreamConn) Read(p []byte) (int, error) {
	if m.readErr != nil {
		return 0, m.readErr
	}
	if m.readIdx >= len(m.readData) {
		return 0, io.EOF
	}
	n := copy(p, m.readData[m.readIdx:])
	m.readIdx += n
	return n, nil
}

func (m *mockStreamConn) Write(p []byte) (int, error) { m.written = append(m.written, p...); return len(p), nil }
func (m *mockStreamConn) Close() error                { m.closed = true; return nil }

type mockStreamForwarder struct {
	stream    *mockStreamConn
	streamErr error
}

func (m *mockStreamForwarder) Forward([]byte, *Request) (*Response, error) { return nil, nil }
func (m *mockStreamForwarder) ForwardStream([]byte, []byte) (StreamConn, error) {
	if m.streamErr != nil {
		return nil, m.streamErr
	}
	return m.stream, nil
}

func TestTCP_Proxy(t *testing.T) {
	hub := newMockHubClient()
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("h1"), true)
	sel := NewSelector(SelectorConfig{HubClient: hub})
	stream := &mockStreamConn{readData: []byte("resp")}
	proxy := NewTCPProxy([16]byte{1}, sel, &mockStreamForwarder{stream: stream})
	client, server := net.Pipe()
	defer func() { _ = client.Close() }()
	go func() { _, _ = client.Write([]byte("req")); _ = client.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := proxy.Proxy(ctx, server); err != nil {
		t.Fatal(err)
	}
	if string(stream.written) != "req" {
		t.Errorf("got %q", stream.written)
	}
}

func TestTCP_NoHost(t *testing.T) {
	proxy := NewTCPProxy([16]byte{1}, NewSelector(SelectorConfig{}), &mockStreamForwarder{})
	client, server := net.Pipe()
	defer func() { _ = client.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := proxy.Proxy(ctx, server); err == nil {
		t.Error("expected error")
	}
}

func TestTCP_StreamErr(t *testing.T) {
	hub := newMockHubClient()
	hub.addHost([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte("h1"), true)
	sel := NewSelector(SelectorConfig{HubClient: hub})
	proxy := NewTCPProxy([16]byte{1}, sel, &mockStreamForwarder{streamErr: errors.New("fail")})
	client, server := net.Pipe()
	defer func() { _ = client.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := proxy.Proxy(ctx, server); err == nil {
		t.Error("expected error")
	}
}
