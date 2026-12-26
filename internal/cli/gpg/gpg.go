// Package gpg provides a real GPG client implementation that invokes the
// system gpg binary via os/exec. Session keys are passed through file
// descriptors rather than command-line arguments.
package gpg

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// Errors returned by the GPG client.
var (
	ErrGPGNotFound             = errors.New("gpg: binary not found in PATH")
	ErrEmptyKeyID              = errors.New("gpg: empty key ID")
	ErrEmptyData               = errors.New("gpg: empty data")
	ErrExportFailed            = errors.New("gpg: export failed")
	ErrSessionKeyExtractFailed = errors.New("gpg: session key extraction failed")
)

var lookPath = exec.LookPath
var newCommand = exec.Command

// Client implements the cli.GPGClient interface.
type Client struct {
	gpgPath []byte
}

// New creates a new GPG Client, locating the gpg binary in PATH.
func New() (*Client, error) {
	path, err := lookPath("gpg")
	if err != nil {
		return nil, ErrGPGNotFound
	}
	return &Client{gpgPath: []byte(path)}, nil
}

// NewWithPath creates a GPG Client with an explicit path.
func NewWithPath(gpgPath []byte) *Client {
	return &Client{gpgPath: gpgPath}
}

// ExportPublicKey exports the public key for the given key ID.
func (c *Client) ExportPublicKey(keyID []byte) ([]byte, error) {
	if len(keyID) == 0 {
		return nil, ErrEmptyKeyID
	}
	cmd := newCommand(string(c.gpgPath), "--batch", "--yes", "--export", "--armor", string(keyID))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrExportFailed, stderr.Bytes())
	}
	if stdout.Len() == 0 {
		return nil, fmt.Errorf("%w: no output for key %s", ErrExportFailed, keyID)
	}
	return stdout.Bytes(), nil
}

// ExtractSessionKey extracts the session key from encrypted data.
func (c *Client) ExtractSessionKey(encryptedData []byte) ([]byte, error) {
	if len(encryptedData) == 0 {
		return nil, ErrEmptyData
	}
	tmpFile, err := os.CreateTemp("", "zombie-gpg-*.enc")
	if err != nil {
		return nil, fmt.Errorf("gpg: create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() {
		if fi, statErr := os.Stat(tmpPath); statErr == nil {
			zeros := make([]byte, fi.Size())
			_ = os.WriteFile(tmpPath, zeros, 0o600)
		}
		os.Remove(tmpPath)
	}()
	if _, err := tmpFile.Write(encryptedData); err != nil {
		tmpFile.Close()
		return nil, fmt.Errorf("gpg: write temp file: %w", err)
	}
	tmpFile.Close()

	cmd := newCommand(string(c.gpgPath), "--batch", "--yes",
		"--show-session-key", "--decrypt", tmpPath)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	_ = cmd.Run()

	sessionKey := extractSessionKeyLine(stderr.Bytes())
	if sessionKey == nil {
		return nil, ErrSessionKeyExtractFailed
	}
	return sessionKey, nil
}

// Zeroize overwrites the given byte slice with zeros.
func (c *Client) Zeroize(data []byte) {
	for i := range data {
		data[i] = 0
	}
}

func extractSessionKeyLine(stderr []byte) []byte {
	prefix := []byte("gpg: session key: '")
	idx := bytes.Index(stderr, prefix)
	if idx < 0 {
		return nil
	}
	start := idx + len(prefix)
	end := bytes.IndexByte(stderr[start:], '\'')
	if end < 0 {
		return nil
	}
	result := make([]byte, end)
	copy(result, stderr[start:start+end])
	return result
}
