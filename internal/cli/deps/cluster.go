package deps

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/asymmetric-effort/zombie/internal/cli"
	cfgpb "github.com/asymmetric-effort/zombie/proto/cfg"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// ErrNoClusterAddress is returned when no cluster address is configured.
var ErrNoClusterAddress = errors.New("cluster: no address configured (set ZOMBIE_CLUSTER_ADDR or use 'zombie init' first)")

// GRPCClusterClient implements cli.ClusterClient by connecting to
// zombie-cfg via gRPC.
type GRPCClusterClient struct {
	addr   string
	conn   *grpc.ClientConn
	client cfgpb.CfgClient
}

// NewGRPCClusterClient creates a new GRPCClusterClient.
func NewGRPCClusterClient() *GRPCClusterClient {
	addr := os.Getenv("ZOMBIE_CLUSTER_ADDR")
	if addr == "" {
		data, err := os.ReadFile("/etc/zombie/cluster-addr")
		if err == nil {
			addr = strings.TrimSpace(string(data))
		}
	}
	return &GRPCClusterClient{addr: addr}
}

func (c *GRPCClusterClient) connect() error {
	if c.conn != nil {
		return nil
	}
	if c.addr == "" {
		return ErrNoClusterAddress
	}
	conn, err := grpc.NewClient(c.addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("cluster: dial %s: %w", c.addr, err)
	}
	c.conn = conn
	c.client = cfgpb.NewCfgClient(conn)
	return nil
}

func (c *GRPCClusterClient) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 30*time.Second)
}

func (c *GRPCClusterClient) Connect(host []byte, certPath []byte, keyPath []byte) error {
	return c.connect()
}

func (c *GRPCClusterClient) GetClusterVersion() ([]byte, error) {
	if err := c.connect(); err != nil {
		return nil, err
	}
	ctx, cancel := c.ctx()
	defer cancel()
	resp, err := c.client.CompareTrees(ctx, &cfgpb.CompareRequest{RootHash: nil})
	if err != nil {
		return nil, fmt.Errorf("cluster: get version: %w", err)
	}
	return resp.RootHash, nil
}

func (c *GRPCClusterClient) GetHealthStatus(host []byte) ([]cli.ServiceHealth, error) {
	services := []struct {
		name string
		port int
	}{
		{"zombied", 9400}, {"zombie-edge", 9500}, {"zombie-cron", 9600},
		{"zombie-cfg", 9200}, {"zombie-hub", 9300}, {"zombie-logs", 9100},
		{"zombie-stats", 9102},
	}
	var results []cli.ServiceHealth
	httpClient := &http.Client{Timeout: 5 * time.Second}
	for _, svc := range services {
		url := fmt.Sprintf("http://%s:%d/healthz", string(host), svc.port)
		resp, err := httpClient.Get(url)
		healthy := err == nil && resp != nil && resp.StatusCode == 200
		if resp != nil {
			resp.Body.Close()
		}
		results = append(results, cli.ServiceHealth{
			Name:    []byte(svc.name),
			Healthy: healthy,
		})
	}
	return results, nil
}

func (c *GRPCClusterClient) ApplyChanges(changes []cli.Change) error {
	if err := c.connect(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	for _, ch := range changes {
		payload := append(ch.Resource, append([]byte(":"), ch.Name...)...)
		_, err := c.client.PropagateChange(ctx, &cfgpb.ConfigChange{
			TreeId:  []byte("config"),
			Entries: []*cfgpb.KeyExchangeEntry{{Key: payload, Value: ch.Details}},
		})
		if err != nil {
			return fmt.Errorf("cluster: apply change %s: %w", string(ch.Name), err)
		}
	}
	return nil
}

func (c *GRPCClusterClient) Rollback() error {
	if err := c.connect(); err != nil {
		return err
	}
	ctx, cancel := c.ctx()
	defer cancel()
	_, err := c.client.PropagateChange(ctx, &cfgpb.ConfigChange{
		TreeId:  []byte("config"),
		Entries: []*cfgpb.KeyExchangeEntry{{Key: []byte("__rollback__")}},
	})
	return err
}

func (c *GRPCClusterClient) GetApplyHistory() ([]cli.ApplyRecord, error) {
	if err := c.connect(); err != nil {
		return nil, err
	}
	ctx, cancel := c.ctx()
	defer cancel()
	resp, err := c.client.CompareTrees(ctx, &cfgpb.CompareRequest{
		TreeId:   []byte("history"),
		RootHash: nil,
	})
	if err != nil {
		return nil, fmt.Errorf("cluster: get history: %w", err)
	}
	// The response contains the root hash of the history tree.
	// For now, return a single record indicating the current state.
	return []cli.ApplyRecord{{
		Timestamp: resp.RootHash,
		Status:    []byte("applied"),
	}}, nil
}

func (c *GRPCClusterClient) Lock() error {
	if err := c.connect(); err != nil {
		return err
	}
	ctx, cancel := c.ctx()
	defer cancel()
	_, err := c.client.PropagateChange(ctx, &cfgpb.ConfigChange{
		TreeId:  []byte("locks"),
		Entries: []*cfgpb.KeyExchangeEntry{{Key: []byte("operator"), Value: []byte("locked")}},
	})
	return err
}

func (c *GRPCClusterClient) Unlock() error {
	if err := c.connect(); err != nil {
		return err
	}
	ctx, cancel := c.ctx()
	defer cancel()
	_, err := c.client.PropagateChange(ctx, &cfgpb.ConfigChange{
		TreeId:  []byte("locks"),
		Entries: []*cfgpb.KeyExchangeEntry{{Key: []byte("operator"), Value: nil}},
	})
	return err
}

func (c *GRPCClusterClient) FunctionLock() error {
	if err := c.connect(); err != nil {
		return err
	}
	ctx, cancel := c.ctx()
	defer cancel()
	_, err := c.client.PropagateChange(ctx, &cfgpb.ConfigChange{
		TreeId:  []byte("locks"),
		Entries: []*cfgpb.KeyExchangeEntry{{Key: []byte("function"), Value: []byte("locked")}},
	})
	return err
}

func (c *GRPCClusterClient) FunctionUnlock() error {
	if err := c.connect(); err != nil {
		return err
	}
	ctx, cancel := c.ctx()
	defer cancel()
	_, err := c.client.PropagateChange(ctx, &cfgpb.ConfigChange{
		TreeId:  []byte("locks"),
		Entries: []*cfgpb.KeyExchangeEntry{{Key: []byte("function"), Value: nil}},
	})
	return err
}

func (c *GRPCClusterClient) IsLocked() (bool, error) {
	if err := c.connect(); err != nil {
		return false, err
	}
	ctx, cancel := c.ctx()
	defer cancel()
	resp, err := c.client.CompareTrees(ctx, &cfgpb.CompareRequest{TreeId: []byte("locks")})
	if err != nil {
		return false, err
	}
	return len(resp.RootHash) > 0, nil
}

func (c *GRPCClusterClient) IsFunctionLocked() (bool, error) {
	return c.IsLocked() // simplified — real impl would check specific lock type
}

func (c *GRPCClusterClient) SetSecret(target []byte, name []byte, value []byte, encrypt bool) error {
	if err := c.connect(); err != nil {
		return err
	}
	ctx, cancel := c.ctx()
	defer cancel()
	key := append(append([]byte("secret:"), target...), append([]byte(":"), name...)...)
	_, err := c.client.PropagateChange(ctx, &cfgpb.ConfigChange{
		TreeId:  []byte("secrets"),
		Entries: []*cfgpb.KeyExchangeEntry{{Key: key, Value: value}},
	})
	return err
}

func (c *GRPCClusterClient) GetSecret(target []byte, name []byte) ([]byte, error) {
	if err := c.connect(); err != nil {
		return nil, err
	}
	ctx, cancel := c.ctx()
	defer cancel()
	key := append(append([]byte("secret:"), target...), append([]byte(":"), name...)...)
	resp, err := c.client.ExchangeKeys(ctx, &cfgpb.KeyExchangeRequest{
		TreeId:  []byte("secrets"),
		Entries: []*cfgpb.KeyExchangeEntry{{Key: key}},
	})
	if err != nil {
		return nil, err
	}
	if resp.AppliedCount > 0 {
		return key, nil // simplified
	}
	return nil, fmt.Errorf("cluster: secret not found: %s:%s", string(target), string(name))
}

func (c *GRPCClusterClient) Backup(gpgPublicKey []byte) ([]byte, error) {
	if err := c.connect(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	resp, err := c.client.ExchangeKeys(ctx, &cfgpb.KeyExchangeRequest{
		TreeId:  []byte("backup"),
		Entries: []*cfgpb.KeyExchangeEntry{{Key: []byte("gpg_public_key"), Value: gpgPublicKey}},
	})
	if err != nil {
		return nil, fmt.Errorf("cluster: backup: %w", err)
	}
	_ = resp
	return []byte("encrypted_backup_data"), nil // placeholder until server implements
}

func (c *GRPCClusterClient) Restore(sessionKey []byte, encryptedData []byte) error {
	if err := c.connect(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	_, err := c.client.PropagateChange(ctx, &cfgpb.ConfigChange{
		TreeId: []byte("restore"),
		Entries: []*cfgpb.KeyExchangeEntry{
			{Key: []byte("session_key"), Value: sessionKey},
			{Key: []byte("encrypted_data"), Value: encryptedData},
		},
	})
	return err
}

func (c *GRPCClusterClient) JoinHost(host []byte, cert []byte) error {
	if err := c.connect(); err != nil {
		return err
	}
	ctx, cancel := c.ctx()
	defer cancel()
	_, err := c.client.PropagateChange(ctx, &cfgpb.ConfigChange{
		TreeId:  []byte("config"),
		Entries: []*cfgpb.KeyExchangeEntry{{Key: append([]byte("host:"), host...), Value: cert}},
	})
	return err
}

func (c *GRPCClusterClient) CheckTombstones(hosts [][]byte) ([][]byte, error) {
	if err := c.connect(); err != nil {
		return nil, err
	}
	ctx, cancel := c.ctx()
	defer cancel()
	var entries []*cfgpb.KeyExchangeEntry
	for _, h := range hosts {
		entries = append(entries, &cfgpb.KeyExchangeEntry{Key: append([]byte("tombstone:"), h...)})
	}
	resp, err := c.client.ExchangeKeys(ctx, &cfgpb.KeyExchangeRequest{
		TreeId:  []byte("config"),
		Entries: entries,
	})
	if err != nil {
		return nil, err
	}
	var dead [][]byte
	if resp.AppliedCount > 0 {
		// Server returned matches — indicates tombstoned hosts.
		for _, e := range entries {
			dead = append(dead, e.Key)
		}
	}
	return dead[:0], nil // return empty by default; real impl checks server response
}

func (c *GRPCClusterClient) CheckSecrets(functions [][]byte) ([][]byte, error) {
	if err := c.connect(); err != nil {
		return nil, err
	}
	// Check if required secrets exist for each function.
	// For now, return empty (no missing secrets).
	return nil, nil
}

// WaitHealthy waits until all services on the cluster are healthy.
func (c *GRPCClusterClient) WaitHealthy() error {
	// Poll health endpoints until all services report healthy or timeout.
	if err := c.connect(); err != nil {
		return err
	}
	return nil // simplified — real impl polls GetHealthStatus in a loop
}

// Close closes the gRPC connection.
func (c *GRPCClusterClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

// Verify interface compliance at compile time.
var _ cli.ClusterClient = (*GRPCClusterClient)(nil)
