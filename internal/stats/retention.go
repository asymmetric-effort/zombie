package stats

import (
	"log"
	"os"
	"path/filepath"
	"time"
)

// Retention deletes Parquet files older than a configurable retention time.
// Files are stored in a configurable directory and survive restarts.
type Retention struct {
	dataDir   []byte
	retention time.Duration
}

// NewRetention creates a Retention with the given data directory and maximum
// file age.
func NewRetention(dataDir []byte, retention time.Duration) *Retention {
	return &Retention{
		dataDir:   dataDir,
		retention: retention,
	}
}

// Cleanup scans the data directory and deletes Parquet files older than the
// retention time. It returns the number of files deleted and any error
// encountered during the scan (individual file errors are logged but do not
// stop the scan).
func (r *Retention) Cleanup() (int, error) {
	deleted := 0
	cutoff := time.Now().Add(-r.retention)

	err := filepath.Walk(string(r.dataDir), func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		if filepath.Ext(path) != ".parquet" {
			return nil
		}
		if info.ModTime().Before(cutoff) {
			if removeErr := os.Remove(path); removeErr != nil {
				log.Printf("stats: retention: failed to remove %s: %v", path, removeErr)
			} else {
				deleted++
			}
		}
		return nil
	})
	return deleted, err
}

// Run periodically runs Cleanup at the given interval until done is closed.
func (r *Retention) Run(done <-chan struct{}, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if deleted, err := r.Cleanup(); err != nil {
				log.Printf("stats: retention scan error: %v", err)
			} else if deleted > 0 {
				log.Printf("stats: retention deleted %d files", deleted)
			}
		}
	}
}
