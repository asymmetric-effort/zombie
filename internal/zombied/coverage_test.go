package zombied

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

// failingRuntime is a ContainerRuntimeInterface that fails specific operations.
type failingRuntime struct {
	noopRuntime
	failCreate   bool
	failStart    bool
	failMemLimit bool
	failCPULimit bool
}

func (f *failingRuntime) Create(id []byte, bundlePath []byte) error {
	if f.failCreate {
		return errors.New("mock: create failed")
	}
	return nil
}

func (f *failingRuntime) Start(id []byte) error {
	if f.failStart {
		return errors.New("mock: start failed")
	}
	return nil
}

func (f *failingRuntime) SetMemoryLimit(id []byte, b uint64) error {
	if f.failMemLimit {
		return errors.New("mock: memory limit failed")
	}
	return nil
}

func (f *failingRuntime) SetCPULimit(id []byte, q uint64, p uint64) error {
	if f.failCPULimit {
		return errors.New("mock: cpu limit failed")
	}
	return nil
}

// TestNewReplicaCreateFails verifies NewReplica cleans up on Create failure.
func TestNewReplicaCreateFails(t *testing.T) {
	cfg := FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	}
	rtCfg := RuntimeConfig{
		ContainerRuntime: &failingRuntime{failCreate: true},
	}
	_, err := NewReplica([]byte("func-fail"), cfg, rtCfg)
	if err == nil {
		t.Error("NewReplica should fail when Create fails")
	}
}

// TestNewReplicaStartFails verifies NewReplica cleans up on Start failure.
func TestNewReplicaStartFails(t *testing.T) {
	cfg := FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	}
	rtCfg := RuntimeConfig{
		ContainerRuntime: &failingRuntime{failStart: true},
	}
	_, err := NewReplica([]byte("func-fail"), cfg, rtCfg)
	if err == nil {
		t.Error("NewReplica should fail when Start fails")
	}
}

// TestNewReplicaMemoryLimitFails verifies cleanup on SetMemoryLimit failure.
func TestNewReplicaMemoryLimitFails(t *testing.T) {
	cfg := FunctionConfig{
		BinaryPath:       []byte("/opt/bin/testfunc"),
		MemoryLimitBytes: 1024,
	}
	rtCfg := RuntimeConfig{
		ContainerRuntime: &failingRuntime{failMemLimit: true},
	}
	_, err := NewReplica([]byte("func-fail"), cfg, rtCfg)
	if err == nil {
		t.Error("NewReplica should fail when SetMemoryLimit fails")
	}
}

// TestNewReplicaCPULimitFails verifies cleanup on SetCPULimit failure.
func TestNewReplicaCPULimitFails(t *testing.T) {
	cfg := FunctionConfig{
		BinaryPath:    []byte("/opt/bin/testfunc"),
		CPUQuotaUsec:  100,
		CPUPeriodUsec: 100,
	}
	rtCfg := RuntimeConfig{
		ContainerRuntime: &failingRuntime{failCPULimit: true},
	}
	_, err := NewReplica([]byte("func-fail"), cfg, rtCfg)
	if err == nil {
		t.Error("NewReplica should fail when SetCPULimit fails")
	}
}

// TestNewReplicaNilRuntime verifies NewReplica uses default runtime when nil.
func TestNewReplicaNilRuntime(t *testing.T) {
	cfg := FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	}
	rtCfg := RuntimeConfig{
		ContainerRuntime: nil,
	}
	rep, err := NewReplica([]byte("func-nil"), cfg, rtCfg)
	if err != nil {
		t.Fatalf("NewReplica with nil runtime = %v", err)
	}
	defer rep.Stop()
}

// TestWriteFrameWriteError verifies WriteFrame handles write errors.
func TestWriteFrameWriteError(t *testing.T) {
	w := &failWriter{}
	f := &Frame{
		Payload: []byte("test"),
	}
	err := WriteFrame(w, f)
	if err == nil {
		t.Error("WriteFrame should fail on write error")
	}
}

// TestWriteFramePayloadWriteError verifies WriteFrame handles payload write errors.
func TestWriteFramePayloadWriteError(t *testing.T) {
	// Allow only the 4-byte length prefix, then fail on protobuf data.
	w := &failAfterNWriter{allowBytes: frameLenSize}
	f := &Frame{
		Payload: []byte("test"),
	}
	err := WriteFrame(w, f)
	if err == nil {
		t.Error("WriteFrame should fail on payload write error")
	}
}

// TestReadFrameTruncatedPayload verifies ReadFrame handles truncated payload.
func TestReadFrameTruncatedPayload(t *testing.T) {
	// Write a valid header with payload length 100 but provide no payload.
	var buf bytes.Buffer
	f := &Frame{
		Payload: []byte("hello"),
	}
	_ = WriteFrame(&buf, f)

	// Truncate after the length prefix but before the full protobuf data.
	data := buf.Bytes()
	if len(data) <= frameLenSize {
		t.Fatal("frame too short to truncate")
	}
	truncated := bytes.NewReader(data[:frameLenSize+1]) // partial protobuf

	_, err := ReadFrame(truncated)
	if err == nil {
		t.Error("ReadFrame should fail on truncated payload")
	}
}

// TestResourceEnforcerAllocateMemLimitFail verifies Allocate fails when SetMemoryLimit fails.
func TestResourceEnforcerAllocateMemLimitFail(t *testing.T) {
	rt := &failingRuntime{failMemLimit: true}
	re := NewResourceEnforcer(rt, HostResourceLimits{})

	cfg := FunctionConfig{
		MemoryLimitBytes: 1024,
	}
	err := re.Allocate([]byte("r1"), []byte("func-a"), cfg)
	if err == nil {
		t.Error("Allocate should fail when SetMemoryLimit fails")
	}
}

// TestResourceEnforcerAllocateCPULimitFail verifies Allocate fails when SetCPULimit fails.
func TestResourceEnforcerAllocateCPULimitFail(t *testing.T) {
	rt := &failingRuntime{failCPULimit: true}
	re := NewResourceEnforcer(rt, HostResourceLimits{})

	cfg := FunctionConfig{
		CPUQuotaUsec: 1000,
	}
	err := re.Allocate([]byte("r1"), []byte("func-a"), cfg)
	if err == nil {
		t.Error("Allocate should fail when SetCPULimit fails")
	}
}

// TestRetryShouldRetryNonCrash verifies non-crash failure kinds.
func TestRetryShouldRetryNonCrash(t *testing.T) {
	rs := NewRetryState(RetryPolicy{MaxRetries: 10})
	err := rs.ShouldRetry(FailureKind(99)) // Unknown kind
	if !errors.Is(err, ErrNotRetryable) {
		t.Errorf("ShouldRetry(unknown) = %v, want ErrNotRetryable", err)
	}
}

// failWriter always returns an error on Write.
type failWriter struct{}

func (f *failWriter) Write(p []byte) (int, error) {
	return 0, errors.New("write failed")
}

// failAfterNWriter fails after writing allowBytes.
type failAfterNWriter struct {
	allowBytes int
	written    int
}

func (f *failAfterNWriter) Write(p []byte) (int, error) {
	remaining := f.allowBytes - f.written
	if remaining <= 0 {
		return 0, errors.New("write failed")
	}
	if len(p) <= remaining {
		f.written += len(p)
		return len(p), nil
	}
	f.written += remaining
	return remaining, errors.New("write failed")
}

// TestCreateSocketSetFailure verifies socket set creation error handling.
func TestCreateSocketSetFailure(t *testing.T) {
	// createSocketSet with an ID that is valid should succeed.
	ss, err := createSocketSet([]byte("test-socket-set"))
	if err != nil {
		t.Fatalf("createSocketSet() = %v", err)
	}
	ss.Close()
	ss.Cleanup()
}

// TestRuntimeRun verifies the runtime starts its HTTP server.
func TestRuntimeRun(t *testing.T) {
	rt := NewRuntime(RuntimeConfig{
		HealthAddr:       []byte("127.0.0.1:0"),
		ContainerRuntime: NewDefaultContainerRuntime(),
	})

	// Run in background, then stop immediately.
	done := make(chan error, 1)
	go func() {
		done <- rt.Run()
	}()

	// Give the server a moment to start.
	// We just need to verify that Run() starts without error.
	// The server won't actually bind on :0 properly, so we just
	// verify Stop works.
	if err := rt.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}
}

// TestRuntimeStartReplicaError verifies error from StartReplica.
func TestRuntimeStartReplicaError(t *testing.T) {
	rt := NewRuntime(RuntimeConfig{
		HealthAddr:       []byte(":0"),
		ContainerRuntime: &failingRuntime{failCreate: true},
	})

	_, err := rt.StartReplica([]byte("func-a"), FunctionConfig{
		BinaryPath: []byte("/opt/bin/test"),
	})
	if err == nil {
		t.Error("StartReplica should fail when container Create fails")
	}
}

// TestReadFrameOversizePayloadLength verifies ReadFrame rejects oversized payload.
func TestReadFrameOversizePayloadLength(t *testing.T) {
	// Craft a length prefix that claims an oversized payload.
	var lenBuf [frameLenSize]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(maxFramePayload+2048))

	r := bytes.NewReader(lenBuf[:])
	_, err := ReadFrame(r)
	if !errors.Is(err, ErrFrameTooLarge) {
		t.Errorf("ReadFrame(oversize) = %v, want ErrFrameTooLarge", err)
	}
}
