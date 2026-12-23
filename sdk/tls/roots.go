package tls

import (
	"crypto/x509"
	_ "embed"
	"sync"
)

//go:embed cacert.pem
var caCertPEM []byte

var (
	once     sync.Once
	rootPool *x509.CertPool
)

// RootCAs returns a CertPool containing the Mozilla trusted root CA
// certificates. The pool is created once and reused on subsequent calls.
// Functions using net/http or crypto/tls can use this pool for HTTPS.
func RootCAs() *x509.CertPool {
	once.Do(func() {
		rootPool = x509.NewCertPool()
		rootPool.AppendCertsFromPEM(caCertPEM)
	})
	return rootPool
}

// RootCAsRaw returns the raw PEM bytes of the embedded CA bundle.
func RootCAsRaw() []byte {
	return caCertPEM
}
