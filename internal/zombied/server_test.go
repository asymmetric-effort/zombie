package zombied

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	framepb "github.com/asymmetric-effort/zombie/proto/frame"
)

const (
	// functionMode is the environment variable that makes the test binary run
	// as a function.
	functionMode = "ZOMBIED_TEST_FUNCTION"

	// testDeadline is the time after which a test stops waiting.
	testDeadline = 10 * time.Second
)

// testFuncID is the identifier of the function in the tests.
var testFuncID = []byte("function-0000001")

// TestMain runs the tests, or runs as a function if the runtime started this
// binary as one. The tests then use a real process and its real sockets.
func TestMain(m *testing.M) {
	switch os.Getenv(functionMode) {
	case "echo":
		os.Exit(echoFunction())
	case "crash":
		_, _ = ReadFrame(os.NewFile(3, "inbound"))
		os.Exit(3)
	}
	os.Exit(m.Run())
}

// echoFunction answers each request with its own payload.
func echoFunction() int {
	inbound, outbound := os.NewFile(3, "inbound"), os.NewFile(4, "outbound")
	for {
		frame, err := ReadFrame(inbound)
		if err != nil {
			return 0
		}
		frame.Type = framepb.FrameType_FRAME_TYPE_RESPONSE
		if err := WriteFrame(outbound, frame); err != nil {
			return 1
		}
	}
}

// fixedCfgReader returns the same configuration for each function.
type fixedCfgReader struct {
	cfg FunctionConfig
	err error
}

func (r *fixedCfgReader) ReadFunctionConfig([]byte) (FunctionConfig, error) {
	return r.cfg, r.err
}

// shortTempDir returns a directory with a path that is short enough for a Unix
// socket on each system.
func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "z")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// startServer starts a request server and returns a connection to it.
func startServer(t *testing.T, rt *Runtime, reader CfgReader) net.Conn {
	t.Helper()
	path := filepath.Join(shortTempDir(t), "run", "zombied.sock")
	server := NewServer(ServerConfig{SocketPath: []byte(path), Runtime: rt, CfgReader: reader})
	if err := server.Start(); err != nil {
		t.Fatalf("Start() = %v", err)
	}
	t.Cleanup(server.Stop)
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.SetDeadline(time.Now().Add(testDeadline)); err != nil {
		t.Fatal(err)
	}
	return conn
}

// exchange sends a request and returns the response to it.
func exchange(t *testing.T, conn net.Conn, payload []byte) *Frame {
	t.Helper()
	request := &Frame{MessageID: GenerateMessageID(), ChunkTotal: 1, FinalChunk: true, Payload: payload}
	if err := WriteFrame(conn, request); err != nil {
		t.Fatalf("send request: %v", err)
	}
	response, err := ReadFrame(conn)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if response.MessageID != request.MessageID {
		t.Errorf("response has message ID %x, want %x", response.MessageID, request.MessageID)
	}
	if !response.IsFinal() {
		t.Error("response is not final")
	}
	return response
}

// newTestRuntime creates a runtime that stops at the end of the test.
func newTestRuntime(t *testing.T, containers ContainerRuntimeInterface) *Runtime {
	t.Helper()
	rt := NewRuntime(RuntimeConfig{ContainerRuntime: containers})
	t.Cleanup(func() { _ = rt.Stop() })
	return rt
}

// thisBinary returns a reader of a configuration that starts the test binary
// as a function with the given mode.
func thisBinary(t *testing.T, mode string) *fixedCfgReader {
	t.Helper()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(functionMode, mode)
	return &fixedCfgReader{cfg: FunctionConfig{BinaryPath: []byte(path)}}
}

// TestServerRunsFunction verifies that a request starts a replica, reaches the
// function process and returns with its answer, and that the next request does
// not start a second replica.
func TestServerRunsFunction(t *testing.T) {
	reader := thisBinary(t, "echo")
	rt := newTestRuntime(t, nil)
	conn := startServer(t, rt, reader)

	for _, body := range []string{"first", "second"} {
		payload := append(bytes.Clone(testFuncID), body...)
		response := exchange(t, conn, payload)
		if !bytes.Equal(response.Payload, payload) {
			t.Errorf("response = %q, want %q", response.Payload, payload)
		}
		if response.Type != framepb.FrameType_FRAME_TYPE_RESPONSE {
			t.Errorf("response has type %v", response.Type)
		}
	}
	if n := rt.ReplicaCount(); n != 1 {
		t.Errorf("ReplicaCount() = %d, want 1", n)
	}
}

// TestServerFunctionCrash verifies that the caller gets an error if the
// function ends without an answer.
func TestServerFunctionCrash(t *testing.T) {
	reader := thisBinary(t, "crash")
	conn := startServer(t, newTestRuntime(t, nil), reader)
	response := exchange(t, conn, testFuncID)
	if want := []byte("read from replica outbound"); !bytes.Contains(response.Payload, want) {
		t.Errorf("response = %q, want an error with %q", response.Payload, want)
	}
}

// TestServerErrors verifies that each request that cannot reach a function gets
// an error with the cause.
func TestServerErrors(t *testing.T) {
	broken := &fixedCfgReader{err: errors.New("no configuration")}
	tests := []struct {
		name    string
		runtime *Runtime
		reader  CfgReader
		payload []byte
		want    string
	}{
		{"no runtime", nil, nil, testFuncID, "runtime not configured"},
		{"short payload", newTestRuntime(t, NewDefaultContainerRuntime()), nil, testFuncID[:15], "too short for function ID"},
		{"no configuration", newTestRuntime(t, NewDefaultContainerRuntime()), broken, testFuncID, "cannot read function config"},
		{"no replica", newTestRuntime(t, &failingRuntime{failStart: true}), nil, testFuncID, "start replica"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := exchange(t, startServer(t, tt.runtime, tt.reader), tt.payload)
			if !bytes.Contains(response.Payload, []byte(tt.want)) {
				t.Errorf("response = %q, want an error with %q", response.Payload, tt.want)
			}
		})
	}
}

// TestServerReplicaInboundClosed verifies the error if the inbound descriptor
// of the replica is closed.
func TestServerReplicaInboundClosed(t *testing.T) {
	reader := thisBinary(t, "echo")
	rt := newTestRuntime(t, nil)
	replica, err := rt.StartReplica(testFuncID, reader.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := replica.ParentFDs()[0].Close(); err != nil {
		t.Fatal(err)
	}
	response := exchange(t, startServer(t, rt, reader), testFuncID)
	if want := []byte("write to replica inbound"); !bytes.Contains(response.Payload, want) {
		t.Errorf("response = %q, want an error with %q", response.Payload, want)
	}
}

// startSocketReplica starts a replica that has named sockets only.
func startSocketReplica(t *testing.T) (*Runtime, *SocketSet) {
	t.Helper()
	rt := newTestRuntime(t, NewDefaultContainerRuntime())
	replica, err := rt.StartReplica(testFuncID, FunctionConfig{})
	if err != nil {
		t.Fatal(err)
	}
	return rt, replica.Sockets()
}

// dialSocket connects to a named socket of a replica.
func dialSocket(t *testing.T, listener net.Listener) net.Conn {
	t.Helper()
	conn, err := net.Dial("unix", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// TestServerNamedSockets verifies a request to a function that connects to the
// named sockets of its replica.
func TestServerNamedSockets(t *testing.T) {
	rt, sockets := startSocketReplica(t)
	inbound, outbound := dialSocket(t, sockets.Inbound), dialSocket(t, sockets.Outbound)
	failed := make(chan error, 1)
	go func() {
		frame, err := ReadFrame(inbound)
		if err == nil {
			frame.Payload = []byte("answer")
			err = WriteFrame(outbound, frame)
		}
		failed <- err
	}()
	response := exchange(t, startServer(t, rt, nil), testFuncID)
	if string(response.Payload) != "answer" {
		t.Errorf("response = %q, want %q", response.Payload, "answer")
	}
	if err := <-failed; err != nil {
		t.Errorf("function: %v", err)
	}
}

// TestServerNamedSocketErrors verifies the errors if the named sockets of a
// replica fail.
func TestServerNamedSocketErrors(t *testing.T) {
	tests := []struct {
		name  string
		spoil func(*testing.T, *SocketSet)
		want  string
	}{
		{"inbound closed", func(t *testing.T, s *SocketSet) {
			_ = s.Inbound.Close()
		}, "accept on inbound socket"},
		{"function left before the request", func(t *testing.T, s *SocketSet) {
			_ = dialSocket(t, s.Inbound).Close()
		}, "write to replica"},
		{"outbound closed", func(t *testing.T, s *SocketSet) {
			dialSocket(t, s.Inbound)
			_ = s.Outbound.Close()
		}, "accept on outbound socket"},
		{"function left before the answer", func(t *testing.T, s *SocketSet) {
			dialSocket(t, s.Inbound)
			_ = dialSocket(t, s.Outbound).Close()
		}, "read from replica"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt, sockets := startSocketReplica(t)
			tt.spoil(t, sockets)
			response := exchange(t, startServer(t, rt, nil), testFuncID)
			if !bytes.Contains(response.Payload, []byte(tt.want)) {
				t.Errorf("response = %q, want an error with %q", response.Payload, tt.want)
			}
		})
	}
}

// TestServerUnknownMessage verifies that an answer to an unknown message goes to
// no other caller.
func TestServerUnknownMessage(t *testing.T) {
	server := NewServer(ServerConfig{})
	var caller bytes.Buffer
	known, unknown := GenerateMessageID(), GenerateMessageID()
	server.mapping.Register(known, &caller)
	server.sendResponse(&Frame{MessageID: unknown, Payload: []byte("answer")})
	server.sendError(unknown, []byte("error"))
	if caller.Len() != 0 {
		t.Errorf("another caller received %q", caller.Bytes())
	}
	if n := server.mapping.Count(); n != 1 {
		t.Errorf("mapping has %d entries, want 1", n)
	}
}

// TestServerMalformedRequest verifies that the server closes a connection that
// sends no valid frame, and still serves others.
func TestServerMalformedRequest(t *testing.T) {
	conn := startServer(t, nil, nil)
	other := dialPeer(t, conn)
	if _, err := conn.Write([]byte{0, 0, 0, 1, 0xff}); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Errorf("read after a malformed frame = %v, want EOF", err)
	}
	exchange(t, other, testFuncID)
}

// dialPeer opens a second connection to the server of conn.
func dialPeer(t *testing.T, conn net.Conn) net.Conn {
	t.Helper()
	other, err := net.Dial("unix", conn.RemoteAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Close() })
	if err := other.SetDeadline(time.Now().Add(testDeadline)); err != nil {
		t.Fatal(err)
	}
	return other
}

// TestServerStartErrors verifies that Start reports a socket that it cannot
// create, and that Stop returns after that.
func TestServerStartErrors(t *testing.T) {
	dir := shortTempDir(t)
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	long := filepath.Join(dir, string(bytes.Repeat([]byte("x"), 200)))
	for _, path := range []string{filepath.Join(file, "zombied.sock"), long} {
		server := NewServer(ServerConfig{SocketPath: []byte(path)})
		if err := server.Start(); err == nil {
			t.Errorf("Start(%s) succeeded", path)
		}
		within(t, "Stop after a failed start", server.Stop)
	}
}

// TestServerStopTwice verifies that a second Stop has no effect.
func TestServerStopTwice(t *testing.T) {
	path := filepath.Join(shortTempDir(t), "zombied.sock")
	server := NewServer(ServerConfig{SocketPath: []byte(path)})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	within(t, "Stop", server.Stop)
	within(t, "second Stop", server.Stop)
	if _, err := net.Dial("unix", path); err == nil {
		t.Error("the server accepts connections after Stop")
	}
}

// within fails the test if call does not return in time.
func within(t *testing.T, name string, call func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		call()
	}()
	select {
	case <-done:
	case <-time.After(testDeadline):
		t.Fatalf("%s did not return", name)
	}
}

// TestRuntimeRun verifies that Run serves the health check and requests until
// Stop, and then returns without an error.
func TestRuntimeRun(t *testing.T) {
	path := filepath.Join(shortTempDir(t), "zombied.sock")
	rt := NewRuntime(RuntimeConfig{
		HealthAddr:       []byte("127.0.0.1:0"),
		SocketPath:       []byte(path),
		ContainerRuntime: &failingRuntime{failStart: true},
	})
	result := make(chan error, 1)
	go func() { result <- rt.Run() }()

	url := "http://" + waitForHealthAddress(t, rt, result) + "/healthz"
	client := &http.Client{Timeout: testDeadline}
	response, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Errorf("health check = %d, want 200", response.StatusCode)
	}

	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(testDeadline))
	if answer := exchange(t, conn, testFuncID); !bytes.Contains(answer.Payload, []byte("start replica")) {
		t.Errorf("response = %q, want an error of the container runtime", answer.Payload)
	}

	within(t, "Stop", func() {
		if err := rt.Stop(); err != nil {
			t.Errorf("Stop() = %v", err)
		}
	})
	within(t, "Run after Stop", func() {
		if err := <-result; err != nil {
			t.Errorf("Run() = %v, want nil", err)
		}
	})
	if _, err := client.Get(url); err == nil {
		t.Error("the health check answers after Stop")
	}
	if err := rt.Run(); !errors.Is(err, ErrRuntimeStopped) {
		t.Errorf("Run after Stop = %v, want ErrRuntimeStopped", err)
	}
}

// waitForHealthAddress returns the address of the health check when Run opened it.
func waitForHealthAddress(t *testing.T, rt *Runtime, result <-chan error) string {
	t.Helper()
	deadline := time.After(testDeadline)
	for {
		rt.mu.Lock()
		listener := rt.healthListener
		rt.mu.Unlock()
		if listener != nil {
			return listener.Addr().String()
		}
		select {
		case err := <-result:
			t.Fatalf("Run() = %v", err)
		case <-deadline:
			t.Fatal("Run did not open the health check")
		case <-time.After(time.Millisecond):
		}
	}
}

// TestRuntimeRunErrors verifies that Run fails if it cannot open a socket,
// and that Stop then returns.
func TestRuntimeRunErrors(t *testing.T) {
	used, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer used.Close()
	good := filepath.Join(shortTempDir(t), "zombied.sock")
	tests := map[string]RuntimeConfig{
		"health address in use": {HealthAddr: []byte(used.Addr().String()), SocketPath: []byte(good)},
		"bad socket path":       {HealthAddr: []byte("127.0.0.1:0"), SocketPath: []byte(filepath.Join(os.DevNull, "zombied.sock"))},
	}
	for name, cfg := range tests {
		t.Run(name, func(t *testing.T) {
			rt := NewRuntime(cfg)
			if err := rt.Run(); err == nil {
				t.Error("Run() succeeded")
			}
			within(t, "Stop", func() { _ = rt.Stop() })
		})
	}
}
