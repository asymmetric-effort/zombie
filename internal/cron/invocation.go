package cron

import (
	"errors"
	"sync"
	"time"
)

// ZombiedClient abstracts the connection to the local zombied service.
type ZombiedClient interface {
	// StartFunction tells zombied to start a function replica for the given
	// claim. zombied starts only one replica per claim, so repeated requests
	// do not start a second copy. Returns an error if zombied cannot start
	// the function.
	StartFunction(functionID [16]byte, claimKey ClaimKey) error

	// StopFunction tells zombied to stop the function replica for the given
	// claim. This is used when a claim cannot be renewed.
	StopFunction(functionID [16]byte, claimKey ClaimKey) error

	// WaitResult blocks until the function replica exits and returns the
	// exit code and an error if the wait fails.
	WaitResult(functionID [16]byte, claimKey ClaimKey) (int, error)
}

// InvocationRecorder abstracts recording invocation state on a quorum of hosts.
type InvocationRecorder interface {
	// RecordStarted records that an invocation has started on a quorum.
	// Only the host that holds the grant can record this.
	RecordStarted(key ClaimKey, holderID [16]byte, retryNumber uint32) error

	// RecordComplete records that an invocation completed successfully
	// on a quorum.
	RecordComplete(key ClaimKey, holderID [16]byte, exitCode int) error

	// RecordFailed records that an invocation failed on a quorum.
	RecordFailed(key ClaimKey, holderID [16]byte, exitCode int) error

	// RecordRetry records a retry attempt on a quorum before the retry starts.
	RecordRetry(key ClaimKey, holderID [16]byte, retryNumber uint32) error
}

// InvocationResult represents the outcome of a function invocation.
type InvocationResult struct {
	// Key identifies the claim.
	Key ClaimKey

	// ExitCode is the function's exit code.
	ExitCode int

	// Success indicates whether the invocation completed successfully.
	Success bool

	// RetryNumber is the retry number (0 for original).
	RetryNumber uint32

	// CompletedAt is when the invocation finished.
	CompletedAt time.Time
}

// Errors returned by invocation operations.
var (
	// ErrInvocationAlreadyStarted is returned when attempting to start an
	// invocation that is already running.
	ErrInvocationAlreadyStarted = errors.New("cron: invocation already started")

	// ErrRecordFailed is returned when recording on a quorum fails.
	ErrRecordFailed = errors.New("cron: failed to record on quorum")
)

// InvocationManager manages function invocations. It coordinates with
// zombied to start functions and records invocation state on a quorum.
type InvocationManager struct {
	mu        sync.Mutex
	hostID    [16]byte
	zombied   ZombiedClient
	recorder  InvocationRecorder
	running   map[ClaimKey]*runningInvocation
	completed map[ClaimKey]*InvocationResult
	now       func() time.Time
}

// runningInvocation tracks a running function invocation.
type runningInvocation struct {
	key         ClaimKey
	functionID  [16]byte
	retryNumber uint32
	startedAt   time.Time
}

// NewInvocationManager creates an invocation manager.
func NewInvocationManager(hostID [16]byte, zombied ZombiedClient, recorder InvocationRecorder) *InvocationManager {
	return &InvocationManager{
		hostID:    hostID,
		zombied:   zombied,
		recorder:  recorder,
		running:   make(map[ClaimKey]*runningInvocation),
		completed: make(map[ClaimKey]*InvocationResult),
		now:       time.Now,
	}
}

// StartInvocation records the invocation as started on a quorum, then tells
// zombied to start the function. The request to zombied is idempotent:
// repeated calls do not start a second replica.
func (im *InvocationManager) StartInvocation(functionID [16]byte, key ClaimKey, retryNumber uint32) error {
	im.mu.Lock()
	if _, ok := im.running[key]; ok {
		im.mu.Unlock()
		return ErrInvocationAlreadyStarted
	}
	im.mu.Unlock()

	// Record started on quorum first.
	if err := im.recorder.RecordStarted(key, im.hostID, retryNumber); err != nil {
		return err
	}

	// Tell zombied to start. This is idempotent.
	if err := im.zombied.StartFunction(functionID, key); err != nil {
		return err
	}

	im.mu.Lock()
	im.running[key] = &runningInvocation{
		key:         key,
		functionID:  functionID,
		retryNumber: retryNumber,
		startedAt:   im.now(),
	}
	im.mu.Unlock()

	return nil
}

// WaitAndRecord waits for the function to exit and records the result
// (complete or failed) on a quorum. Returns the invocation result.
func (im *InvocationManager) WaitAndRecord(functionID [16]byte, key ClaimKey) (*InvocationResult, error) {
	exitCode, err := im.zombied.WaitResult(functionID, key)

	im.mu.Lock()
	ri, ok := im.running[key]
	if ok {
		delete(im.running, key)
	}
	im.mu.Unlock()

	var retryNumber uint32
	if ok {
		retryNumber = ri.retryNumber
	}

	result := &InvocationResult{
		Key:         key,
		ExitCode:    exitCode,
		Success:     err == nil && exitCode == 0,
		RetryNumber: retryNumber,
		CompletedAt: im.now(),
	}

	// Record the result on a quorum.
	if result.Success {
		recordErr := im.recorder.RecordComplete(key, im.hostID, exitCode)
		if recordErr != nil {
			return result, recordErr
		}
	} else {
		recordErr := im.recorder.RecordFailed(key, im.hostID, exitCode)
		if recordErr != nil {
			return result, recordErr
		}
	}

	im.mu.Lock()
	im.completed[key] = result
	im.mu.Unlock()

	return result, nil
}

// StopInvocation stops a running invocation. This is used when a claim
// cannot be renewed.
func (im *InvocationManager) StopInvocation(key ClaimKey) error {
	im.mu.Lock()
	ri, ok := im.running[key]
	if !ok {
		im.mu.Unlock()
		return nil
	}
	im.mu.Unlock()

	return im.zombied.StopFunction(ri.functionID, key)
}

// IsRunning reports whether an invocation is currently running.
func (im *InvocationManager) IsRunning(key ClaimKey) bool {
	im.mu.Lock()
	defer im.mu.Unlock()
	_, ok := im.running[key]
	return ok
}

// RunningCount returns the number of currently running invocations.
func (im *InvocationManager) RunningCount() int {
	im.mu.Lock()
	defer im.mu.Unlock()
	return len(im.running)
}

// GetResult returns the result of a completed invocation, or nil.
func (im *InvocationManager) GetResult(key ClaimKey) *InvocationResult {
	im.mu.Lock()
	defer im.mu.Unlock()
	r, ok := im.completed[key]
	if !ok {
		return nil
	}
	cp := *r
	return &cp
}
