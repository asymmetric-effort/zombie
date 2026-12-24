package edge

import (
	"bytes"
	"errors"
	"io"
	"strings"
)

// Protocol identifies the detected wire protocol.
type Protocol int

const (
	// ProtocolHTTP1 is HTTP/1.0 or HTTP/1.1.
	ProtocolHTTP1 Protocol = iota

	// ProtocolHTTP2 is HTTP/2 (h2).
	ProtocolHTTP2

	// ProtocolGRPC is gRPC over HTTP/2.
	ProtocolGRPC

	// ProtocolRawTCP is a raw TCP connection (non-HTTP).
	ProtocolRawTCP

	// ProtocolRawUDP is a raw UDP session.
	ProtocolRawUDP
)

// String returns the protocol name.
func (p Protocol) String() string {
	switch p {
	case ProtocolHTTP1:
		return "http1"
	case ProtocolHTTP2:
		return "http2"
	case ProtocolGRPC:
		return "grpc"
	case ProtocolRawTCP:
		return "rawtcp"
	case ProtocolRawUDP:
		return "rawudp"
	default:
		return "unknown"
	}
}

// ErrUnknownProtocol indicates the protocol could not be determined.
var ErrUnknownProtocol = errors.New("edge: unknown protocol")

var http2Preface = []byte("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n")

// DetectProtocol examines ALPN and peeked bytes to determine the protocol.
func DetectProtocol(alpn string, peeked []byte) (Protocol, error) {
	if alpn == "h2" {
		return ProtocolHTTP2, nil
	}
	if len(peeked) >= len(http2Preface) && bytes.Equal(peeked[:len(http2Preface)], http2Preface) {
		return ProtocolHTTP2, nil
	}
	if isHTTP1(peeked) {
		return ProtocolHTTP1, nil
	}
	return ProtocolHTTP1, nil
}

// IsGRPC checks whether a content-type indicates gRPC.
func IsGRPC(contentType string) bool {
	return strings.HasPrefix(contentType, "application/grpc")
}

func isHTTP1(peeked []byte) bool {
	methods := []string{"GET ", "POST ", "PUT ", "DELETE ", "PATCH ", "HEAD ", "OPTIONS ", "CONNECT "}
	for _, m := range methods {
		if len(peeked) >= len(m) && string(peeked[:len(m)]) == m {
			return true
		}
	}
	return false
}

// InternalFrame is the edge-to-zombied wire format.
type InternalFrame struct {
	MessageID  [16]byte
	FunctionID [16]byte
	Protocol   Protocol
	Payload    []byte
}

// RequestToFrame converts a Request to an InternalFrame.
func RequestToFrame(req *Request) *InternalFrame {
	return &InternalFrame{
		MessageID:  req.MessageID,
		FunctionID: req.FunctionID,
		Protocol:   req.Protocol,
		Payload:    req.Body,
	}
}

// EncodeFrame writes an InternalFrame to the given writer.
func EncodeFrame(w io.Writer, f *InternalFrame) error {
	hdr := make([]byte, 37)
	copy(hdr[0:16], f.MessageID[:])
	copy(hdr[16:32], f.FunctionID[:])
	hdr[32] = byte(f.Protocol)
	payloadLen := uint32(len(f.Payload))
	hdr[33] = byte(payloadLen)
	hdr[34] = byte(payloadLen >> 8)
	hdr[35] = byte(payloadLen >> 16)
	hdr[36] = byte(payloadLen >> 24)
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	if len(f.Payload) > 0 {
		if _, err := w.Write(f.Payload); err != nil {
			return err
		}
	}
	return nil
}

// DecodeFrame reads an InternalFrame from the given reader.
func DecodeFrame(r io.Reader) (*InternalFrame, error) {
	hdr := make([]byte, 37)
	if _, err := io.ReadFull(r, hdr); err != nil {
		return nil, err
	}
	f := &InternalFrame{Protocol: Protocol(hdr[32])}
	copy(f.MessageID[:], hdr[0:16])
	copy(f.FunctionID[:], hdr[16:32])
	payloadLen := uint32(hdr[33]) | uint32(hdr[34])<<8 | uint32(hdr[35])<<16 | uint32(hdr[36])<<24
	if payloadLen > 0 {
		f.Payload = make([]byte, payloadLen)
		if _, err := io.ReadFull(r, f.Payload); err != nil {
			return nil, err
		}
	}
	return f, nil
}
