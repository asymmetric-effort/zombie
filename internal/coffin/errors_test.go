package coffin

import (
	"errors"
	"testing"
)

func TestConvertErrorCodeOK(t *testing.T) {
	err := convertErrorCode(0)
	if err != nil {
		t.Errorf("expected nil, got %v", err)
	}
}

func TestConvertErrorCodeInvalidArgument(t *testing.T) {
	err := convertErrorCode(1)
	if !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestConvertErrorCodeNotFound(t *testing.T) {
	err := convertErrorCode(2)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestConvertErrorCodeAlreadyExists(t *testing.T) {
	err := convertErrorCode(3)
	if !errors.Is(err, ErrAlreadyExists) {
		t.Errorf("expected ErrAlreadyExists, got %v", err)
	}
}

func TestConvertErrorCodeInternal(t *testing.T) {
	err := convertErrorCode(4)
	if !errors.Is(err, ErrInternal) {
		t.Errorf("expected ErrInternal, got %v", err)
	}
}

func TestConvertErrorCodeUnknown(t *testing.T) {
	err := convertErrorCode(99)
	if err == nil {
		t.Error("expected error for unknown code, got nil")
	}
}

func TestValidateFdsEmpty(t *testing.T) {
	err := validateFds(nil)
	if !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestValidateFdsValid(t *testing.T) {
	err := validateFds([]int{1, 2, 3})
	if err != nil {
		t.Errorf("expected nil, got %v", err)
	}
}

func TestValidateFdCountZero(t *testing.T) {
	err := validateFdCount(0)
	if !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestValidateFdCountNegative(t *testing.T) {
	err := validateFdCount(-1)
	if !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestValidateFdCountValid(t *testing.T) {
	err := validateFdCount(5)
	if err != nil {
		t.Errorf("expected nil, got %v", err)
	}
}
