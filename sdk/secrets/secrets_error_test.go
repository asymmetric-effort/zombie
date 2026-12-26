package secrets

import (
	"testing"

	"github.com/asymmetric-effort/zombie/sdk/internal"
)

func TestSetSecretViaSocketError(t *testing.T) {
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
			return &internal.CfgWireResponse{Ok: false, Error: []byte("set failed")}
		})
	}()
	v := NewValue([]byte("secret"))
	err := Set([]byte("key"), v, false)
	if err == nil || err.Error() != "set failed" {
		t.Errorf("expected 'set failed' error, got %v", err)
	}
	<-done
}

func TestSetSecretViaSocketNoError(t *testing.T) {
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
	v := NewValue([]byte("secret"))
	err := Set([]byte("key"), v, false)
	if err == nil {
		t.Fatal("expected error")
	}
	<-done
}

func TestListSecretViaSocketError(t *testing.T) {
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

func TestGetSecretViaSocketIOError(t *testing.T) {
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

func TestSetSecretViaSocketIOError(t *testing.T) {
	defer Reset()
	client, server := socketPair(t)
	server.Close()
	internal.ActiveConn = &internal.Conn{CfgConn: client}
	defer func() { internal.ActiveConn = nil }()
	v := NewValue([]byte("secret"))
	err := Set([]byte("key"), v, false)
	if err == nil {
		t.Fatal("expected error")
	}
	client.Close()
}

func TestListSecretViaSocketIOError(t *testing.T) {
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
