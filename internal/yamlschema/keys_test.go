package yamlschema

import (
	"strings"
	"testing"
)

// TestValidateKeysValid verifies that a complete config passes.
func TestValidateKeysValid(t *testing.T) {
	input := "version: 1\nplatform:\n  zombie_version: 1.0.0\n  hosts:\n    - ip: 192.0.2.11\n      ssh_user: zombie\nfunctions:\n  - name: createOrder\n    source: ./functions/create-order\n    entry_point: CreateOrder\n    resources:\n      memory: 128MiB\n      cpu: 0.5\n      max_replicas: 50\n    ingress:\n      external:\n        - protocol: https\n          bind: orders.example.com\n    egress:\n      endpoints:\n        - sendReceipt\n"
	root, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	failures := ValidateKeys(root)
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d: %v", len(failures), failureMessages(failures))
	}
}

// TestValidateKeysMissingVersion verifies missing version is reported.
func TestValidateKeysMissingVersion(t *testing.T) {
	root := &Node{}
	failures := ValidateKeys(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "version") {
			found = true
		}
	}
	if !found {
		t.Error("expected failure for missing version")
	}
}

// TestValidateKeysMissingPlatform verifies missing platform.
func TestValidateKeysMissingPlatform(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("version"), Node: &Node{Value: []byte("1")}},
	}}
	failures := ValidateKeys(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "platform") {
			found = true
		}
	}
	if !found {
		t.Error("expected failure for missing platform")
	}
}

// TestValidateKeysMissingFunctions verifies missing functions.
func TestValidateKeysMissingFunctions(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("version"), Node: &Node{Value: []byte("1")}},
		{Key: []byte("platform"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("zombie_version"), Node: &Node{Value: []byte("1.0.0")}},
			{Key: []byte("hosts"), Node: &Node{Items: []*Node{
				{Children: []*NamedNode{{Key: []byte("ip"), Node: &Node{Value: []byte("1.2.3.4")}}}},
			}}},
		}}},
	}}
	failures := ValidateKeys(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "functions") {
			found = true
		}
	}
	if !found {
		t.Error("expected failure for missing functions")
	}
}

// TestValidateKeysMissingZombieVersion verifies missing zombie_version.
func TestValidateKeysMissingZombieVersion(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("version"), Node: &Node{Value: []byte("1")}},
		{Key: []byte("platform"), Node: &Node{}},
		{Key: []byte("functions"), Node: &Node{Items: []*Node{}}},
	}}
	failures := ValidateKeys(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "zombie_version") {
			found = true
		}
	}
	if !found {
		t.Error("expected failure for missing zombie_version")
	}
}

// TestValidateKeysMissingHosts verifies missing hosts.
func TestValidateKeysMissingHosts(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("version"), Node: &Node{Value: []byte("1")}},
		{Key: []byte("platform"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("zombie_version"), Node: &Node{Value: []byte("1.0.0")}},
		}}},
		{Key: []byte("functions"), Node: &Node{Items: []*Node{}}},
	}}
	failures := ValidateKeys(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "hosts") {
			found = true
		}
	}
	if !found {
		t.Error("expected failure for missing hosts")
	}
}

// TestValidateKeysMissingFunctionFields verifies missing function fields.
func TestValidateKeysMissingFunctionFields(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("name"), Node: &Node{Value: []byte("test")}},
	}}
	failures := validateFunctionKeys(fn, 0)
	required := []string{"source", "entry_point", "resources", "ingress", "egress"}
	for _, r := range required {
		found := false
		for _, f := range failures {
			if strings.Contains(f.Message, r) {
				found = true
			}
		}
		if !found {
			t.Errorf("expected failure for missing %s", r)
		}
	}
}

// TestValidateKeysMissingResourceSubkeys verifies missing resource sub-keys.
func TestValidateKeysMissingResourceSubkeys(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("name"), Node: &Node{Value: []byte("test")}},
		{Key: []byte("source"), Node: &Node{Value: []byte("./src")}},
		{Key: []byte("entry_point"), Node: &Node{Value: []byte("Run")}},
		{Key: []byte("resources"), Node: &Node{}},
		{Key: []byte("ingress"), Node: &Node{Value: []byte("disabled")}},
		{Key: []byte("egress"), Node: &Node{Value: []byte("disabled")}},
	}}
	failures := validateFunctionKeys(fn, 0)
	for _, sub := range []string{"memory", "cpu", "max_replicas"} {
		found := false
		for _, f := range failures {
			if strings.Contains(f.Message, sub) {
				found = true
			}
		}
		if !found {
			t.Errorf("expected failure for missing resources.%s", sub)
		}
	}
}

// TestApplyDefaultTombstoneTTL verifies tombstone_ttl default.
func TestApplyDefaultTombstoneTTL(t *testing.T) {
	platform := &Node{Children: []*NamedNode{
		{Key: []byte("zombie_version"), Node: &Node{Value: []byte("1.0.0")}},
		{Key: []byte("hosts"), Node: &Node{Items: []*Node{
			{Children: []*NamedNode{{Key: []byte("ip"), Node: &Node{Value: []byte("1.2.3.4")}}}},
		}}},
	}}
	_ = validatePlatformKeys(platform)
	if platform.GetValue("tombstone_ttl") != "48h" {
		t.Errorf("tombstone_ttl = %q", platform.GetValue("tombstone_ttl"))
	}
}

// TestApplyDefaultRetriesCount verifies retries.count default.
func TestApplyDefaultRetriesCount(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("name"), Node: &Node{Value: []byte("test")}},
		{Key: []byte("source"), Node: &Node{Value: []byte("./src")}},
		{Key: []byte("entry_point"), Node: &Node{Value: []byte("Run")}},
		{Key: []byte("resources"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("memory"), Node: &Node{Value: []byte("128MiB")}},
			{Key: []byte("cpu"), Node: &Node{Value: []byte("0.5")}},
			{Key: []byte("max_replicas"), Node: &Node{Value: []byte("50")}},
		}}},
		{Key: []byte("ingress"), Node: &Node{Value: []byte("disabled")}},
		{Key: []byte("egress"), Node: &Node{Value: []byte("disabled")}},
		{Key: []byte("retries"), Node: &Node{}},
	}}
	_ = validateFunctionKeys(fn, 0)
	if fn.Get("retries").GetValue("count") != "1" {
		t.Errorf("retries.count = %q", fn.Get("retries").GetValue("count"))
	}
}

// TestApplyDefaultScheduleRetriesEnabled verifies schedule.retries.enabled default.
func TestApplyDefaultScheduleRetriesEnabled(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("name"), Node: &Node{Value: []byte("test")}},
		{Key: []byte("source"), Node: &Node{Value: []byte("./src")}},
		{Key: []byte("entry_point"), Node: &Node{Value: []byte("Run")}},
		{Key: []byte("resources"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("memory"), Node: &Node{Value: []byte("128MiB")}},
			{Key: []byte("cpu"), Node: &Node{Value: []byte("0.5")}},
			{Key: []byte("max_replicas"), Node: &Node{Value: []byte("50")}},
		}}},
		{Key: []byte("ingress"), Node: &Node{Value: []byte("disabled")}},
		{Key: []byte("egress"), Node: &Node{Value: []byte("disabled")}},
		{Key: []byte("schedule"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("cron"), Node: &Node{Value: []byte("0 2 * * *")}},
			{Key: []byte("retries"), Node: &Node{}},
		}}},
	}}
	_ = validateFunctionKeys(fn, 0)
	if fn.Get("schedule").Get("retries").GetValue("enabled") != "false" {
		t.Error("expected false default")
	}
}

// TestApplyDefaultServicesQuorumLock verifies quorum_lock default.
func TestApplyDefaultServicesQuorumLock(t *testing.T) {
	platform := &Node{Children: []*NamedNode{
		{Key: []byte("zombie_version"), Node: &Node{Value: []byte("1.0.0")}},
		{Key: []byte("hosts"), Node: &Node{Items: []*Node{
			{Children: []*NamedNode{{Key: []byte("ip"), Node: &Node{Value: []byte("1.2.3.4")}}}},
		}}},
		{Key: []byte("services"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("zombie-cfg"), Node: &Node{}},
		}}},
	}}
	_ = validatePlatformKeys(platform)
	cfg := platform.Get("services").Get("zombie-cfg")
	if cfg.GetValue("quorum_lock") != "5m" {
		t.Errorf("quorum_lock = %q", cfg.GetValue("quorum_lock"))
	}
	if cfg.GetValue("host_lock") != "10m" {
		t.Errorf("host_lock = %q", cfg.GetValue("host_lock"))
	}
}

// TestApplyDefaultServicesOlderBinaryVersions verifies older_binary_versions default.
func TestApplyDefaultServicesOlderBinaryVersions(t *testing.T) {
	platform := &Node{Children: []*NamedNode{
		{Key: []byte("zombie_version"), Node: &Node{Value: []byte("1.0.0")}},
		{Key: []byte("hosts"), Node: &Node{Items: []*Node{
			{Children: []*NamedNode{{Key: []byte("ip"), Node: &Node{Value: []byte("1.2.3.4")}}}},
		}}},
		{Key: []byte("services"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("zombie-hub"), Node: &Node{}},
		}}},
	}}
	_ = validatePlatformKeys(platform)
	if platform.Get("services").Get("zombie-hub").GetValue("older_binary_versions") != "1" {
		t.Error("expected default 1")
	}
}

// TestApplyHostDefaults verifies that available defaults to true.
func TestApplyHostDefaults(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("platform"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("hosts"), Node: &Node{Items: []*Node{
				{Children: []*NamedNode{{Key: []byte("ip"), Node: &Node{Value: []byte("1.2.3.4")}}}},
			}}},
		}}},
	}}
	ApplyHostDefaults(root)
	if root.Get("platform").Get("hosts").Items[0].GetValue("available") != "true" {
		t.Error("expected true default")
	}
}

// TestApplyHostDefaultsNoPlatform verifies no panic.
func TestApplyHostDefaultsNoPlatform(t *testing.T) {
	ApplyHostDefaults(&Node{})
}

// TestApplyHostDefaultsNoHosts verifies no panic.
func TestApplyHostDefaultsNoHosts(t *testing.T) {
	ApplyHostDefaults(&Node{Children: []*NamedNode{
		{Key: []byte("platform"), Node: &Node{}},
	}})
}

// TestValidationErrorString verifies error formatting.
func TestValidationErrorString(t *testing.T) {
	ve := &ValidationError{Failures: []Failure{
		{Line: 1, Message: "bad thing"},
		{Message: "another thing"},
	}}
	s := ve.Error()
	if !strings.Contains(s, "2 validation failure") {
		t.Errorf("unexpected: %s", s)
	}
	if !strings.Contains(s, "line 1") {
		t.Errorf("expected line 1: %s", s)
	}
}

// TestValidationErrorStringEmpty verifies empty errors.
func TestValidationErrorStringEmpty(t *testing.T) {
	ve := &ValidationError{}
	if !strings.Contains(ve.Error(), "passed") {
		t.Error("expected passed")
	}
}

// TestApplyDefaultExistingKey verifies applyDefault does not overwrite.
func TestApplyDefaultExistingKey(t *testing.T) {
	n := &Node{Children: []*NamedNode{
		{Key: []byte("key"), Node: &Node{Value: []byte("custom")}},
	}}
	applyDefault(n, "key", []byte("default"))
	if n.GetValue("key") != "custom" {
		t.Error("should not overwrite")
	}
}

// TestDefaultsMap verifies that all documented defaults exist.
func TestDefaultsMap(t *testing.T) {
	keys := []string{
		"platform.tombstone_ttl", "platform.services.zombie-cfg.quorum_lock",
		"platform.services.zombie-cfg.host_lock", "platform.services.zombie-hub.older_binary_versions",
		"functions.retries.count", "functions.schedule.retries.enabled", "functions.hosts.available",
	}
	for _, k := range keys {
		if _, ok := Defaults[k]; !ok {
			t.Errorf("missing default for %q", k)
		}
	}
}

// failureMessages formats failures for test output.
func failureMessages(failures []Failure) string {
	var msgs []string
	for _, f := range failures {
		msgs = append(msgs, f.Message)
	}
	return strings.Join(msgs, "; ")
}

// TestValidatePlatformKeysNoServices verifies platform without services.
func TestValidatePlatformKeysNoServices(t *testing.T) {
	platform := &Node{Children: []*NamedNode{
		{Key: []byte("zombie_version"), Node: &Node{Value: []byte("1.0.0")}},
		{Key: []byte("hosts"), Node: &Node{Items: []*Node{
			{Children: []*NamedNode{{Key: []byte("ip"), Node: &Node{Value: []byte("1.2.3.4")}}}},
		}}},
	}}
	failures := validatePlatformKeys(platform)
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}
