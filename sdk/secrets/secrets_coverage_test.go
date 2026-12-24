package secrets

import (
	"runtime"
	"testing"
	"time"
)

func TestNewValueGCFinalizer(t *testing.T) {
	defer Reset()
	data := []byte("gc me")
	v := NewValue(data)
	state := v.state
	v = nil
	_ = v
	runtime.GC()
	time.Sleep(10 * time.Millisecond)
	runtime.GC()
	time.Sleep(10 * time.Millisecond)
	state.mu.Lock()
	destroyed := state.destroyed
	allZero := true
	for _, b := range state.data {
		if b != 0 {
			allZero = false
			break
		}
	}
	state.mu.Unlock()
	if destroyed && !allZero {
		t.Error("finalizer marked destroyed but bytes not zeroed")
	}
}

func TestNewValueGCFinalizerAlreadyDestroyed(t *testing.T) {
	defer Reset()
	v := NewValue([]byte("already destroyed"))
	state := v.state
	v.Destroy()
	v = nil
	_ = v
	runtime.GC()
	time.Sleep(10 * time.Millisecond)
	runtime.GC()
	time.Sleep(10 * time.Millisecond)
	state.mu.Lock()
	defer state.mu.Unlock()
	if !state.destroyed {
		t.Error("state should still be destroyed")
	}
}

func TestNewValueEmptyData(t *testing.T) {
	defer Reset()
	v := NewValue([]byte{})
	data, err := v.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 0 {
		t.Errorf("expected empty, got %d bytes", len(data))
	}
	v.Destroy()
}

func TestNewValueNilData(t *testing.T) {
	defer Reset()
	v := NewValue(nil)
	data, err := v.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 0 {
		t.Errorf("expected empty, got %d bytes", len(data))
	}
	v.Destroy()
}

func TestTrackValueMultiple(t *testing.T) {
	defer Reset()
	v1 := NewValue([]byte("a"))
	v2 := NewValue([]byte("b"))
	v3 := NewValue([]byte("c"))
	trackedMu.Lock()
	count := len(trackedValues)
	trackedMu.Unlock()
	if count < 3 {
		t.Errorf("expected at least 3, got %d", count)
	}
	DestroyAll()
	if !v1.IsDestroyed() || !v2.IsDestroyed() || !v3.IsDestroyed() {
		t.Error("all should be destroyed")
	}
}
