package request

import (
	"testing"

	"github.com/asymmetric-effort/zombie/sdk/internal"
)

// TestHeaderNilHeaders verifies Header returns nil when headers map is nil.
func TestHeaderNilHeaders(t *testing.T) {
	internal.Reset()
	Reset()

	got := Header([]byte("X-Custom"))
	if got != nil {
		t.Errorf("Header() = %v, want nil when headers is nil", got)
	}
}
