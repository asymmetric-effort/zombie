package hub

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// ErrNotFound is returned when a binary is not found in storage.
var ErrNotFound = errors.New("binary not found")

// ErrHashMismatch is returned when a binary's hash does not match the expected value.
var ErrHashMismatch = errors.New("hash mismatch")

// BinaryMeta holds metadata about a stored binary.
type BinaryMeta struct {
	// FileName is the original file name of the binary.
	FileName []byte
	// LogicalName is the logical function name.
	LogicalName []byte
	// Hash is the SHA-256 hash of the binary content.
	Hash [32]byte
}

// Storage manages binaries on the local filesystem. Binaries are stored
// as files in a configurable directory, indexed by logical name and hash.
// The current version is kept as a full binary ready to run.
type Storage struct {
	mu  sync.RWMutex
	dir []byte
	// index maps logical name (as string key) to a list of stored versions.
	index map[string][]BinaryMeta
}

// NewStorage creates a Storage rooted at the given directory. The directory
// is created if it does not exist. Binaries survive restart because they
// are plain files on disk.
func NewStorage(dir []byte) (*Storage, error) {
	if err := os.MkdirAll(string(dir), 0o700); err != nil {
		return nil, err
	}
	s := &Storage{
		dir:   append([]byte(nil), dir...),
		index: make(map[string][]BinaryMeta),
	}
	if err := s.scan(); err != nil {
		return nil, err
	}
	return s, nil
}

// Dir returns the storage directory path.
func (s *Storage) Dir() []byte {
	return s.dir
}

// binaryPath returns the filesystem path for a binary identified by its
// logical name and hash.
func (s *Storage) binaryPath(logicalName []byte, hash [32]byte) string {
	return filepath.Join(string(s.dir), string(logicalName), hashHex(hash))
}

// Store writes a binary to disk and updates the index. The hash is
// verified against the content; ErrHashMismatch is returned on mismatch.
func (s *Storage) Store(fileName, logicalName, content []byte, expectedHash [32]byte) error {
	actual := sha256.Sum256(content)
	if actual != expectedHash {
		return ErrHashMismatch
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	dir := filepath.Join(string(s.dir), string(logicalName))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	path := s.binaryPath(logicalName, expectedHash)
	if err := os.WriteFile(path, content, 0o700); err != nil {
		return err
	}

	// Write metadata sidecar (file name).
	metaPath := path + ".meta"
	if err := os.WriteFile(metaPath, fileName, 0o600); err != nil {
		// Best-effort cleanup.
		_ = os.Remove(path)
		return err
	}

	key := string(logicalName)
	// Avoid duplicate entries.
	for _, m := range s.index[key] {
		if m.Hash == expectedHash {
			return nil
		}
	}
	s.index[key] = append(s.index[key], BinaryMeta{
		FileName:    append([]byte(nil), fileName...),
		LogicalName: append([]byte(nil), logicalName...),
		Hash:        expectedHash,
	})
	return nil
}

// Load reads a binary from disk by logical name and hash.
func (s *Storage) Load(logicalName []byte, hash [32]byte) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	path := s.binaryPath(logicalName, hash)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return data, nil
}

// Has reports whether a binary with the given logical name and hash exists.
func (s *Storage) Has(logicalName []byte, hash [32]byte) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, err := os.Stat(s.binaryPath(logicalName, hash))
	return err == nil
}

// Remove deletes a binary from disk and the index.
func (s *Storage) Remove(logicalName []byte, hash [32]byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	path := s.binaryPath(logicalName, hash)
	_ = os.Remove(path + ".meta")
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}

	key := string(logicalName)
	versions := s.index[key]
	for i, m := range versions {
		if m.Hash == hash {
			s.index[key] = append(versions[:i], versions[i+1:]...)
			break
		}
	}
	return nil
}

// Versions returns all stored versions for a logical name.
func (s *Storage) Versions(logicalName []byte) []BinaryMeta {
	s.mu.RLock()
	defer s.mu.RUnlock()
	key := string(logicalName)
	out := make([]BinaryMeta, len(s.index[key]))
	copy(out, s.index[key])
	return out
}

// AllBinaries returns metadata for every stored binary.
func (s *Storage) AllBinaries() []BinaryMeta {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []BinaryMeta
	for _, versions := range s.index {
		out = append(out, versions...)
	}
	return out
}

// scan rebuilds the in-memory index from disk.
func (s *Storage) scan() error {
	entries, err := os.ReadDir(string(s.dir))
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		logicalName := []byte(e.Name())
		subDir := filepath.Join(string(s.dir), e.Name())
		subs, err := os.ReadDir(subDir)
		if err != nil {
			continue
		}
		for _, f := range subs {
			if f.IsDir() {
				continue
			}
			name := f.Name()
			// Skip metadata sidecars.
			if len(name) > 5 && name[len(name)-5:] == ".meta" {
				continue
			}
			// Skip diff directory.
			if name[0] == '.' {
				continue
			}
			hash, ok := parseHashHex(name)
			if !ok {
				continue
			}
			var fileName []byte
			metaPath := filepath.Join(subDir, name+".meta")
			if data, err := os.ReadFile(metaPath); err == nil {
				fileName = data
			}
			s.index[string(logicalName)] = append(s.index[string(logicalName)], BinaryMeta{
				FileName:    fileName,
				LogicalName: append([]byte(nil), logicalName...),
				Hash:        hash,
			})
		}
	}
	return nil
}

// hashHex returns the hex-encoded string of a SHA-256 hash.
func hashHex(h [32]byte) string {
	const hexChars = "0123456789abcdef"
	buf := make([]byte, 64)
	for i, b := range h {
		buf[i*2] = hexChars[b>>4]
		buf[i*2+1] = hexChars[b&0x0f]
	}
	return string(buf)
}

// parseHashHex parses a 64-character hex string into a [32]byte hash.
func parseHashHex(s string) ([32]byte, bool) {
	var h [32]byte
	if len(s) != 64 {
		return h, false
	}
	for i := 0; i < 32; i++ {
		hi, ok := hexVal(s[i*2])
		if !ok {
			return h, false
		}
		lo, ok := hexVal(s[i*2+1])
		if !ok {
			return h, false
		}
		h[i] = hi<<4 | lo
	}
	return h, true
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}
