package hub

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// ErrNoRollbackAvailable is returned when no previous version exists.
var ErrNoRollbackAvailable = errors.New("no rollback version available")

// ErrRollbackHashMismatch is returned when a rebuilt binary's hash does
// not match the expected value.
var ErrRollbackHashMismatch = errors.New("rollback hash mismatch after rebuild")

// RollbackConfig controls rollback behaviour.
type RollbackConfig struct {
	// MaxOlderVersions is the number of older versions to keep as diffs.
	// Default is 1.
	MaxOlderVersions int
}

// RollbackManager keeps configured number of older versions as compressed
// diffs. Rollback rebuilds from diff. During replication both versions
// are kept as full binaries; conversion to diff happens only after the
// new version is switched to active.
type RollbackManager struct {
	mu      sync.Mutex
	storage *Storage
	version *VersionTracker
	cfg     RollbackConfig
	// diffDir stores compressed diffs for older versions.
	diffDir []byte
}

// NewRollbackManager creates a manager backed by the given storage.
func NewRollbackManager(storage *Storage, vt *VersionTracker, cfg RollbackConfig) *RollbackManager {
	if cfg.MaxOlderVersions <= 0 {
		cfg.MaxOlderVersions = 1
	}
	diffDir := filepath.Join(string(storage.Dir()), ".diffs")
	_ = os.MkdirAll(diffDir, 0o700)
	return &RollbackManager{
		storage: storage,
		version: vt,
		cfg:     cfg,
		diffDir: []byte(diffDir),
	}
}

// diffPath returns the path for a stored diff identified by logical name,
// base hash, and target hash.
func (rm *RollbackManager) diffPath(logicalName []byte, fromHash, toHash [32]byte) string {
	return filepath.Join(string(rm.diffDir), string(logicalName)+"."+hashHex(fromHash)+"."+hashHex(toHash)+".diff")
}

// ConvertTooDiff converts a full old binary to a compressed diff relative
// to the current active version. This should be called after the new
// version has been activated. The old full binary is removed from storage
// after the diff is saved.
func (rm *RollbackManager) ConvertToDiff(logicalName []byte, oldHash [32]byte) error {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	activeHash, ok := rm.version.ActiveVersion(logicalName)
	if !ok {
		return ErrNoRollbackAvailable
	}
	if activeHash == oldHash {
		// Can't diff against itself.
		return nil
	}

	activeContent, err := rm.storage.Load(logicalName, activeHash)
	if err != nil {
		return err
	}

	oldContent, err := rm.storage.Load(logicalName, oldHash)
	if err != nil {
		return err
	}

	diff, err := ComputeDiff(activeContent, oldContent)
	if err != nil {
		return err
	}

	diffPath := rm.diffPath(logicalName, activeHash, oldHash)
	dir := filepath.Dir(diffPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(diffPath, diff, 0o600); err != nil {
		return err
	}

	// Remove the full old binary now that we have the diff.
	return rm.storage.Remove(logicalName, oldHash)
}

// Rollback rebuilds the previous version from its diff and stores it
// as the active binary. It returns the hash of the rolled-back version.
func (rm *RollbackManager) Rollback(logicalName []byte) ([32]byte, error) {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	activeHash, ok := rm.version.ActiveVersion(logicalName)
	if !ok {
		return [32]byte{}, ErrNoRollbackAvailable
	}

	// Look for a diff from active to any older version.
	pattern := filepath.Join(string(rm.diffDir), string(logicalName)+"."+hashHex(activeHash)+".*.diff")
	matches, err := filepath.Glob(pattern)
	if err != nil || len(matches) == 0 {
		return [32]byte{}, ErrNoRollbackAvailable
	}

	// Use the first match (most recent diff).
	diffPath := matches[0]
	diffData, err := os.ReadFile(diffPath)
	if err != nil {
		return [32]byte{}, err
	}

	activeContent, err := rm.storage.Load(logicalName, activeHash)
	if err != nil {
		return [32]byte{}, err
	}

	oldContent, err := ApplyDiff(activeContent, diffData)
	if err != nil {
		return [32]byte{}, err
	}

	oldHash := sha256.Sum256(oldContent)

	// Store the rebuilt binary.
	if err := rm.storage.Store([]byte("rollback"), logicalName, oldContent, oldHash); err != nil {
		return [32]byte{}, err
	}

	// Clean up the diff file.
	_ = os.Remove(diffPath)

	return oldHash, nil
}

// PruneOldVersions removes diffs beyond the configured maximum. It keeps
// the most recent MaxOlderVersions diffs per logical name.
func (rm *RollbackManager) PruneOldVersions(logicalName []byte) error {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	pattern := filepath.Join(string(rm.diffDir), string(logicalName)+".*.diff")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return err
	}

	if len(matches) <= rm.cfg.MaxOlderVersions {
		return nil
	}

	// Remove oldest diffs (matches are in filesystem order; remove from front).
	toRemove := len(matches) - rm.cfg.MaxOlderVersions
	for i := 0; i < toRemove; i++ {
		_ = os.Remove(matches[i])
	}
	return nil
}

// HasDiff reports whether a diff exists for the given version transition.
func (rm *RollbackManager) HasDiff(logicalName []byte, fromHash, toHash [32]byte) bool {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	_, err := os.Stat(rm.diffPath(logicalName, fromHash, toHash))
	return err == nil
}
