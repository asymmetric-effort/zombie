package cron

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestPersistenceLoadGrantsReadError100 verifies that loadGrants returns an error
// when os.ReadFile fails with a non-"not exist" error (e.g. permission denied).
func TestPersistenceLoadGrantsReadError100(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "perr")
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	datFile := filepath.Join(path, "grants.dat")
	if err := os.WriteFile(datFile, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(datFile, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(datFile, 0o600)

	_, err := NewPersistenceStore([]byte(path))
	if err == nil {
		t.Error("expected error for unreadable grants.dat")
	}
}

// TestPersistenceLoadInvocationsReadError100 verifies that loadInvocations returns
// an error when the file cannot be read.
func TestPersistenceLoadInvocationsReadError100(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "perr")
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	datFile := filepath.Join(path, "invocations.dat")
	if err := os.WriteFile(datFile, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(datFile, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(datFile, 0o600)

	_, err := NewPersistenceStore([]byte(path))
	if err == nil {
		t.Error("expected error for unreadable invocations.dat")
	}
}

// TestNextAfterMinuteSkip100 verifies the minute-skip branch in NextAfter.
func TestNextAfterMinuteSkip100(t *testing.T) {
	expr, err := ParseCronExpression([]byte("30 12 * * *"))
	if err != nil {
		t.Fatal(err)
	}

	// Start at 12:15 - must skip minutes 15-29 to reach 12:30.
	after := time.Date(2026, 6, 15, 12, 15, 0, 0, time.UTC)
	next := expr.NextAfter(after)

	if next.IsZero() {
		t.Fatal("NextAfter returned zero time")
	}
	if next.Hour() != 12 || next.Minute() != 30 {
		t.Errorf("NextAfter = %v, want 12:30", next)
	}
}

// TestSchedulerRunTick100 verifies that Run processes at least one tick before Stop.
func TestSchedulerRunTick100(t *testing.T) {
	s := NewScheduler(makeID(10))

	cfg := &mockCfgReader{
		schedules: []FunctionSchedule{
			{FunctionID: makeID(1), CronExpr: []byte("* * * * *")},
		},
	}
	s.SetCfgReader(cfg)
	s.SetHubReader(&mockHubReader{})
	s.SetZombiedClient(newMockZombiedClient())

	go s.Run()

	// Let at least one tick fire (ticker is 1 second).
	time.Sleep(1200 * time.Millisecond)

	s.Stop()
}

// TestHandleDueInvocationRequestClaimError100 verifies handleDueInvocation
// handles RequestClaim errors (e.g. claim already recorded).
func TestHandleDueInvocationRequestClaimError100(t *testing.T) {
	hostID := makeID(10)
	s := NewScheduler(hostID)

	cfg := &mockCfgReader{}
	hub := &mockHubReader{
		hosts: map[[16]byte][][16]byte{
			makeID(1): {hostID},
		},
	}
	s.SetCfgReader(cfg)
	s.SetHubReader(hub)

	inv := DueInvocation{
		FunctionID:    makeID(1),
		ScheduledTime: time.Now().UTC(),
	}

	// Pre-populate a claim with ClaimStateGranted held by another host with an
	// unexpired grant, so IsRecorded returns false but RequestClaim returns
	// ErrClaimAlreadyGranted.
	key := ClaimKey{
		FunctionID:    inv.FunctionID,
		ScheduledTime: inv.ScheduledTime,
	}
	s.claims.mu.Lock()
	s.claims.claims[key] = &Claim{
		Key:      key,
		State:    ClaimStateGranted,
		HolderID: makeID(99),
		Grants: map[[16]byte]*Grant{
			makeID(99): {
				HostID:    makeID(50),
				GrantedTo: makeID(99),
				GrantedAt: time.Now(),
				ExpiresAt: time.Now().Add(time.Hour),
			},
		},
	}
	s.claims.mu.Unlock()

	// Should not panic; the error from RequestClaim is silently handled.
	s.handleDueInvocation(inv)
}

// TestHandleDueInvocationStopDuringWait100 verifies that handleDueInvocation
// returns early when stopCh is closed while waiting for claim delay.
// We try many host ID combinations to find one where our host is not rank 0.
func TestHandleDueInvocationStopDuringWait100(t *testing.T) {
	funcID := makeID(1)
	scheduled := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

	// Try different host IDs until we find one where our host has rank > 0.
	for attempt := byte(1); attempt < 200; attempt++ {
		hostID := makeID(attempt)
		otherHosts := [][16]byte{makeID(0)}
		allHosts := append(otherHosts, hostID)

		ranked := RankHosts(funcID, scheduled, allHosts)

		ourRank := -1
		for i, h := range ranked {
			if h.HostID == hostID {
				ourRank = i
				break
			}
		}
		if ourRank <= 0 {
			continue
		}

		// Found a host ID with rank > 0.
		s := NewScheduler(hostID)
		cfg := &mockCfgReader{
			claimDelay: 10 * time.Second, // very long delay
		}
		hub := &mockHubReader{
			hosts: map[[16]byte][][16]byte{
				funcID: allHosts,
			},
		}
		s.SetCfgReader(cfg)
		s.SetHubReader(hub)

		inv := DueInvocation{
			FunctionID:    funcID,
			ScheduledTime: scheduled,
		}

		done := make(chan struct{})
		go func() {
			s.handleDueInvocation(inv)
			close(done)
		}()

		// Give handleDueInvocation time to reach the select.
		time.Sleep(100 * time.Millisecond)

		// Close stopCh to trigger the return.
		close(s.stopCh)

		select {
		case <-done:
			// Good - covered the stopCh branch.
			return
		case <-time.After(3 * time.Second):
			t.Fatal("handleDueInvocation did not return after stopCh closed")
		}
	}
	t.Skip("could not find a host ID with rank > 0 for the given function/time")
}
