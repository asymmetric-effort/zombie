package internal

import (
	"context"
	"errors"
	"testing"
)

func TestBind(t *testing.T) {
	ctx := context.Background()
	in := make(chan []byte, 1)
	out := make(chan []byte, 1)
	done := make(chan error, 1)

	Bind(ctx, in, out, done)

	if Ctx != ctx {
		t.Error("Ctx not bound")
	}
	if In == nil {
		t.Error("In not bound")
	}
	if Out == nil {
		t.Error("Out not bound")
	}
	if Done == nil {
		t.Error("Done not bound")
	}

	Reset()

	if Ctx != nil {
		t.Error("Ctx not reset")
	}
}

func TestFinish(t *testing.T) {
	done := make(chan error, 1)
	Done = done

	// First call should succeed.
	Finish(nil)
	err := <-done
	if err != nil {
		t.Errorf("expected nil, got %v", err)
	}

	// Second call should be silently dropped (channel full scenario).
	done2 := make(chan error, 1)
	Done = done2
	testErr := errors.New("test error")
	Finish(testErr)
	err = <-done2
	if err != testErr {
		t.Errorf("expected test error, got %v", err)
	}

	// When channel is full, Finish does not block.
	done3 := make(chan error, 1)
	Done = done3
	Finish(nil)
	Finish(errors.New("should be dropped"))
	// Only one value should be in the channel.
	err = <-done3
	if err != nil {
		t.Errorf("expected nil from first Finish, got %v", err)
	}

	Reset()
}

func TestReset(t *testing.T) {
	ctx := context.Background()
	in := make(chan []byte, 1)
	out := make(chan []byte, 1)
	done := make(chan error, 1)

	Bind(ctx, in, out, done)
	Reset()

	if Ctx != nil {
		t.Error("Ctx should be nil after Reset")
	}
	if In != nil {
		t.Error("In should be nil after Reset")
	}
	if Out != nil {
		t.Error("Out should be nil after Reset")
	}
	if Done != nil {
		t.Error("Done should be nil after Reset")
	}
}
