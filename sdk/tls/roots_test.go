package tls

import (
	"testing"
)

func TestRootCAs(t *testing.T) {
	pool := RootCAs()
	if pool == nil {
		t.Fatal("RootCAs returned nil")
	}

	// The Mozilla bundle should contain many certificates.
	subjects := pool.Subjects()
	if len(subjects) == 0 {
		t.Fatal("RootCAs pool has no certificates")
	}

	// Expect at least 50 root CAs in the Mozilla bundle.
	if len(subjects) < 50 {
		t.Errorf("expected at least 50 root CAs, got %d", len(subjects))
	}
}

func TestRootCAsIdempotent(t *testing.T) {
	pool1 := RootCAs()
	pool2 := RootCAs()
	if pool1 != pool2 {
		t.Error("RootCAs should return the same pool on repeated calls")
	}
}

func TestRootCAsRaw(t *testing.T) {
	raw := RootCAsRaw()
	if len(raw) == 0 {
		t.Fatal("RootCAsRaw returned empty bytes")
	}

	// Should start with a PEM header.
	if len(raw) < 27 {
		t.Fatal("RootCAsRaw too short")
	}
}

func TestCACertPEMEmbedded(t *testing.T) {
	if len(caCertPEM) == 0 {
		t.Fatal("embedded CA cert PEM is empty")
	}
}
