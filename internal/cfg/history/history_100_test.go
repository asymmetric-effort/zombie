package history

import (
	"os"
	"path/filepath"
	"testing"
)

// TestScheduleStoreLoadReadError verifies that load returns a non-nil error
// when os.ReadFile fails with something other than "not exist" (e.g. permission
// denied).
func TestScheduleStoreLoadReadError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sched")
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}

	// Create the schedule.dat file, then remove read permission.
	datFile := filepath.Join(path, "schedule.dat")
	if err := os.WriteFile(datFile, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(datFile, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(datFile, 0o600) // restore for cleanup

	_, err := NewScheduleStore([]byte(path))
	if err == nil {
		t.Error("expected error for unreadable schedule.dat")
	}
}
