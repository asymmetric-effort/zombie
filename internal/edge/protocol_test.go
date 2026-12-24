package edge

import (
	"bytes"
	"testing"
)

func TestProtocolString(t *testing.T) {
	tests := []struct {
		proto Protocol
		want  string
	}{
		{ProtocolHTTP1, "http1"}, {ProtocolHTTP2, "http2"}, {ProtocolGRPC, "grpc"},
		{ProtocolRawTCP, "rawtcp"}, {ProtocolRawUDP, "rawudp"}, {Protocol(99), "unknown"},
	}
	for _, tt := range tests {
		if got := tt.proto.String(); got != tt.want {
			t.Errorf("Protocol(%d).String() = %q, want %q", tt.proto, got, tt.want)
		}
	}
}

func TestDetectProtocol_ALPN_H2(t *testing.T) {
	proto, err := DetectProtocol("h2", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if proto != ProtocolHTTP2 {
		t.Errorf("got %v, want ProtocolHTTP2", proto)
	}
}

func TestDetectProtocol_HTTP2Preface(t *testing.T) {
	proto, err := DetectProtocol("", []byte("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\nextra"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if proto != ProtocolHTTP2 {
		t.Errorf("got %v, want ProtocolHTTP2", proto)
	}
}

func TestDetectProtocol_HTTP1(t *testing.T) {
	for _, m := range []string{"GET ", "POST ", "PUT ", "DELETE ", "HEAD "} {
		proto, _ := DetectProtocol("", []byte(m+"/ HTTP/1.1\r\n"))
		if proto != ProtocolHTTP1 {
			t.Errorf("method %q: got %v, want ProtocolHTTP1", m, proto)
		}
	}
}

func TestIsGRPC(t *testing.T) {
	if !IsGRPC("application/grpc") {
		t.Error("expected true")
	}
	if IsGRPC("application/json") {
		t.Error("expected false")
	}
}

func TestRequestToFrame(t *testing.T) {
	req := &Request{MessageID: [16]byte{1}, FunctionID: [16]byte{2}, Protocol: ProtocolHTTP1, Body: []byte("hi")}
	f := RequestToFrame(req)
	if f.MessageID != req.MessageID || f.FunctionID != req.FunctionID || !bytes.Equal(f.Payload, []byte("hi")) {
		t.Error("mismatch")
	}
}

func TestEncodeDecodeFrame(t *testing.T) {
	orig := &InternalFrame{MessageID: [16]byte{1, 2, 3}, FunctionID: [16]byte{4, 5, 6}, Protocol: ProtocolGRPC, Payload: []byte("test")}
	var buf bytes.Buffer
	if err := EncodeFrame(&buf, orig); err != nil {
		t.Fatal(err)
	}
	dec, err := DecodeFrame(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if dec.MessageID != orig.MessageID || dec.FunctionID != orig.FunctionID || dec.Protocol != orig.Protocol || !bytes.Equal(dec.Payload, orig.Payload) {
		t.Error("mismatch")
	}
}

func TestEncodeDecodeFrame_Empty(t *testing.T) {
	orig := &InternalFrame{MessageID: [16]byte{1}, Protocol: ProtocolHTTP2}
	var buf bytes.Buffer
	_ = EncodeFrame(&buf, orig)
	dec, _ := DecodeFrame(&buf)
	if len(dec.Payload) != 0 {
		t.Error("expected empty payload")
	}
}
