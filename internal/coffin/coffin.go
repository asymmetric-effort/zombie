// Package coffin provides Go bindings to libcoffin via cgo.
//
// These bindings wrap the C interface declared in coffin.h, converting
// C error codes to Go errors and providing Go-idiomatic types.
//
// Build constraint: requires libcoffin.a to be built and available,
// and the "cgo_coffin" build tag to be set. Since libcoffin is built
// with Clang/libc++ which embeds ELF linker option sections, the Go
// toolchain also requires CGO_LDFLAGS_ALLOW='.*'.
//
//go:build cgo_coffin

package coffin

/*
#cgo CFLAGS: -I${SRCDIR}/../../libcoffin/include
#cgo LDFLAGS: -L${SRCDIR}/../../libcoffin/build -lcoffin -lc++ -lc++abi -lm
#include "coffin/coffin.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

// Error codes returned by libcoffin.
var (
	// ErrInvalidArgument indicates an invalid argument was passed to libcoffin.
	ErrInvalidArgument = errors.New("coffin: invalid argument")

	// ErrNotFound indicates the requested container was not found.
	ErrNotFound = errors.New("coffin: not found")

	// ErrAlreadyExists indicates a container with the given ID already exists.
	ErrAlreadyExists = errors.New("coffin: already exists")

	// ErrInternal indicates an internal error in libcoffin.
	ErrInternal = errors.New("coffin: internal error")
)

// convertError converts a C error code to a Go error.
func convertError(rc C.int) error {
	switch rc {
	case C.COFFIN_OK:
		return nil
	case C.COFFIN_ERR_INVALID_ARGUMENT:
		return ErrInvalidArgument
	case C.COFFIN_ERR_NOT_FOUND:
		return ErrNotFound
	case C.COFFIN_ERR_ALREADY_EXISTS:
		return ErrAlreadyExists
	case C.COFFIN_ERR_INTERNAL:
		return ErrInternal
	default:
		return fmt.Errorf("coffin: unknown error code %d", int(rc))
	}
}

// Create creates a container without starting it.
func Create(id []byte, bundlePath []byte) error {
	cID := C.CString(string(id))
	defer C.free(unsafe.Pointer(cID))
	cPath := C.CString(string(bundlePath))
	defer C.free(unsafe.Pointer(cPath))

	return convertError(C.coffin_create(cID, cPath))
}

// Start starts the binary in a previously created container.
func Start(id []byte) error {
	cID := C.CString(string(id))
	defer C.free(unsafe.Pointer(cID))

	return convertError(C.coffin_start(cID))
}

// Run creates and starts a container in one step.
func Run(id []byte, bundlePath []byte) error {
	cID := C.CString(string(id))
	defer C.free(unsafe.Pointer(cID))
	cPath := C.CString(string(bundlePath))
	defer C.free(unsafe.Pointer(cPath))

	return convertError(C.coffin_run(cID, cPath))
}

// State reports the state of a container as a byte slice.
func State(id []byte) ([]byte, error) {
	cID := C.CString(string(id))
	defer C.free(unsafe.Pointer(cID))

	buf := make([]byte, 4096)
	rc := C.coffin_state(cID, (*C.char)(unsafe.Pointer(&buf[0])), C.int(len(buf)))
	if err := convertError(rc); err != nil {
		return nil, err
	}

	// Find null terminator.
	for i, b := range buf {
		if b == 0 {
			return buf[:i], nil
		}
	}
	return buf, nil
}

// List returns a list of all container IDs as byte slices.
func List() ([][]byte, error) {
	buf := make([]byte, 65536)
	rc := C.coffin_list((*C.char)(unsafe.Pointer(&buf[0])), C.int(len(buf)))
	if err := convertError(rc); err != nil {
		return nil, err
	}

	// Find null terminator.
	var end int
	for i, b := range buf {
		if b == 0 {
			end = i
			break
		}
	}

	if end == 0 {
		return nil, nil
	}

	// Split by newline.
	var result [][]byte
	start := 0
	for i := 0; i < end; i++ {
		if buf[i] == '\n' {
			result = append(result, append([]byte(nil), buf[start:i]...))
			start = i + 1
		}
	}
	if start < end {
		result = append(result, append([]byte(nil), buf[start:end]...))
	}
	return result, nil
}

// Kill sends a signal to a container.
func Kill(id []byte, signal int) error {
	cID := C.CString(string(id))
	defer C.free(unsafe.Pointer(cID))

	return convertError(C.coffin_kill(cID, C.int(signal)))
}

// Delete removes a container and all of its resources.
func Delete(id []byte, force bool) error {
	cID := C.CString(string(id))
	defer C.free(unsafe.Pointer(cID))

	forceInt := 0
	if force {
		forceInt = 1
	}

	return convertError(C.coffin_delete(cID, C.int(forceInt)))
}

// SetMemoryLimit sets the cgroup v2 memory limit for a container.
func SetMemoryLimit(id []byte, bytes uint64) error {
	cID := C.CString(string(id))
	defer C.free(unsafe.Pointer(cID))

	return convertError(C.coffin_set_memory_limit(cID, C.ulonglong(bytes)))
}

// SetCPULimit sets the cgroup v2 CPU bandwidth limit for a container.
func SetCPULimit(id []byte, quotaUsec uint64, periodUsec uint64) error {
	cID := C.CString(string(id))
	defer C.free(unsafe.Pointer(cID))

	return convertError(C.coffin_set_cpu_limit(cID, C.ulonglong(quotaUsec), C.ulonglong(periodUsec)))
}

// SendFd sends file descriptors over a Unix domain socket.
func SendFd(socketFd int, fds []int) error {
	if len(fds) == 0 {
		return ErrInvalidArgument
	}
	cFds := make([]C.int, len(fds))
	for i, fd := range fds {
		cFds[i] = C.int(fd)
	}
	return convertError(C.coffin_send_fd(C.int(socketFd), &cFds[0], C.int(len(fds))))
}

// RecvFd receives file descriptors from a Unix domain socket.
func RecvFd(socketFd int, count int) ([]int, error) {
	if count <= 0 {
		return nil, ErrInvalidArgument
	}
	cFds := make([]C.int, count)
	rc := C.coffin_recv_fd(C.int(socketFd), &cFds[0], C.int(count))
	if err := convertError(rc); err != nil {
		return nil, err
	}
	result := make([]int, count)
	for i := 0; i < count; i++ {
		result[i] = int(cFds[i])
	}
	return result, nil
}

// SetLogSocket configures the Unix domain socket path for log delivery.
func SetLogSocket(path []byte) error {
	cPath := C.CString(string(path))
	defer C.free(unsafe.Pointer(cPath))
	return convertError(C.coffin_set_log_socket(cPath))
}

// SetStatsSocket configures the Unix domain socket path for stats delivery.
func SetStatsSocket(path []byte) error {
	cPath := C.CString(string(path))
	defer C.free(unsafe.Pointer(cPath))
	return convertError(C.coffin_set_stats_socket(cPath))
}
