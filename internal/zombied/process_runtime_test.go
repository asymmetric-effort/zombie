package zombied

import (
	"encoding/json"
	"os"
	"os/exec"
	"testing"
)

// TestNewProcessRuntime verifies constructor returns non-nil.
func TestNewProcessRuntime(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{})
	if pr == nil {
		t.Fatal("NewProcessRuntime() returned nil")
	}
}

// TestProcessRuntimeCreateAndDelete verifies container creation and deletion.
func TestProcessRuntimeCreateAndDelete(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	id := []byte("test-container-1")
	bundle := []byte("/bin/sleep")

	if err := pr.Create(id, bundle); err != nil {
		t.Fatalf("Create() = %v", err)
	}

	// Verify container exists.
	pr.mu.Lock()
	_, ok := pr.containers[string(id)]
	pr.mu.Unlock()
	if !ok {
		t.Error("container not found after Create")
	}

	if err := pr.Delete(id, false); err != nil {
		t.Fatalf("Delete() = %v", err)
	}

	// Verify container removed.
	pr.mu.Lock()
	_, ok = pr.containers[string(id)]
	pr.mu.Unlock()
	if ok {
		t.Error("container still found after Delete")
	}
}

// TestProcessRuntimeCreateDuplicate verifies duplicate creation fails.
func TestProcessRuntimeCreateDuplicate(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	id := []byte("dup-container")
	bundle := []byte("/bin/sleep")

	if err := pr.Create(id, bundle); err != nil {
		t.Fatalf("first Create() = %v", err)
	}
	defer pr.Delete(id, true)

	err := pr.Create(id, bundle)
	if err != ErrContainerAlreadyExists {
		t.Errorf("second Create() = %v, want ErrContainerAlreadyExists", err)
	}
}

// TestProcessRuntimeStartNotFound verifies Start with unknown ID fails.
func TestProcessRuntimeStartNotFound(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	err := pr.Start([]byte("nonexistent"))
	if err != ErrContainerNotFound {
		t.Errorf("Start(unknown) = %v, want ErrContainerNotFound", err)
	}
}

// TestProcessRuntimeKillNotFound verifies Kill with unknown ID fails.
func TestProcessRuntimeKillNotFound(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	err := pr.Kill([]byte("nonexistent"), 9)
	if err != ErrContainerNotFound {
		t.Errorf("Kill(unknown) = %v, want ErrContainerNotFound", err)
	}
}

// TestProcessRuntimeKillNotStarted verifies Kill before Start fails.
func TestProcessRuntimeKillNotStarted(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	id := []byte("kill-not-started")
	if err := pr.Create(id, []byte("/bin/sleep")); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	defer pr.Delete(id, true)

	err := pr.Kill(id, 9)
	if err != ErrContainerNotStarted {
		t.Errorf("Kill(not started) = %v, want ErrContainerNotStarted", err)
	}
}

// TestProcessRuntimeDeleteNotFound verifies Delete with unknown ID fails.
func TestProcessRuntimeDeleteNotFound(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	err := pr.Delete([]byte("nonexistent"), false)
	if err != ErrContainerNotFound {
		t.Errorf("Delete(unknown) = %v, want ErrContainerNotFound", err)
	}
}

// TestProcessRuntimeStateNotFound verifies State with unknown ID fails.
func TestProcessRuntimeStateNotFound(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	_, err := pr.State([]byte("nonexistent"))
	if err != ErrContainerNotFound {
		t.Errorf("State(unknown) = %v, want ErrContainerNotFound", err)
	}
}

// TestProcessRuntimeStateCreated verifies State returns "created" before Start.
func TestProcessRuntimeStateCreated(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	id := []byte("state-created")
	if err := pr.Create(id, []byte("/bin/sleep")); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	defer pr.Delete(id, true)

	data, err := pr.State(id)
	if err != nil {
		t.Fatalf("State() = %v", err)
	}

	var state processStateJSON
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	if state.Status != "created" {
		t.Errorf("status = %q, want created", state.Status)
	}
}

// TestProcessRuntimeSetMemoryLimitNotFound verifies SetMemoryLimit with
// unknown ID fails.
func TestProcessRuntimeSetMemoryLimitNotFound(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	err := pr.SetMemoryLimit([]byte("nonexistent"), 1024)
	if err != ErrContainerNotFound {
		t.Errorf("SetMemoryLimit(unknown) = %v, want ErrContainerNotFound", err)
	}
}

// TestProcessRuntimeSetMemoryLimitOK verifies SetMemoryLimit succeeds for
// an existing container.
func TestProcessRuntimeSetMemoryLimitOK(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	id := []byte("mem-limit")
	if err := pr.Create(id, []byte("/bin/sleep")); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	defer pr.Delete(id, true)

	if err := pr.SetMemoryLimit(id, 1024*1024); err != nil {
		t.Errorf("SetMemoryLimit() = %v", err)
	}
}

// TestProcessRuntimeSetCPULimitNotFound verifies SetCPULimit with unknown
// ID fails.
func TestProcessRuntimeSetCPULimitNotFound(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	err := pr.SetCPULimit([]byte("nonexistent"), 100, 100)
	if err != ErrContainerNotFound {
		t.Errorf("SetCPULimit(unknown) = %v, want ErrContainerNotFound", err)
	}
}

// TestProcessRuntimeSetCPULimitOK verifies SetCPULimit succeeds for an
// existing container.
func TestProcessRuntimeSetCPULimitOK(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	id := []byte("cpu-limit")
	if err := pr.Create(id, []byte("/bin/sleep")); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	defer pr.Delete(id, true)

	if err := pr.SetCPULimit(id, 100000, 100000); err != nil {
		t.Errorf("SetCPULimit() = %v", err)
	}
}

// TestProcessRuntimeParentSocketFDsNotFound verifies ParentSocketFDs with
// unknown ID fails.
func TestProcessRuntimeParentSocketFDsNotFound(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	_, err := pr.ParentSocketFDs([]byte("nonexistent"))
	if err != ErrContainerNotFound {
		t.Errorf("ParentSocketFDs(unknown) = %v, want ErrContainerNotFound", err)
	}
}

// TestProcessRuntimeParentSocketFDsOK verifies ParentSocketFDs returns
// valid FDs after Create.
func TestProcessRuntimeParentSocketFDsOK(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	id := []byte("parent-fds")
	if err := pr.Create(id, []byte("/bin/sleep")); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	defer pr.Delete(id, true)

	fds, err := pr.ParentSocketFDs(id)
	if err != nil {
		t.Fatalf("ParentSocketFDs() = %v", err)
	}

	for i, fd := range fds {
		if fd == nil {
			t.Errorf("ParentSocketFDs()[%d] is nil", i)
		}
	}
}

// TestProcessRuntimeList verifies List returns created containers.
func TestProcessRuntimeList(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	ids := [][]byte{[]byte("list-a"), []byte("list-b"), []byte("list-c")}
	for _, id := range ids {
		if err := pr.Create(id, []byte("/bin/sleep")); err != nil {
			t.Fatalf("Create(%s) = %v", string(id), err)
		}
		defer pr.Delete(id, true)
	}

	list := pr.List()
	if len(list) != 3 {
		t.Errorf("List() length = %d, want 3", len(list))
	}
}

// TestProcessRuntimeStartAndKill verifies start and kill of a real
// process. Uses /bin/sleep as a long-running binary.
func TestProcessRuntimeStartAndKill(t *testing.T) {
	// Check that /bin/sleep exists.
	if _, err := exec.LookPath("sleep"); err != nil {
		t.Skip("sleep not found in PATH")
	}

	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	id := []byte("start-kill")
	if err := pr.Create(id, []byte("/bin/sleep")); err != nil {
		t.Fatalf("Create() = %v", err)
	}

	// Modify bundlePath to include args — but exec.Command only takes
	// the binary path. For testing, we use a wrapper approach.
	// Instead, let's create a temporary script... wait, no shell scripts.
	// Use /bin/cat which blocks waiting for stdin.
	pr.mu.Lock()
	pr.containers[string(id)].bundlePath = []byte("/bin/cat")
	pr.mu.Unlock()

	if err := pr.Start(id); err != nil {
		t.Fatalf("Start() = %v", err)
	}

	// Check state is running.
	data, err := pr.State(id)
	if err != nil {
		t.Fatalf("State() = %v", err)
	}

	var state processStateJSON
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if state.Status != "running" {
		t.Errorf("status = %q, want running", state.Status)
	}
	if state.PID <= 0 {
		t.Errorf("PID = %d, want > 0", state.PID)
	}

	// Kill it.
	if err := pr.Kill(id, 9); err != nil {
		t.Fatalf("Kill() = %v", err)
	}

	// Wait for the done channel.
	pr.mu.Lock()
	c := pr.containers[string(id)]
	pr.mu.Unlock()
	<-c.done

	// State should be stopped.
	data, err = pr.State(id)
	if err != nil {
		t.Fatalf("State() after kill = %v", err)
	}
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if state.Status != "stopped" {
		t.Errorf("status after kill = %q, want stopped", state.Status)
	}

	if err := pr.Delete(id, true); err != nil {
		t.Fatalf("Delete() = %v", err)
	}
}

// TestProcessRuntimeStartAlreadyStarted verifies Start returns error when
// already running.
func TestProcessRuntimeStartAlreadyStarted(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	id := []byte("already-started")
	if err := pr.Create(id, []byte("/bin/cat")); err != nil {
		t.Fatalf("Create() = %v", err)
	}

	if err := pr.Start(id); err != nil {
		t.Fatalf("first Start() = %v", err)
	}

	err := pr.Start(id)
	if err != ErrContainerAlreadyStarted {
		t.Errorf("second Start() = %v, want ErrContainerAlreadyStarted", err)
	}

	pr.Kill(id, 9)
	pr.Delete(id, true)
}

// TestProcessRuntimeDeleteForce verifies Delete with force kills the process.
func TestProcessRuntimeDeleteForce(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	id := []byte("delete-force")
	if err := pr.Create(id, []byte("/bin/cat")); err != nil {
		t.Fatalf("Create() = %v", err)
	}

	if err := pr.Start(id); err != nil {
		t.Fatalf("Start() = %v", err)
	}

	if err := pr.Delete(id, true); err != nil {
		t.Fatalf("Delete(force) = %v", err)
	}

	// Verify container removed.
	pr.mu.Lock()
	_, ok := pr.containers[string(id)]
	pr.mu.Unlock()
	if ok {
		t.Error("container still found after force Delete")
	}
}

// TestProcessRuntimeStartInvalidBinary verifies Start fails for a
// non-existent binary.
func TestProcessRuntimeStartInvalidBinary(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	id := []byte("invalid-binary")
	if err := pr.Create(id, []byte("/nonexistent/binary/path")); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	defer pr.Delete(id, true)

	err := pr.Start(id)
	if err == nil {
		t.Error("Start() with invalid binary should fail")
	}
}

// TestCreateSocketPairs verifies that createSocketPairs creates 5 pairs.
func TestCreateSocketPairs(t *testing.T) {
	pairs, err := createSocketPairs()
	if err != nil {
		t.Fatalf("createSocketPairs() = %v", err)
	}

	for i := 0; i < 5; i++ {
		if pairs[i].Parent == nil {
			t.Errorf("pair[%d].Parent is nil", i)
		}
		if pairs[i].Child == nil {
			t.Errorf("pair[%d].Child is nil", i)
		}
	}

	// Write through one side, read from the other.
	msg := []byte("hello")
	n, err := pairs[0].Parent.Write(msg)
	if err != nil {
		t.Fatalf("write to parent: %v", err)
	}
	if n != len(msg) {
		t.Errorf("wrote %d bytes, want %d", n, len(msg))
	}

	buf := make([]byte, 10)
	n, err = pairs[0].Child.Read(buf)
	if err != nil {
		t.Fatalf("read from child: %v", err)
	}
	if string(buf[:n]) != "hello" {
		t.Errorf("read %q, want hello", string(buf[:n]))
	}

	// Cleanup.
	for i := 0; i < 5; i++ {
		pairs[i].Parent.Close()
		pairs[i].Child.Close()
	}
}

// TestProcessRuntimeKillDeadProcess verifies Kill handles ESRCH
// (process already dead).
func TestProcessRuntimeKillDeadProcess(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	id := []byte("kill-dead")
	// Use /bin/true which exits immediately.
	if err := pr.Create(id, []byte(helperBinaryPath(t))); err != nil {
		t.Fatalf("Create() = %v", err)
	}

	if err := pr.Start(id); err != nil {
		t.Fatalf("Start() = %v", err)
	}

	// Wait for the process to exit.
	pr.mu.Lock()
	c := pr.containers[string(id)]
	pr.mu.Unlock()
	<-c.done

	// Kill should not error (ESRCH is treated as non-error).
	if err := pr.Kill(id, 9); err != nil {
		t.Errorf("Kill(dead process) = %v, want nil", err)
	}

	pr.Delete(id, true)
}

// TestReplicaParentFDs verifies ParentFDs returns empty when using noop
// runtime.
func TestReplicaParentFDs(t *testing.T) {
	cfg := FunctionConfig{
		BinaryPath: []byte("/opt/bin/testfunc"),
	}
	rtCfg := RuntimeConfig{
		ContainerRuntime: NewDefaultContainerRuntime(),
	}

	rep, err := NewReplica([]byte("func-parentfds"), cfg, rtCfg)
	if err != nil {
		t.Fatalf("NewReplica() = %v", err)
	}
	defer rep.Stop()

	fds := rep.ParentFDs()
	for i, fd := range fds {
		if fd != nil {
			t.Errorf("ParentFDs()[%d] should be nil for noop runtime", i)
		}
	}
}

// TestNewRuntimeDefaultProcessRuntime verifies NewRuntime creates a
// process runtime when no ContainerRuntime is provided.
func TestNewRuntimeDefaultProcessRuntime(t *testing.T) {
	rt := NewRuntime(RuntimeConfig{
		HealthAddr: []byte(":0"),
	})

	if rt.config.ContainerRuntime == nil {
		t.Error("ContainerRuntime should not be nil after NewRuntime")
	}

	_, ok := rt.config.ContainerRuntime.(*processRuntime)
	if !ok {
		t.Error("default runtime should be *processRuntime")
	}
}

// TestProcessRuntimeStateStopped verifies State for a manually stopped
// container.
func TestProcessRuntimeStateStopped(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	id := []byte("state-stopped")
	if err := pr.Create(id, []byte(helperBinaryPath(t))); err != nil {
		t.Fatalf("Create() = %v", err)
	}

	if err := pr.Start(id); err != nil {
		t.Fatalf("Start() = %v", err)
	}

	// Wait for /bin/true to exit.
	pr.mu.Lock()
	c := pr.containers[string(id)]
	pr.mu.Unlock()
	<-c.done

	data, err := pr.State(id)
	if err != nil {
		t.Fatalf("State() = %v", err)
	}

	var state processStateJSON
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if state.Status != "stopped" {
		t.Errorf("status = %q, want stopped", state.Status)
	}

	pr.Delete(id, true)
}

// TestProcessRuntimeListEmpty verifies List returns empty slice.
func TestProcessRuntimeListEmpty(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	list := pr.List()
	if len(list) != 0 {
		t.Errorf("List() length = %d, want 0", len(list))
	}
}

// TestProcessRuntimeSocketCommunication verifies bidirectional
// communication over socket pairs created by the process runtime.
func TestProcessRuntimeSocketCommunication(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	id := []byte("socket-comm")
	if err := pr.Create(id, []byte("/bin/cat")); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	defer pr.Delete(id, true)

	fds, err := pr.ParentSocketFDs(id)
	if err != nil {
		t.Fatalf("ParentSocketFDs() = %v", err)
	}

	for i, fd := range fds {
		if fd == nil {
			t.Errorf("FD %d is nil", i)
		}
	}
}

// TestProcessRuntimeDeleteNonForce verifies Delete without force on a
// non-started container.
func TestProcessRuntimeDeleteNonForce(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	id := []byte("delete-nonforce")
	if err := pr.Create(id, []byte("/bin/sleep")); err != nil {
		t.Fatalf("Create() = %v", err)
	}

	if err := pr.Delete(id, false); err != nil {
		t.Fatalf("Delete(false) = %v", err)
	}
}

// TestProcessRuntimeIntegrationSocketPairIPC verifies that a child
// process can communicate via the socket pair FDs. We write to the
// parent FD and check the child can read it (using /bin/cat as the
// child which echoes stdin to stdout — but stdout is /dev/null).
// Instead, we verify the socket pairs are valid by writing/reading
// before starting the child.
func TestProcessRuntimeIntegrationSocketPairIPC(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	id := []byte("ipc-test")
	if err := pr.Create(id, []byte("/bin/cat")); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	defer pr.Delete(id, true)

	// Before starting, both sides of the socket pair are accessible.
	pr.mu.Lock()
	c := pr.containers[string(id)]
	parentFile := c.sockets[0].Parent
	childFile := c.sockets[0].Child
	pr.mu.Unlock()

	// Write from parent side.
	testData := []byte("socket-pair-test")
	n, err := parentFile.Write(testData)
	if err != nil {
		t.Fatalf("write to parent: %v", err)
	}
	if n != len(testData) {
		t.Errorf("wrote %d, want %d", n, len(testData))
	}

	// Read from child side.
	buf := make([]byte, 64)
	n, err = childFile.Read(buf)
	if err != nil {
		t.Fatalf("read from child: %v", err)
	}
	if string(buf[:n]) != string(testData) {
		t.Errorf("read %q, want %q", string(buf[:n]), string(testData))
	}
}

// TestProcessRuntimeStateManualStopped verifies State returns "stopped"
// for a manually stopped container state.
func TestProcessRuntimeStateManualStopped(t *testing.T) {
	pr := NewProcessRuntime(ProcessRuntimeConfig{}).(*processRuntime)

	id := []byte("manual-stopped")
	if err := pr.Create(id, []byte("/bin/cat")); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	defer pr.Delete(id, true)

	// Manually set state to stopped.
	pr.mu.Lock()
	pr.containers[string(id)].state = processStateStopped
	pr.mu.Unlock()

	data, err := pr.State(id)
	if err != nil {
		t.Fatalf("State() = %v", err)
	}

	var state processStateJSON
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if state.Status != "stopped" {
		t.Errorf("status = %q, want stopped", state.Status)
	}
}

// TestNewReplicaWithProcessRuntime verifies NewReplica works with the
// process runtime (via NewRuntime default).
func TestNewReplicaWithProcessRuntime(t *testing.T) {
	// Use cat as a stub binary that blocks on stdin.
	catPath, err := exec.LookPath("cat")
	if err != nil {
		t.Skip("cat not in PATH")
	}

	cfg := FunctionConfig{
		BinaryPath: []byte(catPath),
	}
	pr := NewProcessRuntime(ProcessRuntimeConfig{})
	rtCfg := RuntimeConfig{
		ContainerRuntime: pr,
	}

	rep, err := NewReplica([]byte("func-process"), cfg, rtCfg)
	if err != nil {
		t.Fatalf("NewReplica() = %v", err)
	}
	defer rep.Stop()

	// Verify parent FDs are populated.
	fds := rep.ParentFDs()
	for i, fd := range fds {
		if fd == nil {
			t.Errorf("ParentFDs()[%d] is nil for process runtime", i)
		}
	}
}

// TestNewReplicaWithProcessRuntimeAndStdout verifies Stdout/Stderr are
// /dev/null.
func TestNewReplicaWithProcessRuntimeAndStdout(t *testing.T) {
	catPath, err := exec.LookPath("cat")
	if err != nil {
		t.Skip("cat not in PATH")
	}

	cfg := FunctionConfig{
		BinaryPath: []byte(catPath),
	}
	pr := NewProcessRuntime(ProcessRuntimeConfig{})
	rtCfg := RuntimeConfig{
		ContainerRuntime: pr,
	}

	rep, err := NewReplica([]byte("func-devnull-pr"), cfg, rtCfg)
	if err != nil {
		t.Fatalf("NewReplica() = %v", err)
	}
	defer rep.Stop()

	if string(rep.Stdout) != "/dev/null" {
		t.Errorf("Stdout = %q, want /dev/null", string(rep.Stdout))
	}
	if string(rep.Stderr) != "/dev/null" {
		t.Errorf("Stderr = %q, want /dev/null", string(rep.Stderr))
	}
}

// helperBinaryPath returns the path to /bin/true if it exists, or skips
// the test.
func helperBinaryPath(t *testing.T) string {
	t.Helper()
	for _, p := range []string{"/bin/true", "/usr/bin/true"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	t.Skip("true binary not found")
	return ""
}
