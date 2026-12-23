package launcher

import (
	"errors"
	"sync"
	"testing"
)

// mockRuntime implements ContainerRuntime for testing.
type mockRuntime struct {
	mu         sync.Mutex
	created    map[string]bool
	started    map[string]bool
	killed     map[string]int
	deleted    map[string]bool
	failCreate map[string]bool
	failStart  map[string]bool
}

func newMockRuntime() *mockRuntime {
	return &mockRuntime{
		created:    make(map[string]bool),
		started:    make(map[string]bool),
		killed:     make(map[string]int),
		deleted:    make(map[string]bool),
		failCreate: make(map[string]bool),
		failStart:  make(map[string]bool),
	}
}

func (m *mockRuntime) Create(id []byte, bundlePath []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failCreate[string(id)] {
		return errors.New("mock: create failed")
	}
	m.created[string(id)] = true
	return nil
}

func (m *mockRuntime) Start(id []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failStart[string(id)] {
		return errors.New("mock: start failed")
	}
	m.started[string(id)] = true
	return nil
}

func (m *mockRuntime) Kill(id []byte, signal int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.killed[string(id)] = signal
	return nil
}

func (m *mockRuntime) Delete(id []byte, force bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deleted[string(id)] = true
	return nil
}

func (m *mockRuntime) State(id []byte) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.started[string(id)] {
		return []byte(`{"status":"running"}`), nil
	}
	return []byte(`{"status":"stopped"}`), nil
}

// TestStartAllServices verifies that Start creates and starts all 7 services.
func TestStartAllServices(t *testing.T) {
	rt := newMockRuntime()
	l := NewLauncher(rt, []byte("/bundles"))

	if err := l.Start(); err != nil {
		t.Fatalf("Start() = %v, want nil", err)
	}

	if !l.IsRunning() {
		t.Error("IsRunning() = false after Start()")
	}

	for _, svc := range AllServices {
		name := string(svc)
		if !rt.created[name] {
			t.Errorf("service %s not created", name)
		}
		if !rt.started[name] {
			t.Errorf("service %s not started", name)
		}
	}
}

// TestStartAlreadyRunning verifies that Start returns ErrAlreadyRunning.
func TestStartAlreadyRunning(t *testing.T) {
	rt := newMockRuntime()
	l := NewLauncher(rt, []byte("/bundles"))

	if err := l.Start(); err != nil {
		t.Fatalf("first Start() = %v", err)
	}

	err := l.Start()
	if !errors.Is(err, ErrAlreadyRunning) {
		t.Errorf("second Start() = %v, want ErrAlreadyRunning", err)
	}
}

// TestStopAllServices verifies that Stop kills and deletes all containers.
func TestStopAllServices(t *testing.T) {
	rt := newMockRuntime()
	l := NewLauncher(rt, []byte("/bundles"))

	if err := l.Start(); err != nil {
		t.Fatalf("Start() = %v", err)
	}

	if err := l.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}

	if l.IsRunning() {
		t.Error("IsRunning() = true after Stop()")
	}

	for _, svc := range AllServices {
		name := string(svc)
		if _, ok := rt.killed[name]; !ok {
			t.Errorf("service %s not killed", name)
		}
		if !rt.deleted[name] {
			t.Errorf("service %s not deleted", name)
		}
	}
}

// TestStopNotRunning verifies that Stop returns ErrNotRunning.
func TestStopNotRunning(t *testing.T) {
	rt := newMockRuntime()
	l := NewLauncher(rt, []byte("/bundles"))

	err := l.Stop()
	if !errors.Is(err, ErrNotRunning) {
		t.Errorf("Stop() = %v, want ErrNotRunning", err)
	}
}

// TestRestart verifies that Restart stops and starts services.
func TestRestart(t *testing.T) {
	rt := newMockRuntime()
	l := NewLauncher(rt, []byte("/bundles"))

	if err := l.Start(); err != nil {
		t.Fatalf("Start() = %v", err)
	}

	if err := l.Restart(); err != nil {
		t.Fatalf("Restart() = %v", err)
	}

	if !l.IsRunning() {
		t.Error("IsRunning() = false after Restart()")
	}
}

// TestRestartWhenStopped verifies that Restart works when not running.
func TestRestartWhenStopped(t *testing.T) {
	rt := newMockRuntime()
	l := NewLauncher(rt, []byte("/bundles"))

	if err := l.Restart(); err != nil {
		t.Fatalf("Restart() from stopped = %v", err)
	}

	if !l.IsRunning() {
		t.Error("IsRunning() = false after Restart()")
	}
}

// TestStartRollbackOnCreateFailure verifies cleanup when Create fails.
func TestStartRollbackOnCreateFailure(t *testing.T) {
	rt := newMockRuntime()
	rt.failCreate["zombie-hub"] = true
	l := NewLauncher(rt, []byte("/bundles"))

	err := l.Start()
	if err == nil {
		t.Fatal("Start() = nil, want error")
	}
	if !errors.Is(err, ErrServiceStart) {
		t.Errorf("Start() = %v, want ErrServiceStart", err)
	}
	if l.IsRunning() {
		t.Error("IsRunning() = true after failed Start()")
	}
}

// TestStartRollbackOnStartFailure verifies cleanup when Start fails.
func TestStartRollbackOnStartFailure(t *testing.T) {
	rt := newMockRuntime()
	rt.failStart["zombie-cfg"] = true
	l := NewLauncher(rt, []byte("/bundles"))

	err := l.Start()
	if err == nil {
		t.Fatal("Start() = nil, want error")
	}
	if !errors.Is(err, ErrServiceStart) {
		t.Errorf("Start() = %v, want ErrServiceStart", err)
	}
	if l.IsRunning() {
		t.Error("IsRunning() = true after failed Start()")
	}
}

// TestContainerStateRunning verifies the state of a running container.
func TestContainerStateRunning(t *testing.T) {
	rt := newMockRuntime()
	l := NewLauncher(rt, []byte("/bundles"))

	if err := l.Start(); err != nil {
		t.Fatalf("Start() = %v", err)
	}

	state := l.ContainerState(ServiceZombieEdge)
	if state != StateRunning {
		t.Errorf("ContainerState(zombie-edge) = %d, want StateRunning", state)
	}
}

// TestContainerStateUnknown verifies that an unknown service returns StateStopped.
func TestContainerStateUnknown(t *testing.T) {
	rt := newMockRuntime()
	l := NewLauncher(rt, []byte("/bundles"))

	state := l.ContainerState(ServiceName([]byte("unknown")))
	if state != StateStopped {
		t.Errorf("ContainerState(unknown) = %d, want StateStopped", state)
	}
}

// TestContainerStateStopped verifies the state after stopping.
func TestContainerStateStopped(t *testing.T) {
	rt := newMockRuntime()
	l := NewLauncher(rt, []byte("/bundles"))

	if err := l.Start(); err != nil {
		t.Fatalf("Start() = %v", err)
	}
	if err := l.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}

	state := l.ContainerState(ServiceZombieEdge)
	if state != StateStopped {
		t.Errorf("ContainerState(zombie-edge) = %d, want StateStopped", state)
	}
}

// TestBundlePath verifies that bundle paths are constructed correctly.
func TestBundlePath(t *testing.T) {
	l := NewLauncher(nil, []byte("/opt/bundles"))
	got := string(l.bundlePath(ServiceZombieEdge))
	want := "/opt/bundles/zombie-edge"
	if got != want {
		t.Errorf("bundlePath() = %q, want %q", got, want)
	}
}

// TestAllServicesCount verifies the number of services.
func TestAllServicesCount(t *testing.T) {
	if len(AllServices) != 7 {
		t.Errorf("len(AllServices) = %d, want 7", len(AllServices))
	}
}

// TestZombiedIsLast verifies that zombied is the last service to start.
func TestZombiedIsLast(t *testing.T) {
	last := AllServices[len(AllServices)-1]
	if string(last) != "zombied" {
		t.Errorf("last service = %s, want zombied", string(last))
	}
}

// TestKillSignal verifies that Stop sends SIGTERM (15).
func TestKillSignal(t *testing.T) {
	rt := newMockRuntime()
	l := NewLauncher(rt, []byte("/bundles"))

	if err := l.Start(); err != nil {
		t.Fatalf("Start() = %v", err)
	}
	if err := l.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}

	for _, svc := range AllServices {
		sig := rt.killed[string(svc)]
		if sig != 15 {
			t.Errorf("service %s killed with signal %d, want 15", string(svc), sig)
		}
	}
}
