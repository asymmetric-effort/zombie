package lifecycle

import (
	"context"
	"errors"
	"sync"
	"time"
)

var errMock = errors.New("mock error")

// mockEdge implements EdgeController for testing.
type mockEdge struct {
	mu            sync.Mutex
	state         ServiceState
	stopIngressFn func() error
	shutdownFn    func() error
	handoffVIPFn  func([]byte) error
}

func newMockEdge() *mockEdge {
	return &mockEdge{state: ServiceRunning}
}

func (m *mockEdge) StopIngress(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopIngressFn != nil {
		return m.stopIngressFn()
	}
	m.state = ServiceDraining
	return nil
}

func (m *mockEdge) Shutdown(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.shutdownFn != nil {
		return m.shutdownFn()
	}
	m.state = ServiceStopped
	return nil
}

func (m *mockEdge) State() ServiceState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

func (m *mockEdge) HandoffVIP(_ context.Context, target []byte) error {
	if m.handoffVIPFn != nil {
		return m.handoffVIPFn(target)
	}
	return nil
}

// mockCron implements CronController for testing.
type mockCron struct {
	mu                 sync.Mutex
	state              ServiceState
	stopClaimsFn       func() error
	shutdownFn         func() error
	disableSchedulesFn func() error
	enableSchedulesFn  func() error
}

func newMockCron() *mockCron {
	return &mockCron{state: ServiceRunning}
}

func (m *mockCron) StopClaims(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopClaimsFn != nil {
		return m.stopClaimsFn()
	}
	m.state = ServiceDraining
	return nil
}

func (m *mockCron) Shutdown(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.shutdownFn != nil {
		return m.shutdownFn()
	}
	m.state = ServiceStopped
	return nil
}

func (m *mockCron) State() ServiceState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

func (m *mockCron) DisableSchedules(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.disableSchedulesFn != nil {
		return m.disableSchedulesFn()
	}
	return nil
}

func (m *mockCron) EnableSchedules(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.enableSchedulesFn != nil {
		return m.enableSchedulesFn()
	}
	return nil
}

// mockZombied implements ZombiedController for testing.
type mockZombied struct {
	mu           sync.Mutex
	state        ServiceState
	running      int
	waitDrainFn  func(time.Duration) error
	shutdownRtFn func() error
	stopNewReqFn func() error
}

func newMockZombied() *mockZombied {
	return &mockZombied{state: ServiceRunning}
}

func (m *mockZombied) StopNewRequests(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopNewReqFn != nil {
		return m.stopNewReqFn()
	}
	m.state = ServiceDraining
	return nil
}

func (m *mockZombied) WaitDrain(_ context.Context, timeout time.Duration) error {
	if m.waitDrainFn != nil {
		return m.waitDrainFn(timeout)
	}
	return nil
}

func (m *mockZombied) ShutdownRuntime(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.shutdownRtFn != nil {
		return m.shutdownRtFn()
	}
	m.state = ServiceStopped
	return nil
}

func (m *mockZombied) State() ServiceState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

func (m *mockZombied) RunningCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

// mockHub implements HubController for testing.
type mockHub struct {
	mu         sync.Mutex
	state      ServiceState
	shutdownFn func() error
	transferFn func([]byte) error
}

func newMockHub() *mockHub {
	return &mockHub{state: ServiceRunning}
}

func (m *mockHub) Shutdown(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.shutdownFn != nil {
		return m.shutdownFn()
	}
	m.state = ServiceStopped
	return nil
}

func (m *mockHub) State() ServiceState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

func (m *mockHub) TransferBinaries(_ context.Context, target []byte) error {
	if m.transferFn != nil {
		return m.transferFn(target)
	}
	return nil
}

// mockCfg implements CfgController for testing.
type mockCfg struct {
	mu                 sync.Mutex
	state              ServiceState
	ensureReplicatedFn func() error
	deleteAllStateFn   func() error
	shutdownFn         func() error
	copyStateToFn      func([]byte) error
	sendChangesFn      func([]byte) error
	stopSendingFn      func() error
}

func newMockCfg() *mockCfg {
	return &mockCfg{state: ServiceRunning}
}

func (m *mockCfg) EnsureReplicated(_ context.Context) error {
	if m.ensureReplicatedFn != nil {
		return m.ensureReplicatedFn()
	}
	return nil
}

func (m *mockCfg) DeleteAllState(_ context.Context) error {
	if m.deleteAllStateFn != nil {
		return m.deleteAllStateFn()
	}
	return nil
}

func (m *mockCfg) Shutdown(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.shutdownFn != nil {
		return m.shutdownFn()
	}
	m.state = ServiceStopped
	return nil
}

func (m *mockCfg) State() ServiceState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

func (m *mockCfg) CopyStateTo(_ context.Context, target []byte) error {
	if m.copyStateToFn != nil {
		return m.copyStateToFn(target)
	}
	return nil
}

func (m *mockCfg) SendChanges(_ context.Context, target []byte) error {
	if m.sendChangesFn != nil {
		return m.sendChangesFn(target)
	}
	return nil
}

func (m *mockCfg) StopSendingChanges(_ context.Context) error {
	if m.stopSendingFn != nil {
		return m.stopSendingFn()
	}
	return nil
}

// mockLogs implements LogsController for testing.
type mockLogs struct {
	mu      sync.Mutex
	state   ServiceState
	flushFn func() error
}

func newMockLogs() *mockLogs {
	return &mockLogs{state: ServiceRunning}
}

func (m *mockLogs) FlushAndShutdown(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.flushFn != nil {
		return m.flushFn()
	}
	m.state = ServiceStopped
	return nil
}

func (m *mockLogs) State() ServiceState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// mockStats implements StatsController for testing.
type mockStats struct {
	mu      sync.Mutex
	state   ServiceState
	flushFn func() error
}

func newMockStats() *mockStats {
	return &mockStats{state: ServiceRunning}
}

func (m *mockStats) FlushAndShutdown(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.flushFn != nil {
		return m.flushFn()
	}
	m.state = ServiceStopped
	return nil
}

func (m *mockStats) State() ServiceState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// mockCluster implements ClusterController for testing.
type mockCluster struct {
	mu             sync.Mutex
	allowedHosts   map[string]bool
	removedHosts   map[string]bool
	availableHosts map[string]bool
	hostVersions   map[string][]byte
	lockHeld       bool
	removeFn       func([]byte) error
	setAvailableFn func([]byte, bool) error
	hostVersionFn  func([]byte) ([]byte, error)
	installFn      func([]byte, []byte) error
	lockFn         func() (bool, error)
}

func newMockCluster() *mockCluster {
	return &mockCluster{
		allowedHosts:   make(map[string]bool),
		removedHosts:   make(map[string]bool),
		availableHosts: make(map[string]bool),
		hostVersions:   make(map[string][]byte),
	}
}

func (m *mockCluster) RemoveHost(_ context.Context, hostID []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.removeFn != nil {
		return m.removeFn(hostID)
	}
	delete(m.allowedHosts, string(hostID))
	m.removedHosts[string(hostID)] = true
	return nil
}

func (m *mockCluster) IsHostAllowed(hostID []byte) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.allowedHosts[string(hostID)]
}

func (m *mockCluster) SetHostAvailable(_ context.Context, hostID []byte, available bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.setAvailableFn != nil {
		return m.setAvailableFn(hostID, available)
	}
	m.availableHosts[string(hostID)] = available
	return nil
}

func (m *mockCluster) HostVersion(_ context.Context, hostID []byte) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.hostVersionFn != nil {
		return m.hostVersionFn(hostID)
	}
	v, ok := m.hostVersions[string(hostID)]
	if !ok {
		return []byte("1.0.0"), nil
	}
	return v, nil
}

func (m *mockCluster) InstallVersion(_ context.Context, hostID []byte, version []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.installFn != nil {
		return m.installFn(hostID, version)
	}
	m.hostVersions[string(hostID)] = append([]byte(nil), version...)
	return nil
}

func (m *mockCluster) IsFunctionLockHeld(_ context.Context) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.lockFn != nil {
		return m.lockFn()
	}
	return m.lockHeld, nil
}

// mockHealth implements HealthChecker for testing.
type mockHealth struct {
	checkFn     func([]byte) error
	loadFn      func([]byte) error
	testFuncsFn func([]byte) error
}

func newMockHealth() *mockHealth {
	return &mockHealth{}
}

func (m *mockHealth) CheckHealth(_ context.Context, hostID []byte) error {
	if m.checkFn != nil {
		return m.checkFn(hostID)
	}
	return nil
}

func (m *mockHealth) CheckHealthUnderLoad(_ context.Context, hostID []byte) error {
	if m.loadFn != nil {
		return m.loadFn(hostID)
	}
	return nil
}

func (m *mockHealth) RunTestFunctions(_ context.Context, hostID []byte) error {
	if m.testFuncsFn != nil {
		return m.testFuncsFn(hostID)
	}
	return nil
}

// newTestHostServices creates a HostServices with mock controllers.
func newTestHostServices(hostID []byte) *HostServices {
	return &HostServices{
		HostID:  hostID,
		Edge:    newMockEdge(),
		Cron:    newMockCron(),
		Zombied: newMockZombied(),
		Hub:     newMockHub(),
		Cfg:     newMockCfg(),
		Logs:    newMockLogs(),
		Stats:   newMockStats(),
	}
}
