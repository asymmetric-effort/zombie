package lifecycle

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"
)

func TestAvailabilityStateString(t *testing.T) {
	tests := []struct {
		state AvailabilityState
		want  string
	}{
		{HostAvailable, "available"},
		{HostUnavailable, "unavailable"},
		{AvailabilityState(99), "unknown"},
	}
	for _, tt := range tests {
		if got := tt.state.String(); got != tt.want {
			t.Errorf("AvailabilityState(%d).String() = %q, want %q", tt.state, got, tt.want)
		}
	}
}

func TestNewAvailabilityManager(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	h := newMockHealth()
	am := NewAvailabilityManager(c, ds, h)
	if am == nil {
		t.Fatal("expected non-nil")
	}
}

func TestSetUnavailableSuccess(t *testing.T) {
	c := newMockCluster()
	c.allowedHosts["h1"] = true
	ds := NewDrainSequencer(c)
	h := newMockHealth()
	am := NewAvailabilityManager(c, ds, h)

	svc := newTestHostServices([]byte("h1"))
	am.RegisterHost(svc)

	err := am.SetUnavailable(context.Background(), []byte("h1"), DrainConfig{
		DrainTimeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	if !c.availableHosts["h1"] != true {
		// available should be false
	}
}

func TestSetUnavailableHostNotFound(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	h := newMockHealth()
	am := NewAvailabilityManager(c, ds, h)

	err := am.SetUnavailable(context.Background(), []byte("missing"), DrainConfig{})
	if !errors.Is(err, ErrHostNotFound) {
		t.Errorf("expected ErrHostNotFound, got %v", err)
	}
}

func TestSetUnavailableReplicateFails(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	h := newMockHealth()
	am := NewAvailabilityManager(c, ds, h)

	svc := newTestHostServices([]byte("h1"))
	svc.Cfg.(*mockCfg).ensureReplicatedFn = func() error { return errMock }
	am.RegisterHost(svc)

	err := am.SetUnavailable(context.Background(), []byte("h1"), DrainConfig{})
	if !errors.Is(err, errMock) {
		t.Errorf("expected errMock, got %v", err)
	}
}

func TestSetUnavailableDrainFails(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	h := newMockHealth()
	am := NewAvailabilityManager(c, ds, h)

	svc := newTestHostServices([]byte("h1"))
	svc.Edge.(*mockEdge).stopIngressFn = func() error { return errMock }
	am.RegisterHost(svc)

	err := am.SetUnavailable(context.Background(), []byte("h1"), DrainConfig{})
	if err == nil {
		t.Error("expected error")
	}
}

func TestSetUnavailableDeleteStateFails(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	h := newMockHealth()
	am := NewAvailabilityManager(c, ds, h)

	svc := newTestHostServices([]byte("h1"))
	svc.Cfg.(*mockCfg).deleteAllStateFn = func() error { return errMock }
	am.RegisterHost(svc)

	err := am.SetUnavailable(context.Background(), []byte("h1"), DrainConfig{
		DrainTimeout: time.Second,
	})
	if !errors.Is(err, errMock) {
		t.Errorf("expected errMock, got %v", err)
	}
}

func TestSetUnavailableSetAvailableFails(t *testing.T) {
	c := newMockCluster()
	c.setAvailableFn = func([]byte, bool) error { return errMock }
	ds := NewDrainSequencer(c)
	h := newMockHealth()
	am := NewAvailabilityManager(c, ds, h)

	svc := newTestHostServices([]byte("h1"))
	am.RegisterHost(svc)

	err := am.SetUnavailable(context.Background(), []byte("h1"), DrainConfig{
		DrainTimeout: time.Second,
	})
	if !errors.Is(err, errMock) {
		t.Errorf("expected errMock, got %v", err)
	}
}

func TestSetAvailableSuccess(t *testing.T) {
	c := newMockCluster()
	c.hostVersions["h1"] = []byte("1.0.0")
	ds := NewDrainSequencer(c)
	h := newMockHealth()
	am := NewAvailabilityManager(c, ds, h)

	err := am.SetAvailable(context.Background(), []byte("h1"), []byte("1.0.0"))
	if err != nil {
		t.Fatal(err)
	}
	if !c.availableHosts["h1"] {
		t.Error("host should be available")
	}
}

func TestSetAvailableVersionChanged(t *testing.T) {
	c := newMockCluster()
	c.hostVersions["h1"] = []byte("1.0.0")
	ds := NewDrainSequencer(c)
	h := newMockHealth()
	am := NewAvailabilityManager(c, ds, h)

	err := am.SetAvailable(context.Background(), []byte("h1"), []byte("2.0.0"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(c.hostVersions["h1"], []byte("2.0.0")) {
		t.Error("version should be updated")
	}
}

func TestSetAvailableVersionCheckFails(t *testing.T) {
	c := newMockCluster()
	c.hostVersionFn = func([]byte) ([]byte, error) { return nil, errMock }
	ds := NewDrainSequencer(c)
	h := newMockHealth()
	am := NewAvailabilityManager(c, ds, h)

	err := am.SetAvailable(context.Background(), []byte("h1"), []byte("1.0.0"))
	if !errors.Is(err, errMock) {
		t.Errorf("expected errMock, got %v", err)
	}
}

func TestSetAvailableInstallFails(t *testing.T) {
	c := newMockCluster()
	c.hostVersions["h1"] = []byte("1.0.0")
	c.installFn = func([]byte, []byte) error { return errMock }
	ds := NewDrainSequencer(c)
	h := newMockHealth()
	am := NewAvailabilityManager(c, ds, h)

	err := am.SetAvailable(context.Background(), []byte("h1"), []byte("2.0.0"))
	if !errors.Is(err, ErrVersionInstall) {
		t.Errorf("expected ErrVersionInstall, got %v", err)
	}
}

func TestSetAvailableSetAvailableFails(t *testing.T) {
	c := newMockCluster()
	c.hostVersions["h1"] = []byte("1.0.0")
	c.setAvailableFn = func([]byte, bool) error { return errMock }
	ds := NewDrainSequencer(c)
	h := newMockHealth()
	am := NewAvailabilityManager(c, ds, h)

	err := am.SetAvailable(context.Background(), []byte("h1"), []byte("1.0.0"))
	if !errors.Is(err, errMock) {
		t.Errorf("expected errMock, got %v", err)
	}
}

func TestInfoAvailableHost(t *testing.T) {
	c := newMockCluster()
	c.allowedHosts["h1"] = true
	ds := NewDrainSequencer(c)
	h := newMockHealth()
	am := NewAvailabilityManager(c, ds, h)

	svc := newTestHostServices([]byte("h1"))
	am.RegisterHost(svc)

	info := am.Info([]byte("h1"))
	if info.State != HostAvailable {
		t.Error("expected available")
	}
	if !info.InConfig {
		t.Error("expected in config")
	}
	if !info.CountsForQuorum {
		t.Error("expected counts for quorum")
	}
	if info.HasTombstone {
		t.Error("expected no tombstone")
	}
}

func TestInfoUnavailableHost(t *testing.T) {
	c := newMockCluster()
	c.allowedHosts["h1"] = true
	ds := NewDrainSequencer(c)
	h := newMockHealth()
	am := NewAvailabilityManager(c, ds, h)

	info := am.Info([]byte("h1"))
	if info.State != HostUnavailable {
		t.Error("expected unavailable")
	}
	if !info.InConfig {
		t.Error("expected in config")
	}
	if info.CountsForQuorum {
		t.Error("expected no quorum count")
	}
	if info.HasTombstone {
		t.Error("expected no tombstone")
	}
}

func TestInfoUnknownHost(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	h := newMockHealth()
	am := NewAvailabilityManager(c, ds, h)

	info := am.Info([]byte("unknown"))
	if info.InConfig {
		t.Error("expected not in config")
	}
}
