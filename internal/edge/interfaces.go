package edge

import (
	"time"
)

// CfgReader reads configuration and fast map data from zombie-cfg via
// a Unix socket connection.
type CfgReader interface {
	// ReadFunctionConfig retrieves the function configuration for the
	// given function ID.
	ReadFunctionConfig(funcID []byte) (*FunctionConfig, error)

	// ReadFastMapRows returns all fast map rows for the given function.
	ReadFastMapRows(funcID []byte) ([]FastMapRow, error)

	// ReadCertificate retrieves a stored TLS certificate from the
	// zombie-cfg namespace (encrypted secrets).
	ReadCertificate(hostname string) (*StoredCert, error)

	// ReadAllCertificates returns all stored certificates.
	ReadAllCertificates() ([]StoredCert, error)
}

// CfgWriter writes configuration and fast map data to zombie-cfg via
// a Unix socket connection.
type CfgWriter interface {
	// WriteFastMapRow writes or updates a fast map row.
	WriteFastMapRow(row FastMapRow) error

	// StoreCertificate stores an encrypted TLS certificate in zombie-cfg.
	StoreCertificate(cert StoredCert) error

	// AcquireClaim attempts to acquire a named claim (lock). Returns
	// true if the claim was acquired.
	AcquireClaim(name string, holder string, ttl time.Duration) (bool, error)

	// ReleaseClaim releases a previously acquired claim.
	ReleaseClaim(name string, holder string) error
}

// HubClient queries zombie-hub for binary availability information.
type HubClient interface {
	// AvailableHosts returns the host IDs that have the active version
	// of the given function.
	AvailableHosts(funcID []byte) ([][]byte, error)

	// IsHostAlive reports whether the given host is currently alive.
	IsHostAlive(hostID []byte) (bool, error)
}

// HostForwarder forwards requests to a zombied instance on a specific host.
type HostForwarder interface {
	// Forward sends a request to the given host and returns the response.
	Forward(hostID []byte, req *Request) (*Response, error)

	// ForwardStream opens a bidirectional stream to the given host for
	// raw TCP proxying.
	ForwardStream(hostID []byte, funcID []byte) (StreamConn, error)
}

// StreamConn represents a bidirectional stream connection to a backend host.
type StreamConn interface {
	// Read reads data from the backend.
	Read(p []byte) (n int, err error)

	// Write writes data to the backend.
	Write(p []byte) (n int, err error)

	// Close closes the stream.
	Close() error
}

// CertProvider obtains or renews TLS certificates.
type CertProvider interface {
	// Obtain requests a new certificate for the given hostname.
	Obtain(hostname string) (cert []byte, key []byte, err error)

	// Renew renews an existing certificate.
	Renew(hostname string, oldCert []byte, oldKey []byte) (cert []byte, key []byte, err error)

	// Name returns the provider name (manual, letsencrypt, cloudflare).
	Name() string
}

// FunctionConfig holds the configuration for a single function.
type FunctionConfig struct {
	LogicalName    string
	FunctionID     [16]byte
	MemoryLimit    uint64
	MaxRetries     int
	RetryDelay     time.Duration
	MaxRetryTime   time.Duration
	RateLimit      float64
	MaxRequestSize uint64
	Hostnames      []string
}

// FastMapRow represents a row in the fast map table.
type FastMapRow struct {
	RowID          [16]byte
	FunctionID     [16]byte
	HostID         [16]byte
	RefreshCounter uint64
	ExpiresAt      time.Time
}

// StoredCert holds a TLS certificate stored in zombie-cfg.
type StoredCert struct {
	Hostname    string
	CertPEM     []byte
	KeyPEM      []byte
	NotAfter    time.Time
	Provider    string
	LastRenewed time.Time
}

// Request represents an inbound request to be forwarded to a backend.
type Request struct {
	MessageID        [16]byte
	FunctionID       [16]byte
	Protocol         Protocol
	Host             string
	Method           string
	Path             string
	Headers          map[string][]string
	Body             []byte
	CallerFunctionID *[16]byte
}

// Response represents a response from a backend.
type Response struct {
	StatusCode int
	Headers    map[string][]string
	Body       []byte
	GRPCCode   int
	Partial    bool
}
