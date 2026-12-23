package stats

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRetentionDeletesOldFiles(t *testing.T) {
	tmpDir := t.TempDir()
	nsDir := filepath.Join(tmpDir, "test-ns")
	if err := os.MkdirAll(nsDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// Create a file and backdate its modification time.
	oldFile := filepath.Join(nsDir, "stats-old.parquet")
	if err := os.WriteFile(oldFile, []byte("old data"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(oldFile, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	// Create a recent file.
	newFile := filepath.Join(nsDir, "stats-new.parquet")
	if err := os.WriteFile(newFile, []byte("new data"), 0o600); err != nil {
		t.Fatal(err)
	}

	ret := NewRetention([]byte(tmpDir), 24*time.Hour)
	deleted, err := ret.Cleanup()
	if err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if deleted != 1 {
		t.Errorf("expected 1 deleted, got %d", deleted)
	}

	// Old file should be gone.
	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Error("old file should have been deleted")
	}
	// New file should still exist.
	if _, err := os.Stat(newFile); err != nil {
		t.Error("new file should still exist")
	}
}

func TestRetentionIgnoresNonParquet(t *testing.T) {
	tmpDir := t.TempDir()

	// Create an old non-parquet file.
	oldFile := filepath.Join(tmpDir, "data.txt")
	if err := os.WriteFile(oldFile, []byte("not parquet"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(oldFile, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	ret := NewRetention([]byte(tmpDir), 24*time.Hour)
	deleted, err := ret.Cleanup()
	if err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if deleted != 0 {
		t.Errorf("expected 0 deleted (non-parquet), got %d", deleted)
	}
}

func TestRetentionEmptyDir(t *testing.T) {
	tmpDir := t.TempDir()
	ret := NewRetention([]byte(tmpDir), 24*time.Hour)
	deleted, err := ret.Cleanup()
	if err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if deleted != 0 {
		t.Errorf("expected 0 deleted, got %d", deleted)
	}
}

func TestRetentionKeepsRecentFiles(t *testing.T) {
	tmpDir := t.TempDir()

	recentFile := filepath.Join(tmpDir, "stats-recent.parquet")
	if err := os.WriteFile(recentFile, []byte("recent"), 0o600); err != nil {
		t.Fatal(err)
	}

	ret := NewRetention([]byte(tmpDir), 24*time.Hour)
	deleted, err := ret.Cleanup()
	if err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if deleted != 0 {
		t.Errorf("expected 0 deleted for recent files, got %d", deleted)
	}
	if _, err := os.Stat(recentFile); err != nil {
		t.Error("recent file should still exist")
	}
}

func TestRetentionNestedNamespaces(t *testing.T) {
	tmpDir := t.TempDir()

	// Create files in multiple namespace directories.
	for _, ns := range []string{"svc-a", "svc-b"} {
		nsDir := filepath.Join(tmpDir, ns)
		if err := os.MkdirAll(nsDir, 0o700); err != nil {
			t.Fatal(err)
		}
		oldFile := filepath.Join(nsDir, "stats-old.parquet")
		if err := os.WriteFile(oldFile, []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
		oldTime := time.Now().Add(-48 * time.Hour)
		if err := os.Chtimes(oldFile, oldTime, oldTime); err != nil {
			t.Fatal(err)
		}
	}

	ret := NewRetention([]byte(tmpDir), 24*time.Hour)
	deleted, err := ret.Cleanup()
	if err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if deleted != 2 {
		t.Errorf("expected 2 deleted, got %d", deleted)
	}
}
