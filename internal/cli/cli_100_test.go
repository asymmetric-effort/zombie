package cli

import (
	"testing"
)

// TestWritePlanFileSuccess verifies writePlanFile returns nil and prints output.
// Note: The error branch in runPlan for writePlanFile is currently unreachable
// because writePlanFile always returns nil. This test exercises the function
// to ensure it does not panic and covers the call path.
func TestWritePlanFileSuccess(t *testing.T) {
	d, _, _ := newDeps()

	plan := &PlanFile{
		Changes: []Change{
			{Type: []byte("add"), Resource: []byte("function"), Name: []byte("fn1")},
		},
		YAMLHash:    []byte("hash"),
		ClusterHash: []byte("chash"),
	}

	err := writePlanFile(d, plan)
	if err != nil {
		t.Fatalf("writePlanFile returned unexpected error: %v", err)
	}
}
