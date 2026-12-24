// Package coffin provides Go bindings to libcoffin via cgo.
package coffin

import "errors"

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

// convertErrorCode converts an integer error code to a Go error.
// This is the pure Go version that does not depend on cgo.
func convertErrorCode(rc int) error {
	switch rc {
	case 0: // COFFIN_OK
		return nil
	case 1: // COFFIN_ERR_INVALID_ARGUMENT
		return ErrInvalidArgument
	case 2: // COFFIN_ERR_NOT_FOUND
		return ErrNotFound
	case 3: // COFFIN_ERR_ALREADY_EXISTS
		return ErrAlreadyExists
	case 4: // COFFIN_ERR_INTERNAL
		return ErrInternal
	default:
		return errors.New("coffin: unknown error code")
	}
}

// validateFds checks that the fd slice is valid for SendFd.
func validateFds(fds []int) error {
	if len(fds) == 0 {
		return ErrInvalidArgument
	}
	return nil
}

// validateFdCount checks that the count is valid for RecvFd.
func validateFdCount(count int) error {
	if count <= 0 {
		return ErrInvalidArgument
	}
	return nil
}
