package version

import (
	"testing"
)

// TestCopyBytesNil verifies copyBytes returns nil for nil input.
func TestCopyBytesNil(t *testing.T) {
	got := copyBytes(nil)
	if got != nil {
		t.Errorf("copyBytes(nil) = %v, want nil", got)
	}
}
