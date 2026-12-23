package logs

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestPurgeOldFilesDeletesExpired verifies that files older than maxAge
// are removed.
func TestPurgeOldFilesDeletesExpired(t *testing.T) {
	dir := t.TempDir()

	// Create a file and backdate its modification time.
	oldFile := filepath.Join(dir, "old-logger-1.parquet")
	if err := os.WriteFile(oldFile, []byte("old data"), 0o600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(oldFile, past, past); err != nil {
		t.Fatal(err)
	}

	// Create a recent file.
	newFile := filepath.Join(dir, "new-logger-2.parquet")
	if err := os.WriteFile(newFile, []byte("new data"), 0o600); err != nil {
		t.Fatal(err)
	}

	purgeOldFiles(dir, 1*time.Hour)

	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Error("old file should have been deleted")
	}
	if _, err := os.Stat(newFile); err != nil {
		t.Error("new file should still exist")
	}
}

// TestPurgeOldFilesIgnoresNonParquet verifies that non-.parquet files are
// not deleted even if old.
func TestPurgeOldFilesIgnoresNonParquet(t *testing.T) {
	dir := t.TempDir()

	txtFile := filepath.Join(dir, "data.txt")
	if err := os.WriteFile(txtFile, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(txtFile, past, past); err != nil {
		t.Fatal(err)
	}

	purgeOldFiles(dir, 1*time.Hour)

	if _, err := os.Stat(txtFile); err != nil {
		t.Error("non-parquet file should not be deleted")
	}
}

// TestPurgeOldFilesEmptyDir verifies no error on an empty directory.
func TestPurgeOldFilesEmptyDir(t *testing.T) {
	dir := t.TempDir()
	purgeOldFiles(dir, 1*time.Hour) // should not panic
}

// TestPurgeOldFilesNonexistentDir verifies no panic on a missing directory.
func TestPurgeOldFilesNonexistentDir(t *testing.T) {
	purgeOldFiles("/nonexistent-dir-zombie-test", 1*time.Hour) // should not panic
}

// TestStartRetentionStops verifies the retention goroutine exits when
// done is closed.
func TestStartRetentionStops(t *testing.T) {
	dir := t.TempDir()
	done := make(chan struct{})

	StartRetention(RetentionConfig{
		DataDir:      []byte(dir),
		MaxAge:       time.Hour,
		ScanInterval: 10 * time.Millisecond,
	}, done)

	// Let it run a few scan cycles.
	time.Sleep(50 * time.Millisecond)
	close(done)
	// Give the goroutine time to exit.
	time.Sleep(50 * time.Millisecond)
}
