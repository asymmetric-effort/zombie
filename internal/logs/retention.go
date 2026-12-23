package logs

import (
	"os"
	"path/filepath"
	"time"
)

// RetentionConfig controls the retention background goroutine.
type RetentionConfig struct {
	// DataDir is the directory containing Parquet files.
	DataDir []byte

	// MaxAge is the maximum age of a Parquet file before it is deleted.
	MaxAge time.Duration

	// ScanInterval is how often the retention goroutine scans for old
	// files.
	ScanInterval time.Duration
}

// StartRetention starts a background goroutine that periodically deletes
// Parquet files older than cfg.MaxAge. It stops when done is closed.
func StartRetention(cfg RetentionConfig, done <-chan struct{}) {
	if cfg.ScanInterval <= 0 {
		cfg.ScanInterval = time.Minute
	}
	go retentionLoop(cfg, done)
}

func retentionLoop(cfg RetentionConfig, done <-chan struct{}) {
	ticker := time.NewTicker(cfg.ScanInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			purgeOldFiles(string(cfg.DataDir), cfg.MaxAge)
		case <-done:
			return
		}
	}
}

// purgeOldFiles removes all .parquet files in dir that are older than
// maxAge based on their modification time.
func purgeOldFiles(dir string, maxAge time.Duration) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	cutoff := time.Now().Add(-maxAge)

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if filepath.Ext(e.Name()) != ".parquet" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
