package deps

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"time"

	"github.com/asymmetric-effort/zombie/internal/cli"
)

// ErrNoSigningKey is returned when a signing key has not been loaded.
var ErrNoSigningKey = errors.New("signing: no signing key loaded (run 'zombie init' first)")

// SigningKeyClient implements cli.SigningKeyManager using Ed25519 keys.
type SigningKeyClient struct {
	privateKey ed25519.PrivateKey
}

// NewSigningKeyClient creates a new SigningKeyClient. The signing key
// is not loaded until LoadSigningKey is called, or CreateSigningKey
// generates one.
func NewSigningKeyClient() *SigningKeyClient {
	return &SigningKeyClient{}
}

// CreateSigningKey generates a new Ed25519 signing key pair and returns
// the PEM-encoded private key.
func (s *SigningKeyClient) CreateSigningKey() ([]byte, error) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("signing: generate key: %w", err)
	}
	s.privateKey = priv
	pkcs8, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, fmt.Errorf("signing: marshal key: %w", err)
	}
	block := &pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8}
	return pem.EncodeToMemory(block), nil
}

// CreateClusterKey generates a random 32-byte cluster key for secret
// encryption.
func (s *SigningKeyClient) CreateClusterKey() ([]byte, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("signing: generate cluster key: %w", err)
	}
	return key, nil
}

// SignCertificate creates a self-signed mTLS certificate valid for
// the given number of days.
func (s *SigningKeyClient) SignCertificate(csr []byte, days int) ([]byte, error) {
	if s.privateKey == nil {
		return nil, ErrNoSigningKey
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, fmt.Errorf("signing: generate serial: %w", err)
	}
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: string(csr)},
		NotBefore:    time.Now(),
		NotAfter:     time.Now().Add(time.Duration(days) * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
	}
	pub := s.privateKey.Public()
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, pub, s.privateKey)
	if err != nil {
		return nil, fmt.Errorf("signing: create certificate: %w", err)
	}
	block := &pem.Block{Type: "CERTIFICATE", Bytes: certDER}
	return pem.EncodeToMemory(block), nil
}

// LoadSigningKey loads the signing key from the given PEM file path.
func (s *SigningKeyClient) LoadSigningKey(path []byte) error {
	data, err := os.ReadFile(string(path))
	if err != nil {
		return fmt.Errorf("signing: read key file: %w", err)
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return fmt.Errorf("signing: no PEM block found in %s", string(path))
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return fmt.Errorf("signing: parse key: %w", err)
	}
	edKey, ok := key.(ed25519.PrivateKey)
	if !ok {
		return fmt.Errorf("signing: key is not Ed25519")
	}
	s.privateKey = edKey
	return nil
}

// Verify interface compliance at compile time.
var _ cli.SigningKeyManager = (*SigningKeyClient)(nil)
