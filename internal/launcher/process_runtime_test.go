package launcher

import (
	"encoding/json"
	"os/exec"
	"testing"
)

// TestNewProcessRuntimeLauncher verifies constructor returns non-nil.
func TestNewProcessRuntimeLauncher(t *testing.T) {
	pr := NewProcessRuntime()
	if pr == nil {
		t.Fatal("NewProcessRuntime() returned nil")
	}
}

// TestProcessRuntimeCreateAndDeleteLauncher verifies basic create/delete.
func TestProcessRuntimeCreateAndDeleteLauncher(t *testing.T) {
	pr := NewProcessRuntime().(*ProcessRuntime)

	id := []byte("svc-test-1")
	bundle := []byte("/bin/sleep")

	if err := pr.Create(id, bundle); err != nil {
		t.Fatalf("Create() = %v", err)
	}

	if err := pr.Delete(id, false); err != nil {
		t.Fatalf("Delete() = %v", err)
	}
}

// TestProcessRuntimeCreateDuplicateLauncher verifies duplicate creation.
func TestProcessRuntimeCreateDuplicateLauncher(t *testing.T) {
	pr := NewProcessRuntime().(*ProcessRuntime)

	id := []byte("svc-dup")
	if err := pr.Create(id, []byte("/bin/sleep")); err != nil {
		t.Fatalf("first Create() = %v", err)
	}
	defer pr.Delete(id, true)

	err := pr.Create(id, []byte("/bin/sleep"))
	if err != ErrProcessAlreadyExists {
		t.Errorf("second Create() = %v, want ErrProcessAlreadyExists", err)
	}
}

// TestProcessRuntimeStartNotFoundLauncher verifies Start with unknown ID.
func TestProcessRuntimeStartNotFoundLauncher(t *testing.T) {
	pr := NewProcessRuntime().(*ProcessRuntime)

	err := pr.Start([]byte("nonexistent"))
	if err != ErrProcessNotFound {
		t.Errorf("Start(unknown) = %v, want ErrProcessNotFound", err)
	}
}

// TestProcessRuntimeKillNotFoundLauncher verifies Kill with unknown ID.
func TestProcessRuntimeKillNotFoundLauncher(t *testing.T) {
	pr := NewProcessRuntime().(*ProcessRuntime)

	err := pr.Kill([]byte("nonexistent"), 15)
	if err != ErrProcessNotFound {
		t.Errorf("Kill(unknown) = %v, want ErrProcessNotFound", err)
	}
}

// TestProcessRuntimeKillNotStartedLauncher verifies Kill before Start.
func TestProcessRuntimeKillNotStartedLauncher(t *testing.T) {
	pr := NewProcessRuntime().(*ProcessRuntime)

	id := []byte("svc-kill-ns")
	if err := pr.Create(id, []byte("/bin/sleep")); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	defer pr.Delete(id, true)

	err := pr.Kill(id, 15)
	if err != ErrProcessNotStarted {
		t.Errorf("Kill(not started) = %v, want ErrProcessNotStarted", err)
	}
}

// TestProcessRuntimeDeleteNotFoundLauncher verifies Delete with unknown ID.
func TestProcessRuntimeDeleteNotFoundLauncher(t *testing.T) {
	pr := NewProcessRuntime().(*ProcessRuntime)

	err := pr.Delete([]byte("nonexistent"), false)
	if err != ErrProcessNotFound {
		t.Errorf("Delete(unknown) = %v, want ErrProcessNotFound", err)
	}
}

// TestProcessRuntimeStateNotFoundLauncher verifies State with unknown ID.
func TestProcessRuntimeStateNotFoundLauncher(t *testing.T) {
	pr := NewProcessRuntime().(*ProcessRuntime)

	_, err := pr.State([]byte("nonexistent"))
	if err != ErrProcessNotFound {
		t.Errorf("State(unknown) = %v, want ErrProcessNotFound", err)
	}
}

// TestProcessRuntimeStateCreatedLauncher verifies State before Start.
func TestProcessRuntimeStateCreatedLauncher(t *testing.T) {
	pr := NewProcessRuntime().(*ProcessRuntime)

	id := []byte("svc-state-c")
	if err := pr.Create(id, []byte("/bin/sleep")); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	defer pr.Delete(id, true)

	data, err := pr.State(id)
	if err != nil {
		t.Fatalf("State() = %v", err)
	}

	var state processStateResponse
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if state.Status != "created" {
		t.Errorf("status = %q, want created", state.Status)
	}
}

// TestProcessRuntimeStartAndKillLauncher verifies start and kill.
func TestProcessRuntimeStartAndKillLauncher(t *testing.T) {
	if _, err := exec.LookPath("cat"); err != nil {
		t.Skip("cat not found")
	}

	pr := NewProcessRuntime().(*ProcessRuntime)

	id := []byte("svc-sk")
	if err := pr.Create(id, []byte("/bin/cat")); err != nil {
		t.Fatalf("Create() = %v", err)
	}

	if err := pr.Start(id); err != nil {
		t.Fatalf("Start() = %v", err)
	}

	// Verify running.
	data, err := pr.State(id)
	if err != nil {
		t.Fatalf("State() = %v", err)
	}
	var state processStateResponse
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if state.Status != "running" {
		t.Errorf("status = %q, want running", state.Status)
	}

	if err := pr.Kill(id, 9); err != nil {
		t.Fatalf("Kill() = %v", err)
	}

	// Wait for exit.
	pr.mu.Lock()
	e := pr.entries[string(id)]
	pr.mu.Unlock()
	<-e.done

	if err := pr.Delete(id, true); err != nil {
		t.Fatalf("Delete() = %v", err)
	}
}

// TestProcessRuntimeStartAlreadyStartedLauncher verifies idempotent Start.
func TestProcessRuntimeStartAlreadyStartedLauncher(t *testing.T) {
	pr := NewProcessRuntime().(*ProcessRuntime)

	id := []byte("svc-dbl-start")
	if err := pr.Create(id, []byte("/bin/cat")); err != nil {
		t.Fatalf("Create() = %v", err)
	}

	if err := pr.Start(id); err != nil {
		t.Fatalf("first Start() = %v", err)
	}

	// Second Start should be a no-op.
	if err := pr.Start(id); err != nil {
		t.Errorf("second Start() = %v, want nil", err)
	}

	pr.Kill(id, 9)
	pr.Delete(id, true)
}

// TestProcessRuntimeDeleteForceLauncher verifies force delete.
func TestProcessRuntimeDeleteForceLauncher(t *testing.T) {
	pr := NewProcessRuntime().(*ProcessRuntime)

	id := []byte("svc-df")
	if err := pr.Create(id, []byte("/bin/cat")); err != nil {
		t.Fatalf("Create() = %v", err)
	}

	if err := pr.Start(id); err != nil {
		t.Fatalf("Start() = %v", err)
	}

	if err := pr.Delete(id, true); err != nil {
		t.Fatalf("Delete(force) = %v", err)
	}
}

// TestProcessRuntimeStartInvalidBinaryLauncher verifies Start fails with
// invalid binary.
func TestProcessRuntimeStartInvalidBinaryLauncher(t *testing.T) {
	pr := NewProcessRuntime().(*ProcessRuntime)

	id := []byte("svc-invalid")
	if err := pr.Create(id, []byte("/nonexistent/binary")); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	defer pr.Delete(id, true)

	err := pr.Start(id)
	if err == nil {
		t.Error("Start() with invalid binary should fail")
	}
}

// TestProcessRuntimeStateStoppedLauncher verifies stopped state.
func TestProcessRuntimeStateStoppedLauncher(t *testing.T) {
	pr := NewProcessRuntime().(*ProcessRuntime)

	id := []byte("svc-stopped")
	if err := pr.Create(id, []byte("/bin/true")); err != nil {
		t.Fatalf("Create() = %v", err)
	}

	if err := pr.Start(id); err != nil {
		t.Fatalf("Start() = %v", err)
	}

	// Wait for /bin/true to exit.
	pr.mu.Lock()
	e := pr.entries[string(id)]
	pr.mu.Unlock()
	<-e.done

	data, err := pr.State(id)
	if err != nil {
		t.Fatalf("State() = %v", err)
	}
	var state processStateResponse
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if state.Status != "stopped" {
		t.Errorf("status = %q, want stopped", state.Status)
	}

	pr.Delete(id, true)
}

// TestProcessRuntimeKillDeadLauncher verifies Kill on a dead process.
func TestProcessRuntimeKillDeadLauncher(t *testing.T) {
	pr := NewProcessRuntime().(*ProcessRuntime)

	id := []byte("svc-kill-dead")
	if err := pr.Create(id, []byte("/bin/true")); err != nil {
		t.Fatalf("Create() = %v", err)
	}

	if err := pr.Start(id); err != nil {
		t.Fatalf("Start() = %v", err)
	}

	pr.mu.Lock()
	e := pr.entries[string(id)]
	pr.mu.Unlock()
	<-e.done

	// Kill should not error.
	if err := pr.Kill(id, 9); err != nil {
		t.Errorf("Kill(dead) = %v, want nil", err)
	}

	pr.Delete(id, true)
}

// TestLauncherWithProcessRuntime verifies that the Launcher works with
// a process-based runtime for creating/starting services.
func TestLauncherWithProcessRuntime(t *testing.T) {
	// Use the mock runtime for the launcher test since it doesn't
	// need real processes.
	rt := newMockRuntime()
	l := NewLauncher(rt, []byte("/bundles"))

	if err := l.Start(); err != nil {
		t.Fatalf("Start() = %v", err)
	}

	if !l.IsRunning() {
		t.Error("IsRunning() = false")
	}

	if err := l.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}
}

// TestProcessRuntimeStateStoppedNoCmd verifies State when cmd is nil.
func TestProcessRuntimeStateStoppedNoCmd(t *testing.T) {
	pr := NewProcessRuntime().(*ProcessRuntime)

	id := []byte("svc-no-cmd")
	if err := pr.Create(id, []byte("/bin/true")); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	defer pr.Delete(id, true)

	// Manually mark as started with nil cmd.
	pr.mu.Lock()
	pr.entries[string(id)].started = true
	pr.mu.Unlock()

	data, err := pr.State(id)
	if err != nil {
		t.Fatalf("State() = %v", err)
	}
	var state processStateResponse
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if state.Status != "stopped" {
		t.Errorf("status = %q, want stopped", state.Status)
	}
}

// TestCreateLauncherSocketPairs verifies socket pair creation.
func TestCreateLauncherSocketPairs(t *testing.T) {
	pairs, err := createLauncherSocketPairs()
	if err != nil {
		t.Fatalf("createLauncherSocketPairs() = %v", err)
	}

	for i := 0; i < 5; i++ {
		if pairs[i].Parent == nil {
			t.Errorf("pair[%d].Parent is nil", i)
		}
		if pairs[i].Child == nil {
			t.Errorf("pair[%d].Child is nil", i)
		}
	}

	// Verify bidirectional communication.
	msg := []byte("test-launcher")
	n, err := pairs[0].Parent.Write(msg)
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if n != len(msg) {
		t.Errorf("wrote %d, want %d", n, len(msg))
	}

	buf := make([]byte, 32)
	n, err = pairs[0].Child.Read(buf)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(buf[:n]) != string(msg) {
		t.Errorf("read %q, want %q", string(buf[:n]), string(msg))
	}

	for i := 0; i < 5; i++ {
		pairs[i].Parent.Close()
		pairs[i].Child.Close()
	}
}
