package cron

import (
	"sync"
	"time"
)

// Scheduler is the main zombie-cron scheduler loop. It evaluates schedules,
// acquires claims, executes functions, and handles renewals and retries.
type Scheduler struct {
	mu     sync.Mutex
	hostID [16]byte
	stopCh chan struct{}
	done   chan struct{}
	ticker *time.Ticker

	// Dependencies (set via Set* methods or constructor).
	cfg     CfgReader
	hub     HubReader
	zombied ZombiedClient

	// Internal components.
	evaluator *ScheduleEvaluator
	claims    *ClaimStore
	retries   *RetryTracker
	health    *HealthChecker

	now func() time.Time
}

// NewScheduler creates a new scheduler for the given host.
func NewScheduler(hostID [16]byte) *Scheduler {
	return &Scheduler{
		hostID:  hostID,
		stopCh:  make(chan struct{}),
		done:    make(chan struct{}),
		claims:  NewClaimStore(30 * time.Second), // default TTL
		retries: NewRetryTracker(),
		health:  NewHealthChecker(),
		now:     func() time.Time { return time.Now().UTC() },
	}
}

// SetCfgReader sets the zombie-cfg reader.
func (s *Scheduler) SetCfgReader(cfg CfgReader) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg = cfg
	s.evaluator = NewScheduleEvaluator(cfg)
}

// SetHubReader sets the zombie-hub reader.
func (s *Scheduler) SetHubReader(hub HubReader) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hub = hub
}

// SetZombiedClient sets the zombied client.
func (s *Scheduler) SetZombiedClient(zombied ZombiedClient) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.zombied = zombied
}

// Run starts the scheduler loop. It blocks until Stop is called.
func (s *Scheduler) Run() {
	s.ticker = time.NewTicker(time.Second)
	defer s.ticker.Stop()
	defer close(s.done)

	for {
		select {
		case <-s.stopCh:
			return
		case t := <-s.ticker.C:
			s.tick(t.UTC())
		}
	}
}

// Stop signals the scheduler to stop and waits for it to finish.
func (s *Scheduler) Stop() {
	close(s.stopCh)
	<-s.done
}

// tick processes one scheduler tick at the given time.
func (s *Scheduler) tick(t time.Time) {
	s.mu.Lock()
	eval := s.evaluator
	s.mu.Unlock()

	if eval == nil {
		return
	}

	// Refresh schedules periodically (every minute at :00).
	if t.Second() == 0 {
		_ = eval.Refresh()
	}

	// Check for due invocations at the start of each minute.
	if t.Second() == 0 {
		due := eval.DueAt(t)
		for _, inv := range due {
			s.handleDueInvocation(inv)
		}
	}
}

// handleDueInvocation processes a single due invocation.
func (s *Scheduler) handleDueInvocation(inv DueInvocation) {
	s.mu.Lock()
	hub := s.hub
	cfg := s.cfg
	s.mu.Unlock()

	if hub == nil || cfg == nil {
		return
	}

	// Check function lock.
	if cfg.IsFunctionLocked(inv.FunctionID) {
		// Late but not lost: will be retried on next tick.
		return
	}

	// Get hosts with the binary.
	hosts := hub.HostsWithBinary(inv.FunctionID)
	if len(hosts) == 0 {
		return
	}

	// Rank hosts.
	ranked := RankHosts(inv.FunctionID, inv.ScheduledTime, hosts)

	// Determine our rank.
	rank := -1
	for i, h := range ranked {
		if h.HostID == s.hostID {
			rank = i
			break
		}
	}
	if rank < 0 {
		return // We don't have the binary.
	}

	// First host tries immediately; others wait claim_delay * rank.
	claimDelay := cfg.ReadClaimDelay()
	if rank > 0 {
		waitTime := claimDelay * time.Duration(rank)
		select {
		case <-time.After(waitTime):
		case <-s.stopCh:
			return
		}
	}

	// Try to acquire claim.
	key := ClaimKey{
		FunctionID:    inv.FunctionID,
		ScheduledTime: inv.ScheduledTime,
	}

	// Check if already recorded.
	if s.claims.IsRecorded(key) {
		return
	}

	_, err := s.claims.RequestClaim(key, s.hostID, 0)
	if err != nil {
		return
	}
}

// HostID returns the scheduler's host ID.
func (s *Scheduler) HostID() [16]byte {
	return s.hostID
}
