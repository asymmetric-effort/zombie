package edge

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"testing"
	"time"
)

func generateTestCert(hostname string, notAfter time.Time) ([]byte, []byte) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: hostname}, NotBefore: time.Now().Add(-time.Hour), NotAfter: notAfter, DNSNames: []string{hostname}}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	kd, _ := x509.MarshalECPrivateKey(key)
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kd})
	return certPEM, keyPEM
}

type mockCfgReader struct {
	certs    map[string]*StoredCert
	configs  map[string]*FunctionConfig
	fastRows map[string][]FastMapRow
}

func newMockCfgReader() *mockCfgReader {
	return &mockCfgReader{certs: make(map[string]*StoredCert), configs: make(map[string]*FunctionConfig), fastRows: make(map[string][]FastMapRow)}
}

func (m *mockCfgReader) ReadFunctionConfig(funcID []byte) (*FunctionConfig, error) {
	if c, ok := m.configs[string(funcID)]; ok {
		return c, nil
	}
	return nil, ErrFunctionNotFound
}
func (m *mockCfgReader) ReadFastMapRows(funcID []byte) ([]FastMapRow, error) {
	return m.fastRows[string(funcID)], nil
}
func (m *mockCfgReader) ReadCertificate(h string) (*StoredCert, error) {
	if c, ok := m.certs[h]; ok {
		return c, nil
	}
	return nil, ErrCertNotFound
}
func (m *mockCfgReader) ReadAllCertificates() ([]StoredCert, error) {
	var out []StoredCert
	for _, c := range m.certs {
		out = append(out, *c)
	}
	return out, nil
}

func TestCertMgr_LoadManual(t *testing.T) {
	w := &mockCfgWriter{}
	cm := NewCertManager(CertManagerConfig{CfgWriter: w})
	c, k := generateTestCert("test.com", time.Now().Add(365*24*time.Hour))
	if err := cm.LoadManualCert("test.com", c, k); err != nil {
		t.Fatal(err)
	}
	if cm.CertCount() != 1 {
		t.Errorf("got %d", cm.CertCount())
	}
}

func TestCertMgr_GetCert(t *testing.T) {
	r := newMockCfgReader()
	c, k := generateTestCert("test.com", time.Now().Add(365*24*time.Hour))
	r.certs["test.com"] = &StoredCert{Hostname: "test.com", CertPEM: c, KeyPEM: k}
	cm := NewCertManager(CertManagerConfig{CfgReader: r})
	cert, err := cm.GetCertificate(&tls.ClientHelloInfo{ServerName: "test.com"})
	if err != nil || cert == nil {
		t.Fatalf("err=%v cert=%v", err, cert)
	}
}

func TestCertMgr_NotFound(t *testing.T) {
	cm := NewCertManager(CertManagerConfig{CfgReader: newMockCfgReader()})
	_, err := cm.GetCertificate(&tls.ClientHelloInfo{ServerName: "x.com"})
	if err != ErrCertNotFound {
		t.Errorf("got %v", err)
	}
}

func TestCertMgr_NeedsRenewal(t *testing.T) {
	cm := NewCertManager(CertManagerConfig{})
	now := time.Now()
	cm.now = func() time.Time { return now }
	c, k := generateTestCert("exp.com", now.Add(20*24*time.Hour))
	_ = cm.LoadManualCert("exp.com", c, k)
	cm.mu.Lock()
	cm.metadata["exp.com"].NotAfter = now.Add(20 * 24 * time.Hour)
	cm.mu.Unlock()
	if len(cm.NeedsRenewal()) != 1 {
		t.Error("expected 1")
	}
}

func TestCertMethod_String(t *testing.T) {
	if CertMethodManual.String() != "manual" {
		t.Error("manual")
	}
	if CertMethodLetsEncrypt.String() != "letsencrypt" {
		t.Error("le")
	}
	if CertMethodCloudflare.String() != "cloudflare" {
		t.Error("cf")
	}
}

func TestProviders(t *testing.T) {
	for _, p := range []CertProvider{&ManualProvider{}, &LetsEncryptProvider{}, &CloudflareProvider{}} {
		if p.Name() == "" {
			t.Error("empty name")
		}
		_, _, err := p.Obtain("test.com")
		if err == nil && p.Name() != "manual" {
			t.Errorf("%s: expected error from Obtain", p.Name())
		}
	}
}

func TestCertMgr_RenewNotFound(t *testing.T) {
	cm := NewCertManager(CertManagerConfig{})
	if cm.RenewCertificate("x") != ErrCertNotFound {
		t.Error("expected not found")
	}
}

func TestCertMgr_InvalidPEM(t *testing.T) {
	cm := NewCertManager(CertManagerConfig{})
	if cm.LoadManualCert("x", []byte("bad"), []byte("bad")) == nil {
		t.Error("expected error")
	}
}

// TestLetsEncryptProviderReturnsErrProviderNotAvailable verifies that
// LetsEncryptProvider returns ErrProviderNotAvailable on Obtain and Renew.
func TestLetsEncryptProviderReturnsErrProviderNotAvailable(t *testing.T) {
	p := &LetsEncryptProvider{}

	_, _, err := p.Obtain("example.com")
	if err == nil {
		t.Fatal("expected error from Obtain")
	}
	if !errors.Is(err, ErrProviderNotAvailable) {
		t.Errorf("Obtain error = %v, want ErrProviderNotAvailable", err)
	}

	_, _, err = p.Renew("example.com", nil, nil)
	if err == nil {
		t.Fatal("expected error from Renew")
	}
	if !errors.Is(err, ErrProviderNotAvailable) {
		t.Errorf("Renew error = %v, want ErrProviderNotAvailable", err)
	}
}

// TestCloudflareProviderReturnsErrProviderNotAvailable verifies that
// CloudflareProvider returns ErrProviderNotAvailable on Obtain and Renew.
func TestCloudflareProviderReturnsErrProviderNotAvailable(t *testing.T) {
	p := &CloudflareProvider{}

	_, _, err := p.Obtain("example.com")
	if err == nil {
		t.Fatal("expected error from Obtain")
	}
	if !errors.Is(err, ErrProviderNotAvailable) {
		t.Errorf("Obtain error = %v, want ErrProviderNotAvailable", err)
	}

	_, _, err = p.Renew("example.com", nil, nil)
	if err == nil {
		t.Fatal("expected error from Renew")
	}
	if !errors.Is(err, ErrProviderNotAvailable) {
		t.Errorf("Renew error = %v, want ErrProviderNotAvailable", err)
	}
}
