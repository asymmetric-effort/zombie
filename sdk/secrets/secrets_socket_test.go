package secrets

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

func TestGetSecretViaSocket(t *testing.T) {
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
			if req.Op != int32(internal.CfgOpSecretGet) {
				t.Errorf("expected CfgOpSecretGet, got %d", req.Op)
			}
			return &internal.CfgWireResponse{Ok: true, Value: []byte("secret-value")}
		})
	}()
	val, err := Get([]byte("api_key"))
	if err != nil {
		t.Fatalf("Get error: %v", err)
	}
	data, _ := val.Bytes()
	if string(data) != "secret-value" {
		t.Errorf("expected 'secret-value', got %q", data)
	}
	<-done
}

func TestGetSecretViaSocketNotFound(t *testing.T) {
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
			return &internal.CfgWireResponse{Ok: false}
		})
	}()
	_, err := Get([]byte("missing"))
	if err != ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
	<-done
}

func TestSetSecretViaSocket(t *testing.T) {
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
			if req.Op != int32(internal.CfgOpSecretSet) {
				t.Errorf("expected CfgOpSecretSet, got %d", req.Op)
			}
			if !req.Encrypt {
				t.Error("expected Encrypt=true")
			}
			return &internal.CfgWireResponse{Ok: true}
		})
	}()
	v := NewValue([]byte("hunter2"))
	err := Set([]byte("db_pass"), v, true)
	if err != nil {
		t.Fatalf("Set error: %v", err)
	}
	<-done
}

func TestSetSecretViaSocketDestroyed(t *testing.T) {
	defer Reset()
	client, server := socketPair(t)
	defer client.Close()
	defer server.Close()
	internal.ActiveConn = &internal.Conn{CfgConn: client}
	defer func() { internal.ActiveConn = nil }()
	v := NewValue([]byte("secret"))
	v.Destroy()
	err := Set([]byte("key"), v, false)
	if err != ErrDestroyed {
		t.Errorf("expected ErrDestroyed, got %v", err)
	}
}

func TestListSecretViaSocket(t *testing.T) {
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
			return &internal.CfgWireResponse{Ok: true, Keys: [][]byte{[]byte("s1"), []byte("s2")}}
		})
	}()
	names, err := List()
	if err != nil {
		t.Fatalf("List error: %v", err)
	}
	if len(names) != 2 {
		t.Fatalf("expected 2 names, got %d", len(names))
	}
	<-done
}
