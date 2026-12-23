package cron

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// mockZombiedClient implements ZombiedClient for testing.
type mockZombiedClient struct {
	mu       sync.Mutex
	started  map[ClaimKey]bool
	stopped  map[ClaimKey]bool
	results  map[ClaimKey]int
	startErr error
	stopErr  error
	waitErr  error
}

func newMockZombiedClient() *mockZombiedClient {
	return &mockZombiedClient{
		started: make(map[ClaimKey]bool),
		stopped: make(map[ClaimKey]bool),
		results: make(map[ClaimKey]int),
	}
}

func (m *mockZombiedClient) StartFunction(_ [16]byte, key ClaimKey) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.startErr != nil {
		return m.startErr
	}
	m.started[key] = true
	return nil
}

func (m *mockZombiedClient) StopFunction(_ [16]byte, key ClaimKey) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopErr != nil {
		return m.stopErr
	}
	m.stopped[key] = true
	return nil
}

func (m *mockZombiedClient) WaitResult(_ [16]byte, key ClaimKey) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.waitErr != nil {
		return -1, m.waitErr
	}
	code, ok := m.results[key]
	if !ok {
		return 0, nil
	}
	return code, nil
}

// mockInvocationRecorder implements InvocationRecorder for testing.
type mockInvocationRecorder struct {
	mu        sync.Mutex
	started   []ClaimKey
	completed []ClaimKey
	failed    []ClaimKey
	retries   []uint32
	recordErr error
}

func (m *mockInvocationRecorder) RecordStarted(key ClaimKey, _ [16]byte, _ uint32) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.recordErr != nil {
		return m.recordErr
	}
	m.started = append(m.started, key)
	return nil
}

func (m *mockInvocationRecorder) RecordComplete(key ClaimKey, _ [16]byte, _ int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.recordErr != nil {
		return m.recordErr
	}
	m.completed = append(m.completed, key)
	return nil
}

func (m *mockInvocationRecorder) RecordFailed(key ClaimKey, _ [16]byte, _ int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.recordErr != nil {
		return m.recordErr
	}
	m.failed = append(m.failed, key)
	return nil
}

func (m *mockInvocationRecorder) RecordRetry(key ClaimKey, _ [16]byte, retryNumber uint32) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.recordErr != nil {
		return m.recordErr
	}
	m.retries = append(m.retries, retryNumber)
	return nil
}

// TestInvocationManagerStartAndWait verifies the basic start and wait flow.
func TestInvocationManagerStartAndWait(t *testing.T) {
	zombied := newMockZombiedClient()
	recorder := &mockInvocationRecorder{}
	hostID := makeID(10)

	im := NewInvocationManager(hostID, zombied, recorder)
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	if err := im.StartInvocation(makeID(1), key, 0); err != nil {
		t.Fatalf("StartInvocation error: %v", err)
	}

	if !im.IsRunning(key) {
		t.Error("invocation should be running")
	}

	if im.RunningCount() != 1 {
		t.Errorf("running count = %d, want 1", im.RunningCount())
	}

	result, err := im.WaitAndRecord(makeID(1), key)
	if err != nil {
		t.Fatalf("WaitAndRecord error: %v", err)
	}

	if !result.Success {
		t.Error("expected successful result")
	}
	if result.ExitCode != 0 {
		t.Errorf("exit code = %d, want 0", result.ExitCode)
	}

	if im.IsRunning(key) {
		t.Error("invocation should not be running after wait")
	}

	if len(recorder.started) != 1 {
		t.Errorf("started count = %d, want 1", len(recorder.started))
	}
	if len(recorder.completed) != 1 {
		t.Errorf("completed count = %d, want 1", len(recorder.completed))
	}
}

// TestInvocationManagerStartFailedRecord verifies that a recording error
// is propagated.
func TestInvocationManagerStartFailedRecord(t *testing.T) {
	zombied := newMockZombiedClient()
	recorder := &mockInvocationRecorder{recordErr: errors.New("quorum unavailable")}
	hostID := makeID(10)

	im := NewInvocationManager(hostID, zombied, recorder)
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	err := im.StartInvocation(makeID(1), key, 0)
	if err == nil {
		t.Fatal("expected error from recording failure")
	}
}

// TestInvocationManagerStartZombiedError verifies zombied start failure.
func TestInvocationManagerStartZombiedError(t *testing.T) {
	zombied := newMockZombiedClient()
	zombied.startErr = errors.New("cannot start")
	recorder := &mockInvocationRecorder{}
	hostID := makeID(10)

	im := NewInvocationManager(hostID, zombied, recorder)
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	err := im.StartInvocation(makeID(1), key, 0)
	if err == nil {
		t.Fatal("expected error from zombied failure")
	}
}

// TestInvocationManagerDoubleStart verifies that starting the same
// invocation twice is rejected.
func TestInvocationManagerDoubleStart(t *testing.T) {
	zombied := newMockZombiedClient()
	recorder := &mockInvocationRecorder{}
	hostID := makeID(10)

	im := NewInvocationManager(hostID, zombied, recorder)
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	if err := im.StartInvocation(makeID(1), key, 0); err != nil {
		t.Fatalf("first start error: %v", err)
	}

	err := im.StartInvocation(makeID(1), key, 0)
	if err != ErrInvocationAlreadyStarted {
		t.Errorf("expected ErrInvocationAlreadyStarted, got %v", err)
	}
}

// TestInvocationManagerFailedFunction verifies recording a failed function.
func TestInvocationManagerFailedFunction(t *testing.T) {
	zombied := newMockZombiedClient()
	recorder := &mockInvocationRecorder{}
	hostID := makeID(10)
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	zombied.results[key] = 1 // non-zero exit

	im := NewInvocationManager(hostID, zombied, recorder)
	if err := im.StartInvocation(makeID(1), key, 0); err != nil {
		t.Fatalf("StartInvocation error: %v", err)
	}

	result, err := im.WaitAndRecord(makeID(1), key)
	if err != nil {
		t.Fatalf("WaitAndRecord error: %v", err)
	}

	if result.Success {
		t.Error("expected failed result")
	}
	if result.ExitCode != 1 {
		t.Errorf("exit code = %d, want 1", result.ExitCode)
	}
	if len(recorder.failed) != 1 {
		t.Errorf("failed count = %d, want 1", len(recorder.failed))
	}
}

// TestInvocationManagerStopNotRunning verifies stopping a non-running invocation.
func TestInvocationManagerStopNotRunning(t *testing.T) {
	zombied := newMockZombiedClient()
	recorder := &mockInvocationRecorder{}
	hostID := makeID(10)

	im := NewInvocationManager(hostID, zombied, recorder)
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	// Should not error when stopping something not running.
	if err := im.StopInvocation(key); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestInvocationManagerGetResult verifies getting a completed result.
func TestInvocationManagerGetResult(t *testing.T) {
	zombied := newMockZombiedClient()
	recorder := &mockInvocationRecorder{}
	hostID := makeID(10)

	im := NewInvocationManager(hostID, zombied, recorder)
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	// No result before execution.
	if im.GetResult(key) != nil {
		t.Error("expected nil result before execution")
	}

	_ = im.StartInvocation(makeID(1), key, 0)
	_, _ = im.WaitAndRecord(makeID(1), key)

	result := im.GetResult(key)
	if result == nil {
		t.Fatal("expected non-nil result after execution")
	}
	if !result.Success {
		t.Error("expected successful result")
	}
}
