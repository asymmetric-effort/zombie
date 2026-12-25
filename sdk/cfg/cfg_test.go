package cfg

import (
	"testing"
)

func TestGetNotFound(t *testing.T) {
	defer Reset()
	_, err := Get([]byte("missing"))
	if err != ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestSetAndGet(t *testing.T) {
	defer Reset()

	key := []byte("app.timeout")
	value := []byte("30s")

	err := Set(key, value)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, err := Get(key)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(got) != string(value) {
		t.Errorf("expected %q, got %q", value, got)
	}
}

func TestSetOverwrite(t *testing.T) {
	defer Reset()

	key := []byte("app.timeout")
	err := Set(key, []byte("30s"))
	if err != nil {
		t.Fatal(err)
	}

	err = Set(key, []byte("60s"))
	if err != nil {
		t.Fatal(err)
	}

	got, err := Get(key)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "60s" {
		t.Errorf("expected '60s', got %q", got)
	}
}

func TestDelete(t *testing.T) {
	defer Reset()

	key := []byte("app.timeout")
	err := Set(key, []byte("30s"))
	if err != nil {
		t.Fatal(err)
	}

	err = Delete(key)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err = Get(key)
	if err != ErrNotFound {
		t.Errorf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestDeleteNotFound(t *testing.T) {
	defer Reset()
	err := Delete([]byte("missing"))
	if err != ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestList(t *testing.T) {
	defer Reset()

	_ = Set([]byte("key1"), []byte("val1"))
	_ = Set([]byte("key2"), []byte("val2"))
	_ = Set([]byte("key3"), []byte("val3"))

	keys, err := List()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(keys) != 3 {
		t.Fatalf("expected 3 keys, got %d", len(keys))
	}

	// Convert to a set for order-independent comparison.
	found := make(map[string]bool)
	for _, k := range keys {
		found[string(k)] = true
	}
	for _, expected := range []string{"key1", "key2", "key3"} {
		if !found[expected] {
			t.Errorf("missing key %q", expected)
		}
	}
}

func TestListEmpty(t *testing.T) {
	defer Reset()

	keys, err := List()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(keys) != 0 {
		t.Errorf("expected 0 keys, got %d", len(keys))
	}
}

func TestGetReturnsCopy(t *testing.T) {
	defer Reset()

	_ = Set([]byte("key"), []byte("value"))
	got, _ := Get([]byte("key"))
	got[0] = 'X' // Mutate returned value.

	got2, _ := Get([]byte("key"))
	if string(got2) != "value" {
		t.Error("mutation of returned value should not affect stored value")
	}
}

func TestSetStoresCopy(t *testing.T) {
	defer Reset()

	value := []byte("original")
	_ = Set([]byte("key"), value)
	value[0] = 'X' // Mutate original.

	got, _ := Get([]byte("key"))
	if string(got) != "original" {
		t.Error("mutation of original value should not affect stored value")
	}
}

func TestReset(t *testing.T) {
	_ = Set([]byte("key"), []byte("value"))
	Reset()

	keys, _ := List()
	if len(keys) != 0 {
		t.Error("expected empty store after Reset")
	}
}

// TestListExcludesSecrets verifies that List does not return keys marked as secrets.
func TestListExcludesSecrets(t *testing.T) {
	defer Reset()

	_ = Set([]byte("app.timeout"), []byte("30s"))
	_ = Set([]byte("db.password"), []byte("hunter2"))
	MarkSecret([]byte("db.password"))
	_ = Set([]byte("app.name"), []byte("zombie"))

	keys, err := List()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	found := make(map[string]bool)
	for _, k := range keys {
		found[string(k)] = true
	}

	if found["db.password"] {
		t.Error("List should not include secret key 'db.password'")
	}
	if !found["app.timeout"] {
		t.Error("List should include regular key 'app.timeout'")
	}
	if !found["app.name"] {
		t.Error("List should include regular key 'app.name'")
	}
	if len(keys) != 2 {
		t.Errorf("expected 2 keys, got %d", len(keys))
	}
}

// TestMarkSecretDoesNotAffectGet verifies that secrets are still accessible via Get.
func TestMarkSecretDoesNotAffectGet(t *testing.T) {
	defer Reset()

	_ = Set([]byte("secret.key"), []byte("value"))
	MarkSecret([]byte("secret.key"))

	got, err := Get([]byte("secret.key"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(got) != "value" {
		t.Errorf("expected 'value', got %q", got)
	}
}
