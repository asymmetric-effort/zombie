package secrets

import (
	"testing"
)

func TestNewValue(t *testing.T) {
	defer Reset()
	v := NewValue([]byte("my secret"))
	data, err := v.Bytes()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(data) != "my secret" {
		t.Errorf("expected 'my secret', got %q", data)
	}
}

func TestValueDestroy(t *testing.T) {
	defer Reset()
	v := NewValue([]byte("secret"))
	v.Destroy()

	if !v.IsDestroyed() {
		t.Error("expected value to be destroyed")
	}

	_, err := v.Bytes()
	if err != ErrDestroyed {
		t.Errorf("expected ErrDestroyed, got %v", err)
	}
}

func TestDestroyZerosBytes(t *testing.T) {
	defer Reset()
	original := []byte("secret data")
	v := NewValue(original)

	// Get the internal bytes.
	data, _ := v.Bytes()
	v.Destroy()

	// All bytes should be zero.
	for i, b := range data {
		if b != 0 {
			t.Errorf("byte %d not zeroed: %d", i, b)
		}
	}
}

func TestDestroyIdempotent(t *testing.T) {
	defer Reset()
	v := NewValue([]byte("secret"))
	v.Destroy()
	v.Destroy() // Should not panic.

	if !v.IsDestroyed() {
		t.Error("expected value to remain destroyed")
	}
}

func TestCopySharesState(t *testing.T) {
	defer Reset()
	v1 := NewValue([]byte("shared secret"))
	v2 := v1.Copy()

	// Both should return the same data.
	d1, _ := v1.Bytes()
	d2, _ := v2.Bytes()
	if string(d1) != string(d2) {
		t.Error("copies should share the same data")
	}

	// Destroying one destroys the other.
	v1.Destroy()
	if !v2.IsDestroyed() {
		t.Error("copy should be destroyed when original is destroyed")
	}
	_, err := v2.Bytes()
	if err != ErrDestroyed {
		t.Errorf("expected ErrDestroyed from copy, got %v", err)
	}
}

func TestNewValueCopiesInput(t *testing.T) {
	defer Reset()
	input := []byte("secret")
	v := NewValue(input)
	input[0] = 'X' // Mutate original.

	data, _ := v.Bytes()
	if string(data) != "secret" {
		t.Error("mutation of input should not affect Value")
	}
}

func TestGetNotFound(t *testing.T) {
	defer Reset()
	_, err := Get([]byte("missing"))
	if err != ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestSetAndGet(t *testing.T) {
	defer Reset()
	v := NewValue([]byte("my secret"))
	err := Set([]byte("api_key"), v, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, err := Get([]byte("api_key"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	data, _ := got.Bytes()
	if string(data) != "my secret" {
		t.Errorf("expected 'my secret', got %q", data)
	}
}

func TestSetWithEncrypt(t *testing.T) {
	defer Reset()
	v := NewValue([]byte("encrypted secret"))
	err := Set([]byte("db_password"), v, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, err := Get([]byte("db_password"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	data, _ := got.Bytes()
	if string(data) != "encrypted secret" {
		t.Errorf("expected 'encrypted secret', got %q", data)
	}
}

func TestSetDestroyedValue(t *testing.T) {
	defer Reset()
	v := NewValue([]byte("secret"))
	v.Destroy()

	err := Set([]byte("key"), v, false)
	if err != ErrDestroyed {
		t.Errorf("expected ErrDestroyed, got %v", err)
	}
}

func TestList(t *testing.T) {
	defer Reset()
	_ = Set([]byte("key1"), NewValue([]byte("v1")), false)
	_ = Set([]byte("key2"), NewValue([]byte("v2")), true)

	names, err := List()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(names) != 2 {
		t.Fatalf("expected 2 names, got %d", len(names))
	}

	found := make(map[string]bool)
	for _, n := range names {
		found[string(n)] = true
	}
	if !found["key1"] || !found["key2"] {
		t.Error("missing expected secret names")
	}
}

func TestListEmpty(t *testing.T) {
	defer Reset()
	names, err := List()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(names) != 0 {
		t.Errorf("expected 0 names, got %d", len(names))
	}
}

func TestDestroyAll(t *testing.T) {
	defer Reset()
	v1 := NewValue([]byte("secret1"))
	v2 := NewValue([]byte("secret2"))
	v3 := NewValue([]byte("secret3"))

	DestroyAll()

	if !v1.IsDestroyed() {
		t.Error("v1 should be destroyed")
	}
	if !v2.IsDestroyed() {
		t.Error("v2 should be destroyed")
	}
	if !v3.IsDestroyed() {
		t.Error("v3 should be destroyed")
	}
}

func TestDestroyAllIdempotent(t *testing.T) {
	defer Reset()
	_ = NewValue([]byte("secret"))
	DestroyAll()
	DestroyAll() // Should not panic.
}

func TestReset(t *testing.T) {
	_ = Set([]byte("key"), NewValue([]byte("val")), false)
	Reset()

	names, _ := List()
	if len(names) != 0 {
		t.Error("expected empty store after Reset")
	}
}
