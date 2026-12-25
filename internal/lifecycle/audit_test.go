package lifecycle

import (
	"testing"
)

func TestNewAuditor(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	ds := NewDrainSequencer(c)
	am := NewAvailabilityManager(c, ds, h)
	um := NewUpgradeManager(c, h)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)
	fh := NewFailureHandler(um, ds)

	a := NewAuditor(ds, am, um, cm, fh, sm)
	if a == nil {
		t.Fatal("expected non-nil")
	}
}

func TestRunAuditAllPass(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	ds := NewDrainSequencer(c)
	am := NewAvailabilityManager(c, ds, h)
	um := NewUpgradeManager(c, h)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)
	fh := NewFailureHandler(um, ds)

	a := NewAuditor(ds, am, um, cm, fh, sm)
	report := a.RunAudit()

	if !report.AllPassed {
		t.Error("expected all passed")
	}
	if len(report.Results) != 15 {
		t.Errorf("expected 15 results, got %d", len(report.Results))
	}
	if report.PassedCount() != 15 {
		t.Errorf("expected 15 passed, got %d", report.PassedCount())
	}
	if len(report.FailedCriteria()) != 0 {
		t.Error("expected no failures")
	}
}

func TestRunAuditNilDrainer(t *testing.T) {
	a := NewAuditor(nil, nil, nil, nil, nil, nil)
	report := a.RunAudit()

	if report.AllPassed {
		t.Error("expected failures with nil components")
	}
	if report.PassedCount() != 0 {
		t.Errorf("expected 0 passed, got %d", report.PassedCount())
	}
	if len(report.FailedCriteria()) != 15 {
		t.Errorf("expected 15 failures, got %d", len(report.FailedCriteria()))
	}
}

func TestRunAuditPartialNil(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	ds := NewDrainSequencer(c)

	// Only drainer configured, rest nil
	a := NewAuditor(ds, nil, nil, nil, nil, nil)
	report := a.RunAudit()

	// AC 1-4 should pass (drainer configured), rest fail
	if report.AllPassed {
		t.Error("expected some failures")
	}
	if report.PassedCount() != 4 {
		t.Errorf("expected 4 passed, got %d", report.PassedCount())
	}

	// With availability manager too
	am := NewAvailabilityManager(c, ds, h)
	a2 := NewAuditor(ds, am, nil, nil, nil, nil)
	report2 := a2.RunAudit()
	if report2.PassedCount() != 6 {
		t.Errorf("expected 6 passed, got %d", report2.PassedCount())
	}
}

func TestRunAuditWithUpgrade(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	ds := NewDrainSequencer(c)
	am := NewAvailabilityManager(c, ds, h)
	um := NewUpgradeManager(c, h)

	a := NewAuditor(ds, am, um, nil, nil, nil)
	report := a.RunAudit()
	// AC 1-9, 14, 15 pass (drainer + availability + upgrade)
	if report.PassedCount() != 11 {
		t.Errorf("expected 11 passed, got %d", report.PassedCount())
	}
}

func TestRunAuditWithSchedule(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	ds := NewDrainSequencer(c)
	am := NewAvailabilityManager(c, ds, h)
	um := NewUpgradeManager(c, h)
	sm := NewScheduleManager()

	a := NewAuditor(ds, am, um, nil, nil, sm)
	report := a.RunAudit()
	// AC 10 also passes
	if report.PassedCount() != 12 {
		t.Errorf("expected 12 passed, got %d", report.PassedCount())
	}
}

func TestRunAuditWithCutover(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	ds := NewDrainSequencer(c)
	am := NewAvailabilityManager(c, ds, h)
	um := NewUpgradeManager(c, h)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)

	a := NewAuditor(ds, am, um, cm, nil, sm)
	report := a.RunAudit()
	// AC 11, 12 also pass
	if report.PassedCount() != 14 {
		t.Errorf("expected 14 passed, got %d", report.PassedCount())
	}
}

func TestAuditResultAC(t *testing.T) {
	c := newMockCluster()
	h := newMockHealth()
	ds := NewDrainSequencer(c)
	am := NewAvailabilityManager(c, ds, h)
	um := NewUpgradeManager(c, h)
	sm := NewScheduleManager()
	cm := NewCutoverManager(um, ds, h, sm)
	fh := NewFailureHandler(um, ds)

	a := NewAuditor(ds, am, um, cm, fh, sm)
	report := a.RunAudit()

	for i, r := range report.Results {
		if r.AC != i+1 {
			t.Errorf("result %d: AC=%d, want %d", i, r.AC, i+1)
		}
		if len(r.Description) == 0 {
			t.Errorf("result %d: empty description", i)
		}
		if len(r.Evidence) == 0 {
			t.Errorf("result %d: empty evidence", i)
		}
		if r.CheckedAt.IsZero() {
			t.Errorf("result %d: zero CheckedAt", i)
		}
	}
}

func TestACDescriptions(t *testing.T) {
	descs := acDescriptions()
	for i, d := range descs {
		if len(d) == 0 {
			t.Errorf("description %d is empty", i+1)
		}
	}
}

func TestFailedCriteriaEmpty(t *testing.T) {
	report := &AuditReport{
		Results: []AuditResult{
			{AC: 1, Passed: true},
		},
		AllPassed: true,
	}
	if len(report.FailedCriteria()) != 0 {
		t.Error("expected no failures")
	}
}

func TestPassedCountMixed(t *testing.T) {
	report := &AuditReport{
		Results: []AuditResult{
			{AC: 1, Passed: true},
			{AC: 2, Passed: false},
			{AC: 3, Passed: true},
		},
	}
	if report.PassedCount() != 2 {
		t.Errorf("expected 2 passed, got %d", report.PassedCount())
	}
	failed := report.FailedCriteria()
	if len(failed) != 1 {
		t.Fatalf("expected 1 failed, got %d", len(failed))
	}
	if failed[0].AC != 2 {
		t.Errorf("expected AC 2, got %d", failed[0].AC)
	}
}
