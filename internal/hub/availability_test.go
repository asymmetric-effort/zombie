package hub

import (
	"crypto/sha256"
	"testing"
)

// TestAvailabilityReportActive verifies reporting of active binaries.
func TestAvailabilityReportActive(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(1)

	name := []byte("myFunc")
	content := []byte("binary")
	hash := sha256.Sum256(content)
	_ = s.Store([]byte("fn.bin"), name, content, hash)
	vt.RecordVersion(name, hash, []byte("host-1"))

	ar := NewAvailabilityReporter(s, vt)

	report := ar.Report()
	if len(report) != 1 {
		t.Fatalf("got %d entries, want 1", len(report))
	}
	if !report[0].HasActive {
		t.Error("expected HasActive=true")
	}
	if report[0].HostCount != 1 {
		t.Errorf("HostCount = %d, want 1", report[0].HostCount)
	}
}

// TestAvailabilityReportEmpty verifies empty report when no binaries.
func TestAvailabilityReportEmpty(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(1)
	ar := NewAvailabilityReporter(s, vt)

	report := ar.Report()
	if len(report) != 0 {
		t.Errorf("got %d entries, want 0", len(report))
	}
}

// TestAvailabilityReportForFunction verifies per-function reporting.
func TestAvailabilityReportForFunction(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(1)

	name := []byte("fn")
	content := []byte("bin")
	hash := sha256.Sum256(content)
	_ = s.Store([]byte("fn.bin"), name, content, hash)
	vt.RecordVersion(name, hash, []byte("host-1"))
	vt.RecordVersion(name, hash, []byte("host-2"))

	ar := NewAvailabilityReporter(s, vt)

	ba := ar.ReportForFunction(name)
	if !ba.HasActive {
		t.Error("expected HasActive=true")
	}
	if ba.HostCount != 2 {
		t.Errorf("HostCount = %d, want 2", ba.HostCount)
	}
}

// TestAvailabilityIsAvailable verifies the availability check.
func TestAvailabilityIsAvailable(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(1)

	name := []byte("fn")
	content := []byte("bin")
	hash := sha256.Sum256(content)
	_ = s.Store([]byte("fn.bin"), name, content, hash)

	ar := NewAvailabilityReporter(s, vt)

	// Not available yet (no version recorded).
	if ar.IsAvailable(name) {
		t.Error("should not be available before version recorded")
	}

	vt.RecordVersion(name, hash, []byte("host-1"))

	if !ar.IsAvailable(name) {
		t.Error("should be available after version recorded")
	}
}

// TestAvailabilityPendingNotAvailable verifies pending versions are not available.
func TestAvailabilityPendingNotAvailable(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(3) // Quorum=3

	name := []byte("fn")
	content := []byte("bin")
	hash := sha256.Sum256(content)
	_ = s.Store([]byte("fn.bin"), name, content, hash)

	// Only 1 host, quorum=3, so not active.
	vt.RecordVersion(name, hash, []byte("host-1"))

	ar := NewAvailabilityReporter(s, vt)

	if ar.IsAvailable(name) {
		t.Error("should not be available when quorum not reached")
	}
}

// TestAvailabilityMultipleFunctions verifies reporting with multiple functions.
func TestAvailabilityMultipleFunctions(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(1)

	for _, name := range []string{"fn1", "fn2", "fn3"} {
		content := []byte(name + "-data")
		hash := sha256.Sum256(content)
		_ = s.Store([]byte(name+".bin"), []byte(name), content, hash)
		vt.RecordVersion([]byte(name), hash, []byte("host-1"))
	}

	ar := NewAvailabilityReporter(s, vt)
	report := ar.Report()
	if len(report) != 3 {
		t.Fatalf("got %d entries, want 3", len(report))
	}
}

// TestAvailabilityReportForUnknownFunction verifies graceful handling.
func TestAvailabilityReportForUnknownFunction(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(1)
	ar := NewAvailabilityReporter(s, vt)

	ba := ar.ReportForFunction([]byte("unknown"))
	if ba.HasActive {
		t.Error("expected HasActive=false for unknown function")
	}
	if ba.HostCount != 0 {
		t.Errorf("HostCount = %d, want 0", ba.HostCount)
	}
}
