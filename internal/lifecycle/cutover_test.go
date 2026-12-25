package lifecycle

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestNewCutoverManager(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)
	if cm == nil {
		t.Fatal("expected non-nil")
	}
}

func TestPreCutoverCheckWrongPhase(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	err := cm.PreCutoverCheck(context.Background(), []byte("h1"))
	if !errors.Is(err, ErrNotParallel) {
		t.Errorf("expected ErrNotParallel, got %v", err)
	}
}

func TestPreCutoverCheckSuccess(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseParallel
	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	err := cm.PreCutoverCheck(context.Background(), []byte("h1"))
	if err != nil {
		t.Fatal(err)
	}
}

func TestPreCutoverCheckTestFuncsFail(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	h.testFuncsFn = func([]byte) error { return errMock }
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseParallel
	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	err := cm.PreCutoverCheck(context.Background(), []byte("h1"))
	if !errors.Is(err, ErrTestFunctionsFailed) {
		t.Errorf("expected ErrTestFunctionsFailed, got %v", err)
	}
}

func TestPreCutoverCheckCutoverPhase(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseCutover
	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	err := cm.PreCutoverCheck(context.Background(), []byte("h1"))
	if err != nil {
		t.Fatal(err)
	}
}

func TestCutoverHostSuccess(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseParallel
	um.state.BlueHosts["h1"] = newTestHostServices([]byte("h1"))
	um.state.GreenHosts["h1"] = newTestHostServices([]byte("h1g"))
	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	result, err := cm.CutoverHost(context.Background(), []byte("h1"))
	if err != nil {
		t.Fatal(err)
	}
	if !result.VIPHandoff {
		t.Error("expected VIP handoff")
	}
	if !result.HealthyUnderLoad {
		t.Error("expected healthy under load")
	}
	if len(um.State().CutoverDone) != 1 {
		t.Error("expected 1 host cut over")
	}
}

func TestCutoverHostWrongPhase(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	_, err := cm.CutoverHost(context.Background(), []byte("h1"))
	if !errors.Is(err, ErrNotParallel) {
		t.Errorf("expected ErrNotParallel, got %v", err)
	}
}

func TestCutoverHostBlueNotFound(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseParallel
	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	result, err := cm.CutoverHost(context.Background(), []byte("missing"))
	if !errors.Is(err, ErrHostNotFound) {
		t.Errorf("expected ErrHostNotFound, got %v", err)
	}
	if result.Err == nil {
		t.Error("result should have error")
	}
}

func TestCutoverHostGreenNotFound(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseParallel
	um.state.BlueHosts["h1"] = newTestHostServices([]byte("h1"))
	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	result, err := cm.CutoverHost(context.Background(), []byte("h1"))
	if !errors.Is(err, ErrHostNotFound) {
		t.Errorf("expected ErrHostNotFound, got %v", err)
	}
	if result.Err == nil {
		t.Error("result should have error")
	}
}

func TestCutoverHostVIPFails(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseParallel

	blueSvc := newTestHostServices([]byte("h1"))
	blueSvc.Edge.(*mockEdge).handoffVIPFn = func([]byte) error { return errMock }
	um.state.BlueHosts["h1"] = blueSvc
	um.state.GreenHosts["h1"] = newTestHostServices([]byte("h1g"))

	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	result, err := cm.CutoverHost(context.Background(), []byte("h1"))
	if !errors.Is(err, ErrVIPHandoffFailed) {
		t.Errorf("expected ErrVIPHandoffFailed, got %v", err)
	}
	if result.VIPHandoff {
		t.Error("VIP handoff should be false")
	}
}

func TestCutoverHostHealthFails(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	h.loadFn = func([]byte) error { return errMock }
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseParallel
	um.state.BlueHosts["h1"] = newTestHostServices([]byte("h1"))
	um.state.GreenHosts["h1"] = newTestHostServices([]byte("h1g"))
	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	result, err := cm.CutoverHost(context.Background(), []byte("h1"))
	if !errors.Is(err, ErrHealthCheckFailed) {
		t.Errorf("expected ErrHealthCheckFailed, got %v", err)
	}
	if result.VIPHandoff != true {
		t.Error("VIP handoff should have succeeded")
	}
	if result.HealthyUnderLoad {
		t.Error("health should be false")
	}
}

func TestAllHostsCutOver(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseParallel
	um.state.BlueHosts["h1"] = newTestHostServices([]byte("h1"))
	um.state.GreenHosts["h1"] = newTestHostServices([]byte("h1g"))
	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	if cm.AllHostsCutOver() {
		t.Error("not all cut over yet")
	}

	_, _ = cm.CutoverHost(context.Background(), []byte("h1"))
	if !cm.AllHostsCutOver() {
		t.Error("all should be cut over")
	}
}

func TestAllHostsCutOverEmpty(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	if cm.AllHostsCutOver() {
		t.Error("empty should not be all cut over")
	}
}

func TestFinishUpgrade(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseParallel
	um.state.BlueHosts["h1"] = newTestHostServices([]byte("h1"))
	um.state.GreenHosts["h1"] = newTestHostServices([]byte("h1g"))
	um.state.CutoverDone = [][]byte{[]byte("h1")}
	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	err := cm.FinishUpgrade(context.Background(), DrainConfig{DrainTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if um.Phase() != PhaseComplete {
		t.Error("expected PhaseComplete")
	}
}

func TestFinishUpgradeNotAllCutOver(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseParallel
	um.state.BlueHosts["h1"] = newTestHostServices([]byte("h1"))
	um.state.BlueHosts["h2"] = newTestHostServices([]byte("h2"))
	um.state.CutoverDone = [][]byte{[]byte("h1")}
	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	err := cm.FinishUpgrade(context.Background(), DrainConfig{DrainTimeout: time.Second})
	if !errors.Is(err, ErrCutoverFailed) {
		t.Errorf("expected ErrCutoverFailed, got %v", err)
	}
}

func TestFinishUpgradeStopSendingFails(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseParallel

	blueSvc := newTestHostServices([]byte("h1"))
	blueSvc.Cfg.(*mockCfg).stopSendingFn = func() error { return errMock }
	um.state.BlueHosts["h1"] = blueSvc
	um.state.GreenHosts["h1"] = newTestHostServices([]byte("h1g"))
	um.state.CutoverDone = [][]byte{[]byte("h1")}

	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	err := cm.FinishUpgrade(context.Background(), DrainConfig{DrainTimeout: time.Second})
	if !errors.Is(err, errMock) {
		t.Errorf("expected errMock, got %v", err)
	}
}

func TestFinishUpgradeDrainFails(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseParallel

	blueSvc := newTestHostServices([]byte("h1"))
	blueSvc.Edge.(*mockEdge).stopIngressFn = func() error { return errMock }
	um.state.BlueHosts["h1"] = blueSvc
	um.state.GreenHosts["h1"] = newTestHostServices([]byte("h1g"))
	um.state.CutoverDone = [][]byte{[]byte("h1")}

	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	err := cm.FinishUpgrade(context.Background(), DrainConfig{DrainTimeout: time.Second})
	if err == nil {
		t.Error("expected error")
	}
}

func TestHostsNotYetCutOver(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.BlueHosts["h1"] = newTestHostServices([]byte("h1"))
	um.state.BlueHosts["h2"] = newTestHostServices([]byte("h2"))
	um.state.CutoverDone = [][]byte{[]byte("h1")}
	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	remaining := cm.HostsNotYetCutOver()
	if len(remaining) != 1 {
		t.Fatalf("expected 1 remaining, got %d", len(remaining))
	}
	if string(remaining[0]) != "h2" {
		t.Errorf("expected h2, got %s", remaining[0])
	}
}

func TestResults(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseParallel
	um.state.BlueHosts["h1"] = newTestHostServices([]byte("h1"))
	um.state.GreenHosts["h1"] = newTestHostServices([]byte("h1g"))
	ds := NewDrainSequencer(c)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	_, _ = cm.CutoverHost(context.Background(), []byte("h1"))
	results := cm.Results()
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
}
