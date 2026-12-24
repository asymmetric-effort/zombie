package edge

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"sync"
	"time"
)

// ErrNoHost indicates no available host was found.
var ErrNoHost = errors.New("edge: no available host")

// Selector selects a host using fast map table and binary availability.
type Selector struct {
	mu              sync.Mutex
	cfgReader       CfgReader
	cfgWriter       CfgWriter
	hubClient       HubClient
	localCache      map[[16]byte][]cachedHost
	refreshInterval time.Duration
	now             func() time.Time
}

type cachedHost struct {
	hostID    []byte
	expiresAt time.Time
	rowID     [16]byte
}

// SelectorConfig configures the Selector.
type SelectorConfig struct {
	CfgReader       CfgReader
	CfgWriter       CfgWriter
	HubClient       HubClient
	RefreshInterval time.Duration
}

// NewSelector creates a Selector.
func NewSelector(cfg SelectorConfig) *Selector {
	interval := cfg.RefreshInterval
	if interval == 0 {
		interval = 15 * time.Second
	}
	return &Selector{cfgReader: cfg.CfgReader, cfgWriter: cfg.CfgWriter, hubClient: cfg.HubClient,
		localCache: make(map[[16]byte][]cachedHost), refreshInterval: interval, now: time.Now}
}

// Select picks a host for the given function.
func (s *Selector) Select(funcID [16]byte) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if hosts, ok := s.localCache[funcID]; ok {
		valid := hosts[:0]
		for _, h := range hosts {
			if now.Before(h.expiresAt) {
				valid = append(valid, h)
			}
		}
		s.localCache[funcID] = valid
		if len(valid) > 0 {
			return valid[randomIndex(len(valid))].hostID, nil
		}
	}
	if s.hubClient == nil {
		return nil, ErrNoHost
	}
	hosts, err := s.hubClient.AvailableHosts(funcID[:])
	if err != nil || len(hosts) == 0 {
		return nil, ErrNoHost
	}
	var alive [][]byte
	for _, h := range hosts {
		isAlive, aliveErr := s.hubClient.IsHostAlive(h)
		if aliveErr == nil && isAlive {
			alive = append(alive, h)
		}
	}
	if len(alive) == 0 {
		return nil, ErrNoHost
	}
	ttl := s.refreshInterval * 4
	cached := make([]cachedHost, len(alive))
	for i, h := range alive {
		var rowID [16]byte
		_, _ = rand.Read(rowID[:])
		cached[i] = cachedHost{hostID: h, expiresAt: now.Add(ttl), rowID: rowID}
		if s.cfgWriter != nil {
			var hostArr [16]byte
			copy(hostArr[:], h)
			_ = s.cfgWriter.WriteFastMapRow(FastMapRow{RowID: rowID, FunctionID: funcID, HostID: hostArr, RefreshCounter: 1, ExpiresAt: now.Add(ttl)})
		}
	}
	s.localCache[funcID] = cached
	return alive[randomIndex(len(alive))], nil
}

// SelectExcluding picks a host excluding the specified host ID.
func (s *Selector) SelectExcluding(funcID [16]byte, excludeHostID []byte) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if hosts, ok := s.localCache[funcID]; ok {
		var candidates []cachedHost
		for _, h := range hosts {
			if now.Before(h.expiresAt) && !bytesEqual(h.hostID, excludeHostID) {
				candidates = append(candidates, h)
			}
		}
		if len(candidates) > 0 {
			return candidates[randomIndex(len(candidates))].hostID, nil
		}
	}
	if s.hubClient == nil {
		return nil, ErrNoHost
	}
	hosts, err := s.hubClient.AvailableHosts(funcID[:])
	if err != nil {
		return nil, ErrNoHost
	}
	var candidates [][]byte
	for _, h := range hosts {
		if bytesEqual(h, excludeHostID) {
			continue
		}
		isAlive, aliveErr := s.hubClient.IsHostAlive(h)
		if aliveErr == nil && isAlive {
			candidates = append(candidates, h)
		}
	}
	if len(candidates) == 0 {
		return nil, ErrNoHost
	}
	return candidates[randomIndex(len(candidates))], nil
}

// RefreshRows refreshes fast map rows near quarter-TTL expiry.
func (s *Selector) RefreshRows() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	quarter := s.refreshInterval
	for funcID, hosts := range s.localCache {
		for i, h := range hosts {
			remaining := h.expiresAt.Sub(now)
			if remaining > 0 && remaining < quarter {
				newExpiry := now.Add(s.refreshInterval * 4)
				hosts[i].expiresAt = newExpiry
				if s.cfgWriter != nil {
					var hostArr [16]byte
					copy(hostArr[:], h.hostID)
					_ = s.cfgWriter.WriteFastMapRow(FastMapRow{RowID: h.rowID, FunctionID: funcID, HostID: hostArr, RefreshCounter: 2, ExpiresAt: newExpiry})
				}
			}
		}
	}
}

// Invalidate removes all cached hosts for the given function.
func (s *Selector) Invalidate(funcID [16]byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.localCache, funcID)
}

// CacheSize returns the total number of cached host entries.
func (s *Selector) CacheSize() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := 0
	for _, hosts := range s.localCache {
		total += len(hosts)
	}
	return total
}

func randomIndex(n int) int {
	if n <= 1 {
		return 0
	}
	var buf [8]byte
	_, _ = rand.Read(buf[:])
	return int(binary.LittleEndian.Uint64(buf[:]) % uint64(n))
}

func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
