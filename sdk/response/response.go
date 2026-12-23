package response

import (
	"errors"
	"sync"

	"github.com/asymmetric-effort/zombie/sdk/internal"
)

var (
	mu sync.Mutex

	// statusSet tracks whether Status has been called.
	statusSet bool

	// headersSent tracks whether headers have been sent (via first Write).
	headersSent bool

	// statusCode stores the response status code.
	statusCode int

	// statusMessage stores the response status message.
	statusMessage []byte

	// responseHeaders stores response headers.
	responseHeaders map[string][][]byte

	// responseTrailers stores response trailers.
	responseTrailers map[string][][]byte

	// ErrStatusAlreadySet is returned when Status is called after Write.
	ErrStatusAlreadySet = errors.New("status already sent; must be set before first Write")

	// ErrHeadersAlreadySent is returned when Header is called after Write.
	ErrHeadersAlreadySent = errors.New("headers already sent; must be set before first Write")

	// ErrShuttingDown is returned when the replica is shutting down.
	ErrShuttingDown = errors.New("replica is shutting down")
)

// Write sends data as a byte slice on the response channel.
// For HTTP/gRPC it can be called multiple times to stream.
// For UDP it sends one packet.
func Write(data []byte) error {
	mu.Lock()
	headersSent = true
	mu.Unlock()

	if internal.Ctx == nil {
		return ErrShuttingDown
	}

	select {
	case <-internal.Ctx.Done():
		return internal.Ctx.Err()
	case internal.Out <- data:
		return nil
	}
}

// Status sets the response status code and message.
// For HTTP, the default is 200. For gRPC, the default is OK.
// Must be called before the first Write; a later call returns an error.
func Status(code int, message []byte) error {
	mu.Lock()
	defer mu.Unlock()

	if headersSent {
		return ErrStatusAlreadySet
	}

	statusSet = true
	statusCode = code
	statusMessage = message
	return nil
}

// Header sets a response header or metadata key with one or more values.
// Must be called before the first Write; a later call returns an error.
func Header(name []byte, values ...[]byte) error {
	mu.Lock()
	defer mu.Unlock()

	if headersSent {
		return ErrHeadersAlreadySent
	}

	if responseHeaders == nil {
		responseHeaders = make(map[string][][]byte)
	}
	responseHeaders[string(name)] = values
	return nil
}

// Trailer sets a response trailer with one or more values.
// Trailers can be set at any time (they are sent after the body).
func Trailer(name []byte, values ...[]byte) error {
	mu.Lock()
	defer mu.Unlock()

	if responseTrailers == nil {
		responseTrailers = make(map[string][][]byte)
	}
	responseTrailers[string(name)] = values
	return nil
}

// GetStatus returns the current status code and message. Used by the runtime.
func GetStatus() (int, []byte) {
	mu.Lock()
	defer mu.Unlock()
	return statusCode, statusMessage
}

// GetHeaders returns the current response headers. Used by the runtime.
func GetHeaders() map[string][][]byte {
	mu.Lock()
	defer mu.Unlock()
	if responseHeaders == nil {
		return nil
	}
	result := make(map[string][][]byte, len(responseHeaders))
	for k, v := range responseHeaders {
		result[k] = v
	}
	return result
}

// GetTrailers returns the current response trailers. Used by the runtime.
func GetTrailers() map[string][][]byte {
	mu.Lock()
	defer mu.Unlock()
	if responseTrailers == nil {
		return nil
	}
	result := make(map[string][][]byte, len(responseTrailers))
	for k, v := range responseTrailers {
		result[k] = v
	}
	return result
}

// Reset clears the response state. Used for testing.
func Reset() {
	mu.Lock()
	defer mu.Unlock()
	statusSet = false
	headersSent = false
	statusCode = 0
	statusMessage = nil
	responseHeaders = nil
	responseTrailers = nil
}
