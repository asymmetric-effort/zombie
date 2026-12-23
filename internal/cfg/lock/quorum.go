// Package lock implements change locks for zombie-cfg. Change locks prevent
// configuration changes until certain conditions are met: quorum of hosts
// online, host online duration, operator manual lock, and function lock.
// Schedule records are exempt from all change locks.
package lock

import (
	"errors"
	"sync"
	"time"
)

var (
	// ErrQuorumLocked is returned when quorum lock prevents changes.
	ErrQuorumLocked = errors.New("quorum lock: insufficient hosts online")

	// ErrHostLocked is returned when host lock prevents changes.
	ErrHostLocked = errors.New("host lock: host not online long enough")

	// ErrOperatorLocked is returned when operator lock prevents changes.
	ErrOperatorLocked = errors.New("operator lock: configuration is locked")

	// ErrFunctionLocked is returned when function lock prevents changes.
	ErrFunctionLocked = errors.New("function lock: function is locked")
)

const (
	// DefaultQuorumLockTime is the default time a quorum must be online
	// before changes are allowed.
	DefaultQuorumLockTime = 5 * time.Minute

	// DefaultHostLockTime is the default time a host must be online
	// before it can accept changes.
	DefaultHostLockTime = 10 * time.Minute
)

// QuorumLock prevents configuration changes until a quorum of hosts has
// been online for the configured duration.
type QuorumLock struct {
	mu            sync.Mutex
	lockDuration  time.Duration
	quorumSize    int
	totalHosts    int
	onlineHosts   map[[16]byte]time.Time
	quorumMetAt   time.Time
	quorumReached bool
	now           func() time.Time
}

// NewQuorumLock creates a quorum lock. The quorum size is calculated as
// (totalHosts/2)+1. If totalHosts is 0 or 1 the lock is immediately
// satisfied.
func NewQuorumLock(totalHosts int, lockDuration time.Duration) *QuorumLock {
	qs := totalHosts/2 + 1
	if totalHosts <= 1 {
		qs = totalHosts
	}
	return &QuorumLock{
		lockDuration: lockDuration,
		quorumSize:   qs,
		totalHosts:   totalHosts,
		onlineHosts:  make(map[[16]byte]time.Time),
		now:          time.Now,
	}
}

// HostOnline records that a host has come online at the given time.
func (q *QuorumLock) HostOnline(id [16]byte) {
	q.mu.Lock()
	defer q.mu.Unlock()

	if _, ok := q.onlineHosts[id]; !ok {
		q.onlineHosts[id] = q.now()
	}
	q.checkQuorum()
}

// HostOffline records that a host has gone offline.
func (q *QuorumLock) HostOffline(id [16]byte) {
	q.mu.Lock()
	defer q.mu.Unlock()

	delete(q.onlineHosts, id)
	if len(q.onlineHosts) < q.quorumSize {
		q.quorumReached = false
	}
}

// IsLocked reports whether the quorum lock is currently preventing changes.
func (q *QuorumLock) IsLocked() bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	if !q.quorumReached {
		return true
	}
	return q.now().Before(q.quorumMetAt.Add(q.lockDuration))
}

// OnlineCount returns the number of hosts currently online.
func (q *QuorumLock) OnlineCount() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.onlineHosts)
}

// checkQuorum checks if quorum is now met. Caller must hold q.mu.
func (q *QuorumLock) checkQuorum() {
	if !q.quorumReached && len(q.onlineHosts) >= q.quorumSize {
		q.quorumReached = true
		q.quorumMetAt = q.now()
	}
}
