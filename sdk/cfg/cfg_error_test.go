package cfg

import (
	"testing"

	"github.com/asymmetric-effort/zombie/sdk/internal"
)

func TestSetViaSocketConflict(t *testing.T) {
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
	err := Set([]byte("key"), []byte("value"))
	if err != ErrConflict {
		t.Errorf("expected ErrConflict, got %v", err)
	}
	<-done
}

func TestDeleteViaSocketNotFound(t *testing.T) {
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
	err := Delete([]byte("missing"))
	if err != ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
	<-done
}

func TestDeleteViaSocketWithError(t *testing.T) {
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
			return &internal.CfgWireResponse{Ok: false, Error: []byte("permission denied")}
		})
	}()
	err := Delete([]byte("key"))
	if err == nil || err.Error() != "permission denied" {
		t.Errorf("expected 'permission denied' error, got %v", err)
	}
	<-done
}

func TestSetViaSocketWithError(t *testing.T) {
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
			return &internal.CfgWireResponse{Ok: false, Error: []byte("set error")}
		})
	}()
	err := Set([]byte("key"), []byte("value"))
	if err == nil || err.Error() != "set error" {
		t.Errorf("expected 'set error', got %v", err)
	}
	<-done
}

func TestListViaSocketError(t *testing.T) {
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
	_, err := List()
	if err == nil {
		t.Fatal("expected error")
	}
	<-done
}

func TestListViaSocketWithError(t *testing.T) {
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
			return &internal.CfgWireResponse{Ok: false, Error: []byte("list error")}
		})
	}()
	_, err := List()
	if err == nil || err.Error() != "list error" {
		t.Errorf("expected 'list error', got %v", err)
	}
	<-done
}

func TestGetViaSocketIOError(t *testing.T) {
	defer Reset()
	client, server := socketPair(t)
	server.Close()
	internal.ActiveConn = &internal.Conn{CfgConn: client}
	defer func() { internal.ActiveConn = nil }()
	_, err := Get([]byte("key"))
	if err == nil {
		t.Fatal("expected error")
	}
	client.Close()
}

func TestGetViaSocketNotFoundNoMsg(t *testing.T) {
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

func TestSetViaSocketIOError(t *testing.T) {
	defer Reset()
	client, server := socketPair(t)
	server.Close()
	internal.ActiveConn = &internal.Conn{CfgConn: client}
	defer func() { internal.ActiveConn = nil }()
	err := Set([]byte("key"), []byte("value"))
	if err == nil {
		t.Fatal("expected error")
	}
	client.Close()
}

func TestDeleteViaSocketIOError(t *testing.T) {
	defer Reset()
	client, server := socketPair(t)
	server.Close()
	internal.ActiveConn = &internal.Conn{CfgConn: client}
	defer func() { internal.ActiveConn = nil }()
	err := Delete([]byte("key"))
	if err == nil {
		t.Fatal("expected error")
	}
	client.Close()
}

func TestListViaSocketIOError(t *testing.T) {
	defer Reset()
	client, server := socketPair(t)
	server.Close()
	internal.ActiveConn = &internal.Conn{CfgConn: client}
	defer func() { internal.ActiveConn = nil }()
	_, err := List()
	if err == nil {
		t.Fatal("expected error")
	}
	client.Close()
}
