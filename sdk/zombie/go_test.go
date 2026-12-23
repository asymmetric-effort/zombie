package zombie

import (
	"strings"
	"testing"
	"time"

	"github.com/asymmetric-effort/zombie/sdk/internal"
)

func TestGoNormalExecution(t *testing.T) {
	done := make(chan error, 1)
	internal.Done = done
	defer internal.Reset()

	executed := make(chan struct{})
	Go(func() {
		close(executed)
	})

	select {
	case <-executed:
		// Good — function ran.
	case <-time.After(time.Second):
		t.Fatal("function did not execute")
	}
}

func TestGoPanicRecovery(t *testing.T) {
	done := make(chan error, 1)
	internal.Done = done
	defer internal.Reset()

	Go(func() {
		panic("test panic")
	})

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected error from panic")
		}
		if !strings.Contains(err.Error(), "panic: test panic") {
			t.Errorf("expected panic message, got %q", err.Error())
		}
	case <-time.After(time.Second):
		t.Fatal("did not receive error from panic")
	}
}

func TestGoFinishWithError(t *testing.T) {
	done := make(chan error, 1)
	internal.Done = done
	defer internal.Reset()

	Go(func() {
		internal.Finish(nil)
	})

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("expected nil, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("did not receive result")
	}
}

func TestGoPanicWithNonStringValue(t *testing.T) {
	done := make(chan error, 1)
	internal.Done = done
	defer internal.Reset()

	Go(func() {
		panic(42)
	})

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected error from panic")
		}
		if !strings.Contains(err.Error(), "42") {
			t.Errorf("expected panic value in message, got %q", err.Error())
		}
	case <-time.After(time.Second):
		t.Fatal("did not receive error from panic")
	}
}

func TestGoMultiplePanicsOnlyFirstWins(t *testing.T) {
	done := make(chan error, 1)
	internal.Done = done
	defer internal.Reset()

	Go(func() {
		panic("first")
	})

	select {
	case err := <-done:
		if !strings.Contains(err.Error(), "first") {
			t.Errorf("expected first panic, got %q", err.Error())
		}
	case <-time.After(time.Second):
		t.Fatal("did not receive error")
	}

	// Second panic should be silently dropped.
	Go(func() {
		panic("second")
	})

	// Give it time to run.
	time.Sleep(50 * time.Millisecond)
}
