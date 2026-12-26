// Package internal provides SDK internals for scope and socket management.
//
// This package is not importable by function code. Go enforces this:
// internal packages are only importable by their parent package tree.
package internal

import (
	"context"
	"sync"
)

var (
	// mu protects all scope variables.
	mu sync.Mutex

	// Ctx is the context for the current invocation.
	Ctx context.Context

	// In is the channel that carries inbound data (request bytes).
	In <-chan []byte

	// Out is the channel that carries outbound data (response bytes).
	Out chan<- []byte

	// Done is the channel that carries the final result of the invocation.
	Done chan error

	// ActiveConn is the active connection for the current invocation.
	// Other SDK packages use this to access the logs, stats, and cfg sockets.
	ActiveConn *Conn
)

// Bind sets the scope variables for the current invocation.
// The decorator calls this once before starting the entry point.
func Bind(ctx context.Context, in <-chan []byte, out chan<- []byte, done chan error) {
	mu.Lock()
	defer mu.Unlock()
	Ctx = ctx
	In = in
	Out = out
	Done = done
}

// Finish sends the result to the done channel exactly once.
// The first call wins; later calls are silently dropped.
func Finish(err error) {
	select {
	case Done <- err:
	default:
	}
}

// Reset clears the scope variables. Used for testing.
func Reset() {
	mu.Lock()
	defer mu.Unlock()
	Ctx = nil
	In = nil
	Out = nil
	Done = nil
	ActiveConn = nil
}
