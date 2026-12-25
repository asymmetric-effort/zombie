package lifecycle

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestFailureActionString(t *testing.T) {
	tests := []struct {
		action FailureAction
		want   string
	}{
		{FailureStopGreen, "stop-green"},
		{FailureStopAndReport, "stop-and-report"},
		{FailureAction(99), "unknown"},
	}
	for _, tt := range tests {
		if got := tt.action.String(); got != tt.want {
			t.Errorf("FailureAction(%d).String() = %q, want %q", tt.action, got, tt.want)
		}
	}
}

func TestNewFailureHandler(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	ds := NewDrainSequencer(c)
	fh := NewFailureHandler(um, ds)
	if fh == nil {
		t.Fatal("expected non-nil")
	}
}

func TestHandleFailureBeforeCutover(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseParallel
	um.state.GreenHosts["h1g"] = newTestHostServices([]byte("h1g"))

	ds := NewDrainSequencer(c)
	fh := NewFailureHandler(um, ds)

	report := fh.HandleFailure(context.Background(), errMock, DrainConfig{
		DrainTimeout: time.Second,
	})
	if report.Action != FailureStopGreen {
		t.Error("expected stop-green")
	}
	if !report.BlueSafe {
		t.Error("blue should be safe")
	}
	if !report.GreenStopped {
		t.Error("green should be stopped")
	}
	if um.Phase() != PhaseNone {
		t.Error("upgrade should be reset")
	}
}

func TestHandleFailureAfterCutover(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseCutover
	um.state.CutoverDone = [][]byte{[]byte("h1")}
	um.state.CutoverHost = []byte("h2")

	ds := NewDrainSequencer(c)
	fh := NewFailureHandler(um, ds)

	report := fh.HandleFailure(context.Background(), errMock, DrainConfig{})
	if report.Action != FailureStopAndReport {
		t.Error("expected stop-and-report")
	}
	if report.BlueSafe {
		t.Error("blue should not be safe")
	}
	if report.GreenStopped {
		t.Error("green should not be stopped")
	}
	if !errors.Is(report.Err, ErrPostCutoverFailure) {
		t.Error("expected ErrPostCutoverFailure")
	}
}

func TestHandleFailureGreenStopFails(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	um.state.Phase = PhaseParallel

	greenSvc := newTestHostServices([]byte("h1g"))
	greenSvc.Edge.(*mockEdge).stopIngressFn = func() error { return errMock }
	um.state.GreenHosts["h1g"] = greenSvc

	ds := NewDrainSequencer(c)
	fh := NewFailureHandler(um, ds)

	report := fh.HandleFailure(context.Background(), errors.New("original"), DrainConfig{
		DrainTimeout: time.Second,
	})
	if !errors.Is(report.Err, ErrGreenStopFailed) {
		t.Error("expected ErrGreenStopFailed")
	}
	if report.GreenStopped {
		t.Error("green should not be stopped")
	}
}

func TestCanFallbackToBlue(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	ds := NewDrainSequencer(c)
	fh := NewFailureHandler(um, ds)

	if !fh.CanFallbackToBlue() {
		t.Error("expected true before cutover")
	}

	um.state.CutoverDone = [][]byte{[]byte("h1")}
	if fh.CanFallbackToBlue() {
		t.Error("expected false after cutover")
	}
}

func TestValidateDowngrade(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	ds := NewDrainSequencer(c)
	fh := NewFailureHandler(um, ds)

	if err := fh.ValidateDowngrade(false); !errors.Is(err, ErrDowngradeRequiresForce) {
		t.Errorf("expected ErrDowngradeRequiresForce, got %v", err)
	}
	if err := fh.ValidateDowngrade(true); err != nil {
		t.Fatal(err)
	}
}

func TestValidateMajorUpgrade(t *testing.T) {
	c := newMockCluster()
	c.lockHeld = false
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	ds := NewDrainSequencer(c)
	fh := NewFailureHandler(um, ds)

	if err := fh.ValidateMajorUpgrade(context.Background()); !errors.Is(err, ErrMajorRequiresLock) {
		t.Errorf("expected ErrMajorRequiresLock, got %v", err)
	}

	c.lockHeld = true
	if err := fh.ValidateMajorUpgrade(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestValidateMajorUpgradeLockCheckFails(t *testing.T) {
	c := newMockCluster()
	c.lockFn = func() (bool, error) { return false, errMock }
	h := newMockHealth()
	um := NewUpgradeManager(c, h)
	ds := NewDrainSequencer(c)
	fh := NewFailureHandler(um, ds)

	if err := fh.ValidateMajorUpgrade(context.Background()); !errors.Is(err, errMock) {
		t.Errorf("expected errMock, got %v", err)
	}
}
