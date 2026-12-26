package deps

import (
	"fmt"

	"github.com/asymmetric-effort/zombie/internal/cli"
	realgpg "github.com/asymmetric-effort/zombie/internal/cli/gpg"
)

// GPGAdapter wraps a real gpg.Client and implements cli.GPGClient.
// It lazily initializes the client on first use so the CLI binary
// can start without GPG installed (commands that do not need GPG
// will work fine).
type GPGAdapter struct {
	inner *realgpg.Client
	err   error
	tried bool
}

// NewGPGAdapter creates a new GPGAdapter with lazy initialization.
func NewGPGAdapter() *GPGAdapter {
	return &GPGAdapter{}
}

func (a *GPGAdapter) init() error {
	if a.tried {
		return a.err
	}
	a.tried = true
	a.inner, a.err = realgpg.New()
	if a.err != nil {
		a.err = fmt.Errorf("gpg: %w (install gpg to use backup/restore commands)", a.err)
	}
	return a.err
}

// ExportPublicKey exports the public key for the given key ID.
func (a *GPGAdapter) ExportPublicKey(keyID []byte) ([]byte, error) {
	if err := a.init(); err != nil {
		return nil, err
	}
	return a.inner.ExportPublicKey(keyID)
}

// ExtractSessionKey extracts the session key from encrypted data.
func (a *GPGAdapter) ExtractSessionKey(encryptedData []byte) ([]byte, error) {
	if err := a.init(); err != nil {
		return nil, err
	}
	return a.inner.ExtractSessionKey(encryptedData)
}

// Zeroize overwrites the given byte slice with zeros.
func (a *GPGAdapter) Zeroize(data []byte) {
	for i := range data {
		data[i] = 0
	}
}

// Verify interface compliance at compile time.
var _ cli.GPGClient = (*GPGAdapter)(nil)
