package edge

import (
	"context"
	"crypto/tls"
	"errors"
	"sync"
	"time"
)

var (
	// ErrCertNotFound indicates no certificate was found.
	ErrCertNotFound = errors.New("edge: certificate not found")
	// ErrClaimFailed indicates the renewal claim could not be acquired.
	ErrClaimFailed = errors.New("edge: failed to acquire renewal claim")
	// ErrProviderNotConfigured indicates no provider is configured.
	ErrProviderNotConfigured = errors.New("edge: cert provider not configured")
)

// CertMethod identifies the certificate provisioning method.
type CertMethod int

const (
	// CertMethodManual uses operator-provided certificate files.
	CertMethodManual CertMethod = iota
	// CertMethodLetsEncrypt uses Let's Encrypt HTTP-01 challenge.
	CertMethodLetsEncrypt
	// CertMethodCloudflare uses Cloudflare DNS-01 challenge.
	CertMethodCloudflare
)

// String returns the method name.
func (m CertMethod) String() string {
	switch m {
	case CertMethodManual:
		return "manual"
	case CertMethodLetsEncrypt:
		return "letsencrypt"
	case CertMethodCloudflare:
		return "cloudflare"
	default:
		return "unknown"
	}
}

const renewalWindow = 30 * 24 * time.Hour

// CertManager manages TLS certificates for all virtual hosts.
type CertManager struct {
	mu        sync.RWMutex
	certs     map[string]*tls.Certificate
	metadata  map[string]*StoredCert
	providers map[CertMethod]CertProvider
	cfgReader CfgReader
	cfgWriter CfgWriter
	holderID  string
	now       func() time.Time
}

// CertManagerConfig configures the CertManager.
type CertManagerConfig struct {
	HolderID  string
	Providers map[CertMethod]CertProvider
	CfgReader CfgReader
	CfgWriter CfgWriter
}

// NewCertManager creates a CertManager.
func NewCertManager(cfg CertManagerConfig) *CertManager {
	providers := cfg.Providers
	if providers == nil {
		providers = make(map[CertMethod]CertProvider)
	}
	return &CertManager{
		certs: make(map[string]*tls.Certificate), metadata: make(map[string]*StoredCert),
		providers: providers, cfgReader: cfg.CfgReader, cfgWriter: cfg.CfgWriter,
		holderID: cfg.HolderID, now: time.Now,
	}
}

// GetCertificate is a tls.Config.GetCertificate callback.
func (cm *CertManager) GetCertificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	hostname := hello.ServerName
	cm.mu.RLock()
	cert, ok := cm.certs[hostname]
	cm.mu.RUnlock()
	if ok {
		return cert, nil
	}
	stored, err := cm.cfgReader.ReadCertificate(hostname)
	if err != nil {
		return nil, ErrCertNotFound
	}
	tlsCert, parseErr := tls.X509KeyPair(stored.CertPEM, stored.KeyPEM)
	if parseErr != nil {
		return nil, parseErr
	}
	cm.mu.Lock()
	cm.certs[hostname] = &tlsCert
	cm.metadata[hostname] = stored
	cm.mu.Unlock()
	return &tlsCert, nil
}

// LoadManualCert loads an operator-provided certificate.
func (cm *CertManager) LoadManualCert(hostname string, certPEM, keyPEM []byte) error {
	tlsCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return err
	}
	stored := StoredCert{Hostname: hostname, CertPEM: certPEM, KeyPEM: keyPEM, Provider: CertMethodManual.String(), LastRenewed: cm.now()}
	if tlsCert.Leaf != nil {
		stored.NotAfter = tlsCert.Leaf.NotAfter
	}
	if cm.cfgWriter != nil {
		if storeErr := cm.cfgWriter.StoreCertificate(stored); storeErr != nil {
			return storeErr
		}
	}
	cm.mu.Lock()
	cm.certs[hostname] = &tlsCert
	cm.metadata[hostname] = &stored
	cm.mu.Unlock()
	return nil
}

// NeedsRenewal returns hostnames whose certificates expire within 30 days.
func (cm *CertManager) NeedsRenewal() []string {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	now := cm.now()
	threshold := now.Add(renewalWindow)
	var hosts []string
	for hostname, meta := range cm.metadata {
		if !meta.NotAfter.IsZero() && meta.NotAfter.Before(threshold) {
			hosts = append(hosts, hostname)
		}
	}
	return hosts
}

// RenewCertificate attempts to renew a certificate.
func (cm *CertManager) RenewCertificate(hostname string) error {
	cm.mu.RLock()
	meta, ok := cm.metadata[hostname]
	cm.mu.RUnlock()
	if !ok {
		return ErrCertNotFound
	}
	method := parseCertMethod(meta.Provider)
	provider, provOk := cm.providers[method]
	if !provOk {
		return ErrProviderNotConfigured
	}
	claimName := "cert-renew-" + hostname
	if cm.cfgWriter != nil {
		acquired, claimErr := cm.cfgWriter.AcquireClaim(claimName, cm.holderID, 5*time.Minute)
		if claimErr != nil {
			return claimErr
		}
		if !acquired {
			return ErrClaimFailed
		}
		defer func() { _ = cm.cfgWriter.ReleaseClaim(claimName, cm.holderID) }()
	}
	newCert, newKey, err := provider.Renew(hostname, meta.CertPEM, meta.KeyPEM)
	if err != nil {
		return err
	}
	tlsCert, parseErr := tls.X509KeyPair(newCert, newKey)
	if parseErr != nil {
		return parseErr
	}
	stored := StoredCert{Hostname: hostname, CertPEM: newCert, KeyPEM: newKey, Provider: meta.Provider, LastRenewed: cm.now()}
	if tlsCert.Leaf != nil {
		stored.NotAfter = tlsCert.Leaf.NotAfter
	}
	if cm.cfgWriter != nil {
		if storeErr := cm.cfgWriter.StoreCertificate(stored); storeErr != nil {
			return storeErr
		}
	}
	cm.mu.Lock()
	cm.certs[hostname] = &tlsCert
	cm.metadata[hostname] = &stored
	cm.mu.Unlock()
	return nil
}

// RunRenewalLoop periodically checks for certificates needing renewal.
func (cm *CertManager) RunRenewalLoop(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for _, h := range cm.NeedsRenewal() {
				_ = cm.RenewCertificate(h)
			}
		}
	}
}

// CertCount returns the number of cached certificates.
func (cm *CertManager) CertCount() int { cm.mu.RLock(); defer cm.mu.RUnlock(); return len(cm.certs) }

func parseCertMethod(s string) CertMethod {
	switch s {
	case "letsencrypt":
		return CertMethodLetsEncrypt
	case "cloudflare":
		return CertMethodCloudflare
	default:
		return CertMethodManual
	}
}

// ManualProvider implements CertProvider for operator-provided certificates.
type ManualProvider struct{}

// Obtain returns an error since manual certs must be provided by the operator.
func (p *ManualProvider) Obtain(_ string) ([]byte, []byte, error) {
	return nil, nil, errors.New("manual: certificates must be provided by operator")
}

// Renew returns the existing certificate.
func (p *ManualProvider) Renew(_ string, oldCert, oldKey []byte) ([]byte, []byte, error) {
	return oldCert, oldKey, nil
}

// Name returns "manual".
func (p *ManualProvider) Name() string { return "manual" }

// LetsEncryptProvider is a placeholder for Let's Encrypt HTTP-01.
type LetsEncryptProvider struct{}

// Obtain is a placeholder.
func (p *LetsEncryptProvider) Obtain(_ string) ([]byte, []byte, error) {
	return nil, nil, errors.New("letsencrypt: not yet implemented")
}

// Renew is a placeholder.
func (p *LetsEncryptProvider) Renew(_ string, _, _ []byte) ([]byte, []byte, error) {
	return nil, nil, errors.New("letsencrypt: not yet implemented")
}

// Name returns "letsencrypt".
func (p *LetsEncryptProvider) Name() string { return "letsencrypt" }

// CloudflareProvider is a placeholder for Cloudflare DNS-01.
type CloudflareProvider struct{}

// Obtain is a placeholder.
func (p *CloudflareProvider) Obtain(_ string) ([]byte, []byte, error) {
	return nil, nil, errors.New("cloudflare: not yet implemented")
}

// Renew is a placeholder.
func (p *CloudflareProvider) Renew(_ string, _, _ []byte) ([]byte, []byte, error) {
	return nil, nil, errors.New("cloudflare: not yet implemented")
}

// Name returns "cloudflare".
func (p *CloudflareProvider) Name() string { return "cloudflare" }
