package request

import (
	"crypto/x509"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/asymmetric-effort/zombie/sdk/internal"
)

// TLSInfo contains TLS connection details.
type TLSInfo struct {
	// Version is the TLS version, such as "TLS 1.3".
	Version []byte

	// CipherSuite is the negotiated cipher suite name.
	CipherSuite []byte

	// ServerName is the SNI server name.
	ServerName []byte

	// PeerCertificates are the client certificates, if any.
	PeerCertificates []*x509.Certificate
}

var (
	mu sync.RWMutex

	// protocol stores the request protocol (e.g. "HTTP/2", "gRPC").
	protocol []byte

	// method stores the request method (e.g. "GET", "/orders.Orders/Create").
	method []byte

	// path stores the request path including query string.
	path []byte

	// host stores the host/authority the client asked for.
	host []byte

	// headers stores all request headers/metadata.
	headers map[string][][]byte

	// trailers stores all request trailers.
	trailers map[string][][]byte

	// deadline stores the request deadline, if any.
	deadline time.Time

	// hasDeadline indicates whether a deadline is set.
	hasDeadline bool

	// clientAddress stores the client IP address and port.
	clientAddress []byte

	// tlsInfo stores the TLS connection details.
	tlsInfo *TLSInfo

	// ErrShuttingDown is returned when the replica is shutting down.
	ErrShuttingDown = errors.New("replica is shutting down")
)

// SetRequestDetails sets the request metadata. Called by the runtime,
// not by function code. This is a placeholder for when zombied provides
// actual request data via the socket.
func SetRequestDetails(
	proto []byte,
	meth []byte,
	p []byte,
	h []byte,
	hdrs map[string][][]byte,
	trails map[string][][]byte,
	dl time.Time,
	hasDl bool,
	addr []byte,
	tls *TLSInfo,
) {
	mu.Lock()
	defer mu.Unlock()
	protocol = proto
	method = meth
	path = p
	host = h
	headers = hdrs
	trailers = trails
	deadline = dl
	hasDeadline = hasDl
	clientAddress = addr
	tlsInfo = tls
}

// Read returns the request body as a byte slice.
// For HTTP/gRPC it returns the complete body. For TCP it returns
// the next data from the connection. For UDP it returns the next packet.
// Returns io.EOF when the connection/session ends.
func Read() ([]byte, error) {
	if internal.Ctx == nil {
		return nil, ErrShuttingDown
	}
	select {
	case <-internal.Ctx.Done():
		return nil, io.EOF
	case data, ok := <-internal.In:
		if !ok {
			return nil, io.EOF
		}
		return data, nil
	}
}

// Protocol returns the request protocol and version (e.g. "HTTP/2" or "gRPC").
func Protocol() []byte {
	mu.RLock()
	defer mu.RUnlock()
	return protocol
}

// Method returns the request method (e.g. "GET" or "/orders.Orders/Create").
func Method() []byte {
	mu.RLock()
	defer mu.RUnlock()
	return method
}

// Path returns the request path, which includes the query string for HTTP.
func Path() []byte {
	mu.RLock()
	defer mu.RUnlock()
	return path
}

// Host returns the host that the client asked for.
func Host() []byte {
	mu.RLock()
	defer mu.RUnlock()
	return host
}

// Header returns all values of one header or metadata key.
func Header(name []byte) [][]byte {
	mu.RLock()
	defer mu.RUnlock()
	if headers == nil {
		return nil
	}
	return headers[string(name)]
}

// Headers returns all headers with all of their values.
func Headers() map[string][][]byte {
	mu.RLock()
	defer mu.RUnlock()
	if headers == nil {
		return nil
	}
	// Return a copy to prevent mutation.
	result := make(map[string][][]byte, len(headers))
	for k, v := range headers {
		result[k] = v
	}
	return result
}

// Trailers returns all trailers with all of their values.
func Trailers() map[string][][]byte {
	mu.RLock()
	defer mu.RUnlock()
	if trailers == nil {
		return nil
	}
	result := make(map[string][][]byte, len(trailers))
	for k, v := range trailers {
		result[k] = v
	}
	return result
}

// Deadline returns the deadline that the client set, and whether one is set.
func Deadline() (time.Time, bool) {
	mu.RLock()
	defer mu.RUnlock()
	return deadline, hasDeadline
}

// ClientAddress returns the IP address and port of the client.
func ClientAddress() []byte {
	mu.RLock()
	defer mu.RUnlock()
	return clientAddress
}

// TLS returns the TLS connection details, or nil if the connection is not TLS.
func TLS() *TLSInfo {
	mu.RLock()
	defer mu.RUnlock()
	return tlsInfo
}

// Reset clears the request state. Used for testing.
func Reset() {
	mu.Lock()
	defer mu.Unlock()
	protocol = nil
	method = nil
	path = nil
	host = nil
	headers = nil
	trailers = nil
	deadline = time.Time{}
	hasDeadline = false
	clientAddress = nil
	tlsInfo = nil
}
