package cfg

import (
	"net"
	"testing"

	"github.com/asymmetric-effort/zombie/sdk/internal"
)

func socketPair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()
	a, b := net.Pipe()
	return a, b
}

func serveCfg(t *testing.T, serverConn net.Conn, handler func(req *internal.CfgWireRequest) *internal.CfgWireResponse) {
	t.Helper()
	reqData, err := internal.ReadFrame(serverConn)
	if err != nil {
		t.Errorf("server ReadFrame: %v", err)
		return
	}
	req, err := internal.UnmarshalCfgWireRequest(reqData)
	if err != nil {
		t.Errorf("server UnmarshalCfgWireRequest: %v", err)
		return
	}
	resp := handler(req)
	if err := internal.WriteFrame(serverConn, resp.Marshal()); err != nil {
		t.Errorf("server WriteFrame: %v", err)
	}
}

func TestGetViaSocket(t *testing.T) {
	defer Reset()
	client, server := socketPair(t)
	defer client.Close()
	defer server.Close()

	internal.ActiveConn = &internal.Conn{CfgConn: client}
	defer func() { internal.ActiveConn = nil }()

	done := make(chan struct{})
	go func() {
		defer close(done)
		serveCfg(t, server, func(req *internal.CfgWireRequest) *internal.CfgWireResponse {
			if req.Op != int32(internal.CfgOpGet) {
				t.Errorf("expected CfgOpGet, got %d", req.Op)
			}
			return &internal.CfgWireResponse{
				Ok:    true,
				Value: []byte("socket-value"),
			}
		})
	}()

	val, err := Get([]byte("test.key"))
	if err != nil {
		t.Fatalf("Get error: %v", err)
	}
	if string(val) != "socket-value" {
		t.Errorf("expected 'socket-value', got %q", val)
	}
	<-done
}

func TestGetViaSocketNotFound(t *testing.T) {
	defer Reset()
	client, server := socketPair(t)
	defer client.Close()
	defer server.Close()

	internal.ActiveConn = &internal.Conn{CfgConn: client}
	defer func() { internal.ActiveConn = nil }()

	done := make(chan struct{})
	go func() {
		defer close(done)
		serveCfg(t, server, func(_ *internal.CfgWireRequest) *internal.CfgWireResponse {
			return &internal.CfgWireResponse{Ok: false, Error: []byte("key not found")}
		})
	}()

	_, err := Get([]byte("missing"))
	if err == nil {
		t.Fatal("expected error")
	}
	<-done
}

func TestSetViaSocket(t *testing.T) {
	defer Reset()
	client, server := socketPair(t)
	defer client.Close()
	defer server.Close()

	internal.ActiveConn = &internal.Conn{CfgConn: client}
	defer func() { internal.ActiveConn = nil }()

	done := make(chan struct{})
	go func() {
		defer close(done)
		serveCfg(t, server, func(req *internal.CfgWireRequest) *internal.CfgWireResponse {
			if req.Op != int32(internal.CfgOpSet) {
				t.Errorf("expected CfgOpSet, got %d", req.Op)
			}
			return &internal.CfgWireResponse{Ok: true}
		})
	}()

	err := Set([]byte("test.key"), []byte("test.value"))
	if err != nil {
		t.Fatalf("Set error: %v", err)
	}
	<-done
}

func TestDeleteViaSocket(t *testing.T) {
	defer Reset()
	client, server := socketPair(t)
	defer client.Close()
	defer server.Close()

	internal.ActiveConn = &internal.Conn{CfgConn: client}
	defer func() { internal.ActiveConn = nil }()

	done := make(chan struct{})
	go func() {
		defer close(done)
		serveCfg(t, server, func(_ *internal.CfgWireRequest) *internal.CfgWireResponse {
			return &internal.CfgWireResponse{Ok: true}
		})
	}()

	err := Delete([]byte("test.key"))
	if err != nil {
		t.Fatalf("Delete error: %v", err)
	}
	<-done
}

func TestListViaSocket(t *testing.T) {
	defer Reset()
	client, server := socketPair(t)
	defer client.Close()
	defer server.Close()

	internal.ActiveConn = &internal.Conn{CfgConn: client}
	defer func() { internal.ActiveConn = nil }()

	done := make(chan struct{})
	go func() {
		defer close(done)
		serveCfg(t, server, func(_ *internal.CfgWireRequest) *internal.CfgWireResponse {
			return &internal.CfgWireResponse{
				Ok:   true,
				Keys: [][]byte{[]byte("key1"), []byte("key2"), []byte("secret.key")},
			}
		})
	}()

	MarkSecret([]byte("secret.key"))

	keys, err := List()
	if err != nil {
		t.Fatalf("List error: %v", err)
	}
	if len(keys) != 2 {
		t.Fatalf("expected 2 keys, got %d", len(keys))
	}
	<-done
}
