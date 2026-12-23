package runtime

import (
	"errors"
	"strings"
	"testing"
)

func TestDecorateSuccess(t *testing.T) {
	run := Decorate(func() error {
		return nil
	})

	code, err := run()
	if code != 0 {
		t.Errorf("expected exit code 0, got %d", code)
	}
	if err != nil {
		t.Errorf("expected nil error, got %v", err)
	}
}

func TestDecorateError(t *testing.T) {
	expectedErr := errors.New("something failed")
	run := Decorate(func() error {
		return expectedErr
	})

	code, err := run()
	if code != 1 {
		t.Errorf("expected exit code 1, got %d", code)
	}
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if err.Error() != expectedErr.Error() {
		t.Errorf("expected %q, got %q", expectedErr.Error(), err.Error())
	}
}

func TestDecoratePanic(t *testing.T) {
	run := Decorate(func() error {
		panic("test panic in entry point")
	})

	code, err := run()
	if code != 1 {
		t.Errorf("expected exit code 1, got %d", code)
	}
	if err == nil {
		t.Fatal("expected error from panic, got nil")
	}
	if !strings.Contains(err.Error(), "panic") {
		t.Errorf("expected panic in error message, got %q", err.Error())
	}
}

func TestDecorateMultipleCalls(t *testing.T) {
	callCount := 0
	run := Decorate(func() error {
		callCount++
		return nil
	})

	code1, err1 := run()
	if code1 != 0 || err1 != nil {
		t.Errorf("first call: code=%d, err=%v", code1, err1)
	}

	code2, err2 := run()
	if code2 != 0 || err2 != nil {
		t.Errorf("second call: code=%d, err=%v", code2, err2)
	}

	if callCount != 2 {
		t.Errorf("expected 2 calls, got %d", callCount)
	}
}
