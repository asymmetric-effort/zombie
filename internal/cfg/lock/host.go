package lock

import (
	"sync"
	"time"
)

// HostLock prevents a host from accepting configuration changes until it
// has been online for the configured duration. If the lock is active,
// requests should be redirected to another host.
type HostLock struct {
	mu           sync.Mutex
	lockDuration time.Duration
	onlineSince  time.Time
	online       bool
	now          func() time.Time
}

// NewHostLock creates a host lock with the given lock duration.
func NewHostLock(lockDuration time.Duration) *HostLock {
	return &HostLock{
		lockDuration: lockDuration,
		now:          time.Now,
	}
}

// SetOnline records that this host has come online.
func (h *HostLock) SetOnline() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.online {
		h.online = true
		h.onlineSince = h.now()
	}
}

// SetOffline records that this host has gone offline.
func (h *HostLock) SetOffline() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.online = false
}

// IsLocked reports whether the host lock is currently active (host has not
// been online long enough).
func (h *HostLock) IsLocked() bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	if !h.online {
		return true
	}
	return h.now().Before(h.onlineSince.Add(h.lockDuration))
}

// ShouldRedirect reports whether requests should be redirected to another
// host because this host is still locked.
func (h *HostLock) ShouldRedirect() bool {
	return h.IsLocked()
}

// OnlineDuration returns how long the host has been online. Returns 0 if
// the host is offline.
func (h *HostLock) OnlineDuration() time.Duration {
	h.mu.Lock()
	defer h.mu.Unlock()

	if !h.online {
		return 0
	}
	return h.now().Sub(h.onlineSince)
}
