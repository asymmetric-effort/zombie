package main

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"

	"github.com/asymmetric-effort/zombie/internal/bundles"
)

// TestStartWithoutContainers verifies that a zombied that was built without
// containers does not report that it started.
func TestStartWithoutContainers(t *testing.T) {
	root := rootCmd()
	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs([]string{"start", "--bundle-dir", filepath.Join(t.TempDir(), "bundles")})
	if err := root.Execute(); !errors.Is(err, bundles.ErrNotEmbedded) {
		t.Errorf("start = %v, want ErrNotEmbedded", err)
	}
	if bytes.Contains(output.Bytes(), []byte("zombied started")) {
		t.Error("zombied reported that it started")
	}
}
