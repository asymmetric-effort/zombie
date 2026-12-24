package edge

import (
	"errors"
	"net"
	"strings"
	"sync"
)

// ErrNoRoute indicates no function matched the requested host.
var ErrNoRoute = errors.New("edge: no route for host")

// Router performs virtual host routing by FQDN.
type Router struct {
	mu        sync.RWMutex
	exact     map[string]*FunctionConfig
	wildcard  map[string]*FunctionConfig
	ipRules   map[string]*FunctionConfig
	cfgReader CfgReader
}

// NewRouter creates a Router with the given configuration reader.
func NewRouter(cfgReader CfgReader) *Router {
	return &Router{
		exact:     make(map[string]*FunctionConfig),
		wildcard:  make(map[string]*FunctionConfig),
		ipRules:   make(map[string]*FunctionConfig),
		cfgReader: cfgReader,
	}
}

// Register adds a function configuration with its hostnames.
func (rt *Router) Register(cfg *FunctionConfig) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	for _, h := range cfg.Hostnames {
		h = normalizeHost(h)
		if strings.HasPrefix(h, "*.") {
			rt.wildcard[h] = cfg
		} else if net.ParseIP(h) != nil {
			rt.ipRules[h] = cfg
		} else {
			rt.exact[h] = cfg
		}
	}
}

// Unregister removes all routing entries for a function.
func (rt *Router) Unregister(funcID [16]byte) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	for k, cfg := range rt.exact {
		if cfg.FunctionID == funcID {
			delete(rt.exact, k)
		}
	}
	for k, cfg := range rt.wildcard {
		if cfg.FunctionID == funcID {
			delete(rt.wildcard, k)
		}
	}
	for k, cfg := range rt.ipRules {
		if cfg.FunctionID == funcID {
			delete(rt.ipRules, k)
		}
	}
}

// Route resolves a hostname to a function configuration.
func (rt *Router) Route(host string) (*FunctionConfig, error) {
	host = normalizeHost(host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	if cfg, ok := rt.exact[host]; ok {
		return cfg, nil
	}
	if cfg := rt.matchWildcard(host); cfg != nil {
		return cfg, nil
	}
	if cfg, ok := rt.ipRules[host]; ok {
		return cfg, nil
	}
	return nil, ErrNoRoute
}

func (rt *Router) matchWildcard(host string) *FunctionConfig {
	parts := strings.SplitN(host, ".", 2)
	if len(parts) < 2 {
		return nil
	}
	if cfg, ok := rt.wildcard["*."+parts[1]]; ok {
		return cfg
	}
	return nil
}

// RouteCount returns the total number of routing entries.
func (rt *Router) RouteCount() int {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	return len(rt.exact) + len(rt.wildcard) + len(rt.ipRules)
}

func normalizeHost(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	h = strings.TrimSuffix(h, ".")
	return h
}
