package hub

import (
	"crypto/sha256"
	"errors"
)

// UploadRequest represents a request to upload a binary.
type UploadRequest struct {
	// FileName is the original file name.
	FileName []byte
	// LogicalName is the logical function name.
	LogicalName []byte
	// Hash is the expected SHA-256 hash of the content.
	Hash [32]byte
	// Content is the binary data.
	Content []byte
}

// ErrEmptyContent is returned when upload content is empty.
var ErrEmptyContent = errors.New("upload content is empty")

// ErrEmptyLogicalName is returned when the logical name is empty.
var ErrEmptyLogicalName = errors.New("logical name is empty")

// Uploader validates and stores binary uploads.
type Uploader struct {
	storage *Storage
}

// NewUploader creates an Uploader backed by the given storage.
func NewUploader(storage *Storage) *Uploader {
	return &Uploader{storage: storage}
}

// Upload validates the hash of the content against the expected hash and
// stores the binary. It returns ErrHashMismatch if the content does not
// match the declared hash.
func (u *Uploader) Upload(req UploadRequest) error {
	if len(req.Content) == 0 {
		return ErrEmptyContent
	}
	if len(req.LogicalName) == 0 {
		return ErrEmptyLogicalName
	}

	actual := sha256.Sum256(req.Content)
	if actual != req.Hash {
		return ErrHashMismatch
	}

	return u.storage.Store(req.FileName, req.LogicalName, req.Content, req.Hash)
}
