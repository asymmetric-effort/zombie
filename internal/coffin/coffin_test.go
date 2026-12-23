// Package coffin provides Go bindings to libcoffin via cgo.
//
// These tests verify that the Go bindings compile and that error code
// conversion works correctly. Full integration tests require the libcoffin
// static library to be built first.
//
//go:build cgo_coffin

package coffin

import (
	"errors"
	"testing"
)

// TestConvertErrorOK verifies that COFFIN_OK maps to nil.
func TestConvertErrorOK(t *testing.T) {
	err := convertError(0) // COFFIN_OK
	if err != nil {
		t.Errorf("expected nil, got %v", err)
	}
}

// TestConvertErrorInvalidArgument verifies the invalid argument mapping.
func TestConvertErrorInvalidArgument(t *testing.T) {
	err := convertError(1) // COFFIN_ERR_INVALID_ARGUMENT
	if !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("expected ErrInvalidArgument, got %v", err)
	}
}

// TestConvertErrorNotFound verifies the not found mapping.
func TestConvertErrorNotFound(t *testing.T) {
	err := convertError(2) // COFFIN_ERR_NOT_FOUND
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

// TestConvertErrorAlreadyExists verifies the already exists mapping.
func TestConvertErrorAlreadyExists(t *testing.T) {
	err := convertError(3) // COFFIN_ERR_ALREADY_EXISTS
	if !errors.Is(err, ErrAlreadyExists) {
		t.Errorf("expected ErrAlreadyExists, got %v", err)
	}
}

// TestConvertErrorInternal verifies the internal error mapping.
func TestConvertErrorInternal(t *testing.T) {
	err := convertError(4) // COFFIN_ERR_INTERNAL
	if !errors.Is(err, ErrInternal) {
		t.Errorf("expected ErrInternal, got %v", err)
	}
}

// TestConvertErrorUnknown verifies that unknown codes produce an error.
func TestConvertErrorUnknown(t *testing.T) {
	err := convertError(99)
	if err == nil {
		t.Error("expected error for unknown code, got nil")
	}
}

// TestSendFdEmptySlice verifies that SendFd rejects empty fd slices.
func TestSendFdEmptySlice(t *testing.T) {
	err := SendFd(0, nil)
	if !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("expected ErrInvalidArgument, got %v", err)
	}
}

// TestRecvFdZeroCount verifies that RecvFd rejects zero count.
func TestRecvFdZeroCount(t *testing.T) {
	_, err := RecvFd(0, 0)
	if !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("expected ErrInvalidArgument, got %v", err)
	}
}
