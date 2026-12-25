package lifecycle

import (
	"context"
	"errors"
	"testing"
)

func TestUpgradePhaseString(t *testing.T) {
	tests := []struct {
		phase UpgradePhase
		want  string
	}{
		{PhaseNone, "none"},
		{PhaseGreenStart, "green-start"},
		{PhaseGreenCluster, "green-cluster"},
		{PhaseStateCopy, "state-copy"},
		{PhaseReplication, "replication"},
		{PhaseParallel, "parallel"},
		{PhaseCutover, "cutover"},
		{PhaseComplete, "complete"},
		{UpgradePhase(99), "unknown"},
	}
	for _, tt := range tests {
		if got := tt.phase.String(); got != tt.want {
			t.Errorf("UpgradePhase(%d).String() = %q, want %q", tt.phase, got, tt.want)
		}
	}
}

func TestNewUpgradeManager(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	if um == nil {
		t.Fatal("expected non-nil")
	}
	if um.Phase() != PhaseNone {
		t.Error("expected PhaseNone")
	}
}

func TestValidateUpgradeInProgress(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseGreenStart

	err := um.ValidateUpgrade(context.Background(), VersionChange{}, false)
	if !errors.Is(err, ErrUpgradeInProgress) {
		t.Errorf("expected ErrUpgradeInProgress, got %v", err)
	}
}

func TestValidateUpgradeDowngradeNoForce(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)

	err := um.ValidateUpgrade(context.Background(), VersionChange{IsDowngrade: true}, false)
	if !errors.Is(err, ErrDowngradeRequiresForce) {
		t.Errorf("expected ErrDowngradeRequiresForce, got %v", err)
	}
}

func TestValidateUpgradeDowngradeWithForce(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)

	err := um.ValidateUpgrade(context.Background(), VersionChange{IsDowngrade: true}, true)
	if err != nil {
		t.Fatal(err)
	}
}

func TestValidateUpgradeMajorNoLock(t *testing.T) {
	c := newMockCluster()
	c.lockHeld = false
	h := newMockHealth()
	um := NewUpgradeManager(c, h)

	err := um.ValidateUpgrade(context.Background(), VersionChange{IsMajor: true}, false)
	if !errors.Is(err, ErrMajorRequiresLock) {
		t.Errorf("expected ErrMajorRequiresLock, got %v", err)
	}
}

func TestValidateUpgradeMajorWithLock(t *testing.T) {
	c := newMockCluster()
	c.lockHeld = true
	h := newMockHealth()
	um := NewUpgradeManager(c, h)

	err := um.ValidateUpgrade(context.Background(), VersionChange{IsMajor: true}, false)
	if err != nil {
		t.Fatal(err)
	}
}

func TestValidateUpgradeMajorLockCheckFails(t *testing.T) {
	c := newMockCluster()
	c.lockFn = func() (bool, error) { return false, errMock }
	h := newMockHealth()
	um := NewUpgradeManager(c, h)

	err := um.ValidateUpgrade(context.Background(), VersionChange{IsMajor: true}, false)
	if !errors.Is(err, errMock) {
		t.Errorf("expected errMock, got %v", err)
	}
}

func TestStartGreenServices(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)

	blue := []*HostServices{newTestHostServices([]byte("h1"))}
	green := []*HostServices{newTestHostServices([]byte("h1g"))}

	err := um.StartGreenServices(context.Background(), blue, green)
	if err != nil {
		t.Fatal(err)
	}
	if um.Phase() != PhaseGreenStart {
		t.Error("expected PhaseGreenStart")
	}
	if len(um.State().BlueHosts) != 1 {
		t.Error("expected 1 blue host")
	}
	if len(um.State().GreenHosts) != 1 {
		t.Error("expected 1 green host")
	}
}

func TestStartGreenServicesAlreadyInProgress(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseGreenStart

	err := um.StartGreenServices(context.Background(), nil, nil)
	if !errors.Is(err, ErrUpgradeInProgress) {
		t.Errorf("expected ErrUpgradeInProgress, got %v", err)
	}
}

func TestFormGreenCluster(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseGreenStart
	um.state.GreenHosts["h1g"] = newTestHostServices([]byte("h1g"))

	err := um.FormGreenCluster(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if um.Phase() != PhaseGreenCluster {
		t.Error("expected PhaseGreenCluster")
	}
}

func TestFormGreenClusterWrongPhase(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)

	err := um.FormGreenCluster(context.Background())
	if !errors.Is(err, ErrUpgradeInProgress) {
		t.Errorf("expected ErrUpgradeInProgress, got %v", err)
	}
}

func TestFormGreenClusterHealthFails(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	h.checkFn = func([]byte) error { return errMock }
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseGreenStart
	um.state.GreenHosts["h1g"] = newTestHostServices([]byte("h1g"))

	err := um.FormGreenCluster(context.Background())
	if !errors.Is(err, ErrGreenClusterFailed) {
		t.Errorf("expected ErrGreenClusterFailed, got %v", err)
	}
}

func TestCopyState(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseGreenCluster
	um.state.BlueHosts["h1"] = newTestHostServices([]byte("h1"))
	um.state.GreenHosts["h1"] = newTestHostServices([]byte("h1g"))

	err := um.CopyState(context.Background(), []byte("h1"))
	if err != nil {
		t.Fatal(err)
	}
	if um.Phase() != PhaseStateCopy {
		t.Error("expected PhaseStateCopy")
	}
}

func TestCopyStateWrongPhase(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)

	err := um.CopyState(context.Background(), []byte("h1"))
	if !errors.Is(err, ErrUpgradeInProgress) {
		t.Errorf("expected ErrUpgradeInProgress, got %v", err)
	}
}

func TestCopyStateBlueNotFound(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseGreenCluster

	err := um.CopyState(context.Background(), []byte("missing"))
	if !errors.Is(err, ErrHostNotFound) {
		t.Errorf("expected ErrHostNotFound, got %v", err)
	}
}

func TestCopyStateGreenNotFound(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseGreenCluster
	um.state.BlueHosts["h1"] = newTestHostServices([]byte("h1"))

	err := um.CopyState(context.Background(), []byte("h1"))
	if !errors.Is(err, ErrHostNotFound) {
		t.Errorf("expected ErrHostNotFound, got %v", err)
	}
}

func TestCopyStateCfgFails(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseGreenCluster

	blueSvc := newTestHostServices([]byte("h1"))
	blueSvc.Cfg.(*mockCfg).copyStateToFn = func([]byte) error { return errMock }
	um.state.BlueHosts["h1"] = blueSvc
	um.state.GreenHosts["h1"] = newTestHostServices([]byte("h1g"))

	err := um.CopyState(context.Background(), []byte("h1"))
	if !errors.Is(err, ErrStateCopyFailed) {
		t.Errorf("expected ErrStateCopyFailed, got %v", err)
	}
}

func TestCopyStateHubTransferFails(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseGreenCluster

	blueSvc := newTestHostServices([]byte("h1"))
	blueSvc.Hub.(*mockHub).transferFn = func([]byte) error { return errMock }
	um.state.BlueHosts["h1"] = blueSvc
	um.state.GreenHosts["h1"] = newTestHostServices([]byte("h1g"))

	err := um.CopyState(context.Background(), []byte("h1"))
	if !errors.Is(err, ErrStateCopyFailed) {
		t.Errorf("expected ErrStateCopyFailed, got %v", err)
	}
}

func TestReplicateGreen(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseStateCopy
	um.state.GreenHosts["h1g"] = newTestHostServices([]byte("h1g"))

	err := um.ReplicateGreen(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if um.Phase() != PhaseReplication {
		t.Error("expected PhaseReplication")
	}
}

func TestReplicateGreenWrongPhase(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)

	err := um.ReplicateGreen(context.Background())
	if !errors.Is(err, ErrUpgradeInProgress) {
		t.Errorf("expected ErrUpgradeInProgress, got %v", err)
	}
}

func TestReplicateGreenHealthFails(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	h.checkFn = func([]byte) error { return errMock }
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseStateCopy
	um.state.GreenHosts["h1g"] = newTestHostServices([]byte("h1g"))

	err := um.ReplicateGreen(context.Background())
	if !errors.Is(err, ErrReplicationFailed) {
		t.Errorf("expected ErrReplicationFailed, got %v", err)
	}
}

func TestStartParallel(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseReplication
	um.state.BlueHosts["h1"] = newTestHostServices([]byte("h1"))
	um.state.GreenHosts["h1"] = newTestHostServices([]byte("h1g"))

	err := um.StartParallel(context.Background(), []byte("h1"))
	if err != nil {
		t.Fatal(err)
	}
	if um.Phase() != PhaseParallel {
		t.Error("expected PhaseParallel")
	}
}

func TestStartParallelWrongPhase(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)

	err := um.StartParallel(context.Background(), []byte("h1"))
	if !errors.Is(err, ErrUpgradeInProgress) {
		t.Errorf("expected ErrUpgradeInProgress, got %v", err)
	}
}

func TestStartParallelBlueNotFound(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseReplication

	err := um.StartParallel(context.Background(), []byte("missing"))
	if !errors.Is(err, ErrHostNotFound) {
		t.Errorf("expected ErrHostNotFound, got %v", err)
	}
}

func TestStartParallelGreenNotFound(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseReplication
	um.state.BlueHosts["h1"] = newTestHostServices([]byte("h1"))

	err := um.StartParallel(context.Background(), []byte("h1"))
	if !errors.Is(err, ErrHostNotFound) {
		t.Errorf("expected ErrHostNotFound, got %v", err)
	}
}

func TestStartParallelSendChangesFails(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseReplication

	blueSvc := newTestHostServices([]byte("h1"))
	blueSvc.Cfg.(*mockCfg).sendChangesFn = func([]byte) error { return errMock }
	um.state.BlueHosts["h1"] = blueSvc
	um.state.GreenHosts["h1"] = newTestHostServices([]byte("h1g"))

	err := um.StartParallel(context.Background(), []byte("h1"))
	if !errors.Is(err, errMock) {
		t.Errorf("expected errMock, got %v", err)
	}
}

func TestSetVersion(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)

	vc := VersionChange{
		From:        []byte("1.0.0"),
		To:          []byte("2.0.0"),
		IsMajor:     true,
		IsDowngrade: false,
	}
	um.SetVersion(vc, true)

	state := um.State()
	if string(state.Version.From) != "1.0.0" {
		t.Error("from not set")
	}
	if !state.Force {
		t.Error("force not set")
	}
}

func TestReset(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseParallel
	um.state.BlueHosts["h1"] = newTestHostServices([]byte("h1"))

	um.Reset()
	if um.Phase() != PhaseNone {
		t.Error("expected PhaseNone after reset")
	}
	if len(um.State().BlueHosts) != 0 {
		t.Error("expected empty blue hosts after reset")
	}
}

func TestValidateUpgradeNormal(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)

	err := um.ValidateUpgrade(context.Background(), VersionChange{}, false)
	if err != nil {
		t.Fatal(err)
	}
}
