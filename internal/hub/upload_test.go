package hub

import (
	"crypto/sha256"
	"testing"
)

// TestUploadSuccess verifies a valid upload is stored.
func TestUploadSuccess(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	u := NewUploader(s)

	content := []byte("binary content")
	hash := sha256.Sum256(content)

	err = u.Upload(UploadRequest{
		FileName:    []byte("fn.bin"),
		LogicalName: []byte("myFunc"),
		Hash:        hash,
		Content:     content,
	})
	if err != nil {
		t.Fatal(err)
	}

	if !s.Has([]byte("myFunc"), hash) {
		t.Error("binary not found after upload")
	}
}

// TestUploadHashMismatch verifies rejection on hash mismatch.
func TestUploadHashMismatch(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	u := NewUploader(s)

	content := []byte("binary content")
	wrongHash := sha256.Sum256([]byte("wrong"))

	err = u.Upload(UploadRequest{
		FileName:    []byte("fn.bin"),
		LogicalName: []byte("myFunc"),
		Hash:        wrongHash,
		Content:     content,
	})
	if err != ErrHashMismatch {
		t.Errorf("err = %v, want ErrHashMismatch", err)
	}
}

// TestUploadEmptyContent verifies rejection of empty content.
func TestUploadEmptyContent(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	u := NewUploader(s)

	var hash [32]byte
	err = u.Upload(UploadRequest{
		FileName:    []byte("fn.bin"),
		LogicalName: []byte("myFunc"),
		Hash:        hash,
		Content:     nil,
	})
	if err != ErrEmptyContent {
		t.Errorf("err = %v, want ErrEmptyContent", err)
	}
}

// TestUploadEmptyLogicalName verifies rejection of empty logical name.
func TestUploadEmptyLogicalName(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	u := NewUploader(s)

	content := []byte("data")
	hash := sha256.Sum256(content)
	err = u.Upload(UploadRequest{
		FileName:    []byte("fn.bin"),
		LogicalName: nil,
		Hash:        hash,
		Content:     content,
	})
	if err != ErrEmptyLogicalName {
		t.Errorf("err = %v, want ErrEmptyLogicalName", err)
	}
}
