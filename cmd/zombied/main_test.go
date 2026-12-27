package main

import (
	"bytes"
	"errors"
	"io"
	"os"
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

// TestRuntimeSocketError verifies that the runtime takes the path of its socket
// from the environment, and fails if it cannot listen there.
func TestRuntimeSocketError(t *testing.T) {
	socket := filepath.Join(os.DevNull, "zombied.sock")
	t.Setenv("ZOMBIE_RUNTIME_SOCKET", socket)
	t.Setenv("ZOMBIE_RUNTIME_HEALTH_PORT", "0")
	root := rootCmd()
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"runtime"})
	var pathError *os.PathError
	if err := root.Execute(); !errors.As(err, &pathError) || pathError.Path != os.DevNull {
		t.Errorf("runtime = %v, want an error about %s", err, os.DevNull)
	}
}
