package merkle

import (
	"testing"
)

// TestPersistMkdirAllError verifies that persist returns an error when
// MkdirAll fails (e.g. parent path is not a directory).
func TestPersistMkdirAllError(t *testing.T) {
	// Create a store with a path under /dev/null which is not a directory.
	s := &Store{
		tree: NewTree(),
		path: []byte("/dev/null/impossible/store.dat"),
	}
	s.tree.Set([]byte("key"), []byte("val"))

	err := s.Set([]byte("key2"), []byte("val2"))
	if err == nil {
		t.Error("expected error from persist when MkdirAll fails")
	}
}
