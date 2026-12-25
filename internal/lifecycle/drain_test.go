package lifecycle

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestNewDrainSequencer(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	if ds == nil {
		t.Fatal("expected non-nil")
	}
	if ds.cluster != c {
		t.Error("cluster not set")
	}
}

func TestRemoveHostRequiresForce(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	svc := newTestHostServices([]byte("h1"))

	_, err := ds.RemoveHost(context.Background(), svc, DrainConfig{Force: false})
	if !errors.Is(err, ErrForceRequired) {
		t.Errorf("expected ErrForceRequired, got %v", err)
	}
}

func TestRemoveHostSuccess(t *testing.T) {
	c := newMockCluster()
	c.allowedHosts["h1"] = true
	ds := NewDrainSequencer(c)
	svc := newTestHostServices([]byte("h1"))

	result, err := ds.RemoveHost(context.Background(), svc, DrainConfig{
		Force:        true,
		DrainTimeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Completed {
		t.Error("expected completed")
	}
	if len(result.Events) != 8 {
		t.Errorf("expected 8 events, got %d", len(result.Events))
	}
	if c.allowedHosts["h1"] {
		t.Error("host should have been removed")
	}
	if !c.removedHosts["h1"] {
		t.Error("host not in removed set")
	}
}

func TestDrainFullSequence(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	svc := newTestHostServices([]byte("h1"))

	result, err := ds.Drain(context.Background(), svc, DrainConfig{
		Force:        true,
		DrainTimeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Completed {
		t.Error("expected completed")
	}
	if len(result.Events) != 8 {
		t.Errorf("expected 8 events, got %d", len(result.Events))
	}

	// Verify order
	expectedSteps := []int{1, 2, 3, 4, 5, 6, 7, 8}
	for i, e := range result.Events {
		if e.Step != expectedSteps[i] {
			t.Errorf("event %d: step %d, want %d", i, e.Step, expectedSteps[i])
		}
		if e.Err != nil {
			t.Errorf("event %d: unexpected error: %v", i, e.Err)
		}
	}

	// Verify services are in correct states
	if svc.Edge.State() != ServiceStopped {
		t.Error("edge should be stopped")
	}
	if svc.Cron.State() != ServiceStopped {
		t.Error("cron should be stopped")
	}
	if svc.Zombied.State() != ServiceStopped {
		t.Error("zombied should be stopped")
	}
	if svc.Hub.State() != ServiceStopped {
		t.Error("hub should be stopped")
	}
	if svc.Cfg.State() != ServiceStopped {
		t.Error("cfg should be stopped")
	}
	if svc.Logs.State() != ServiceStopped {
		t.Error("logs should be stopped")
	}
	if svc.Stats.State() != ServiceStopped {
		t.Error("stats should be stopped")
	}
}

func TestDrainStep1Failure(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	svc := newTestHostServices([]byte("h1"))
	svc.Edge.(*mockEdge).stopIngressFn = func() error { return errMock }

	result, err := ds.Drain(context.Background(), svc, DrainConfig{
		Force:        true,
		DrainTimeout: time.Second,
	})
	if !errors.Is(err, ErrDrainStep) {
		t.Errorf("expected ErrDrainStep, got %v", err)
	}
	if result.Completed {
		t.Error("should not be completed")
	}
	if len(result.Events) != 1 {
		t.Errorf("expected 1 event, got %d", len(result.Events))
	}
	if result.Events[0].Err == nil {
		t.Error("event should have error")
	}
}

func TestDrainStep2Failure(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	svc := newTestHostServices([]byte("h1"))
	svc.Cron.(*mockCron).stopClaimsFn = func() error { return errMock }

	result, err := ds.Drain(context.Background(), svc, DrainConfig{
		Force:        true,
		DrainTimeout: time.Second,
	})
	if !errors.Is(err, ErrDrainStep) {
		t.Errorf("expected ErrDrainStep, got %v", err)
	}
	if len(result.Events) != 2 {
		t.Errorf("expected 2 events, got %d", len(result.Events))
	}
}

func TestDrainStep3Failure(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	svc := newTestHostServices([]byte("h1"))
	svc.Zombied.(*mockZombied).waitDrainFn = func(d time.Duration) error { return errMock }

	result, err := ds.Drain(context.Background(), svc, DrainConfig{
		Force:        true,
		DrainTimeout: time.Second,
	})
	if !errors.Is(err, ErrDrainStep) {
		t.Errorf("expected ErrDrainStep, got %v", err)
	}
	if len(result.Events) != 3 {
		t.Errorf("expected 3 events, got %d", len(result.Events))
	}
}

func TestDrainStep4RuntimeFailure(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	svc := newTestHostServices([]byte("h1"))
	svc.Zombied.(*mockZombied).shutdownRtFn = func() error { return errMock }

	_, err := ds.Drain(context.Background(), svc, DrainConfig{
		Force:        true,
		DrainTimeout: time.Second,
	})
	if !errors.Is(err, ErrDrainStep) {
		t.Errorf("expected ErrDrainStep, got %v", err)
	}
}

func TestDrainStep4CronShutdownFailure(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	svc := newTestHostServices([]byte("h1"))
	svc.Cron.(*mockCron).shutdownFn = func() error { return errMock }

	_, err := ds.Drain(context.Background(), svc, DrainConfig{
		Force:        true,
		DrainTimeout: time.Second,
	})
	if !errors.Is(err, ErrDrainStep) {
		t.Errorf("expected ErrDrainStep, got %v", err)
	}
}

func TestDrainStep5Failure(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	svc := newTestHostServices([]byte("h1"))
	svc.Hub.(*mockHub).shutdownFn = func() error { return errMock }

	_, err := ds.Drain(context.Background(), svc, DrainConfig{
		Force:        true,
		DrainTimeout: time.Second,
	})
	if !errors.Is(err, ErrDrainStep) {
		t.Errorf("expected ErrDrainStep, got %v", err)
	}
}

func TestDrainStep6Failure(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	svc := newTestHostServices([]byte("h1"))
	svc.Edge.(*mockEdge).shutdownFn = func() error { return errMock }

	_, err := ds.Drain(context.Background(), svc, DrainConfig{
		Force:        true,
		DrainTimeout: time.Second,
	})
	if !errors.Is(err, ErrDrainStep) {
		t.Errorf("expected ErrDrainStep, got %v", err)
	}
}

func TestDrainStep7Failure(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	svc := newTestHostServices([]byte("h1"))
	svc.Cfg.(*mockCfg).shutdownFn = func() error { return errMock }

	_, err := ds.Drain(context.Background(), svc, DrainConfig{
		Force:        true,
		DrainTimeout: time.Second,
	})
	if !errors.Is(err, ErrDrainStep) {
		t.Errorf("expected ErrDrainStep, got %v", err)
	}
}

func TestDrainStep8LogsFailure(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	svc := newTestHostServices([]byte("h1"))
	svc.Logs.(*mockLogs).flushFn = func() error { return errMock }

	_, err := ds.Drain(context.Background(), svc, DrainConfig{
		Force:        true,
		DrainTimeout: time.Second,
	})
	if !errors.Is(err, ErrDrainStep) {
		t.Errorf("expected ErrDrainStep, got %v", err)
	}
}

func TestDrainStep8StatsFailure(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	svc := newTestHostServices([]byte("h1"))
	svc.Stats.(*mockStats).flushFn = func() error { return errMock }

	_, err := ds.Drain(context.Background(), svc, DrainConfig{
		Force:        true,
		DrainTimeout: time.Second,
	})
	if !errors.Is(err, ErrDrainStep) {
		t.Errorf("expected ErrDrainStep, got %v", err)
	}
}

func TestRemoveHostDeleteStateFails(t *testing.T) {
	c := newMockCluster()
	ds := NewDrainSequencer(c)
	svc := newTestHostServices([]byte("h1"))
	svc.Cfg.(*mockCfg).deleteAllStateFn = func() error { return errMock }

	_, err := ds.RemoveHost(context.Background(), svc, DrainConfig{
		Force:        true,
		DrainTimeout: time.Second,
	})
	if !errors.Is(err, errMock) {
		t.Errorf("expected errMock, got %v", err)
	}
}

func TestRemoveHostClusterRemoveFails(t *testing.T) {
	c := newMockCluster()
	c.removeFn = func([]byte) error { return errMock }
	ds := NewDrainSequencer(c)
	svc := newTestHostServices([]byte("h1"))

	_, err := ds.RemoveHost(context.Background(), svc, DrainConfig{
		Force:        true,
		DrainTimeout: time.Second,
	})
	if !errors.Is(err, errMock) {
		t.Errorf("expected errMock, got %v", err)
	}
}

func TestCheckHostAllowed(t *testing.T) {
	c := newMockCluster()
	c.allowedHosts["h1"] = true
	ds := NewDrainSequencer(c)

	if err := ds.CheckHostAllowed([]byte("h1")); err != nil {
		t.Errorf("expected nil, got %v", err)
	}

	if err := ds.CheckHostAllowed([]byte("removed")); !errors.Is(err, ErrHostRejected) {
		t.Errorf("expected ErrHostRejected, got %v", err)
	}
}
