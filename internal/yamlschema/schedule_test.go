package yamlschema

import (
	"strings"
	"testing"
)

// TestValidateSchedulesNil verifies nil functions section.
func TestValidateSchedulesNil(t *testing.T) {
	if len(ValidateSchedules(&Node{})) != 0 {
		t.Error("expected 0")
	}
}

// TestValidateScheduleRequiresDisabledIngress verifies schedule needs disabled.
func TestValidateScheduleRequiresDisabledIngress(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("functions"), Node: &Node{Items: []*Node{
			{Children: []*NamedNode{
				{Key: []byte("name"), Node: &Node{Value: []byte("nightlyReport")}},
				{Key: []byte("schedule"), Node: &Node{Children: []*NamedNode{
					{Key: []byte("cron"), Node: &Node{Value: []byte("0 2 * * *")}},
				}}},
				{Key: []byte("ingress"), Node: &Node{Children: []*NamedNode{
					{Key: []byte("external"), Node: &Node{}},
				}}},
			}},
		}}},
		{Key: []byte("platform"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("hosts"), Node: &Node{Items: []*Node{
				{Children: []*NamedNode{
					{Key: []byte("ip"), Node: &Node{Value: []byte("1.2.3.4")}},
					{Key: []byte("available"), Node: &Node{Value: []byte("true")}},
				}},
			}}},
		}}},
	}}
	failures := ValidateSchedules(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "disabled") {
			found = true
		}
	}
	if !found {
		t.Error("expected disabled failure")
	}
}

// TestValidateScheduleWithDisabledIngress verifies correct schedule.
func TestValidateScheduleWithDisabledIngress(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("functions"), Node: &Node{Items: []*Node{
			{Children: []*NamedNode{
				{Key: []byte("name"), Node: &Node{Value: []byte("nightlyReport")}},
				{Key: []byte("schedule"), Node: &Node{Children: []*NamedNode{
					{Key: []byte("cron"), Node: &Node{Value: []byte("0 2 * * *")}},
				}}},
				{Key: []byte("ingress"), Node: &Node{Value: []byte("disabled")}},
			}},
		}}},
		{Key: []byte("platform"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("hosts"), Node: &Node{Items: []*Node{
				{Children: []*NamedNode{
					{Key: []byte("ip"), Node: &Node{Value: []byte("1.2.3.4")}},
					{Key: []byte("available"), Node: &Node{Value: []byte("true")}},
				}},
			}}},
		}}},
	}}
	failures := ValidateSchedules(root)
	if len(failures) != 0 {
		t.Errorf("expected 0, got %d: %v", len(failures), failureMessages(failures))
	}
}

// TestValidateScheduleNoIngress verifies schedule without ingress.
func TestValidateScheduleNoIngress(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("name"), Node: &Node{Value: []byte("test")}},
		{Key: []byte("schedule"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("cron"), Node: &Node{Value: []byte("0 * * * *")}},
		}}},
	}}
	failures := validateSchedule(fn, "fn")
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "disabled") {
			found = true
		}
	}
	if !found {
		t.Error("expected disabled failure")
	}
}

// TestValidateScheduleRetriesEnabled verifies retries.enabled=true requires count+interval.
func TestValidateScheduleRetriesEnabled(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("name"), Node: &Node{Value: []byte("test")}},
		{Key: []byte("ingress"), Node: &Node{Value: []byte("disabled")}},
		{Key: []byte("schedule"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("cron"), Node: &Node{Value: []byte("0 * * * *")}},
			{Key: []byte("retries"), Node: &Node{Children: []*NamedNode{
				{Key: []byte("enabled"), Node: &Node{Value: []byte("true")}},
			}}},
		}}},
	}}
	failures := validateSchedule(fn, "fn")
	foundCount := false
	foundInterval := false
	for _, f := range failures {
		if strings.Contains(f.Message, "count") {
			foundCount = true
		}
		if strings.Contains(f.Message, "interval") {
			foundInterval = true
		}
	}
	if !foundCount || !foundInterval {
		t.Error("expected count and interval failures")
	}
}

// TestValidateScheduleRetriesDisabled verifies false doesn't require count/interval.
func TestValidateScheduleRetriesDisabled(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("ingress"), Node: &Node{Value: []byte("disabled")}},
		{Key: []byte("schedule"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("cron"), Node: &Node{Value: []byte("0 * * * *")}},
			{Key: []byte("retries"), Node: &Node{Children: []*NamedNode{
				{Key: []byte("enabled"), Node: &Node{Value: []byte("false")}},
			}}},
		}}},
	}}
	failures := validateSchedule(fn, "fn")
	if len(failures) != 0 {
		t.Errorf("expected 0, got %d", len(failures))
	}
}

// TestValidateScheduleRetriesComplete verifies complete retries pass.
func TestValidateScheduleRetriesComplete(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("ingress"), Node: &Node{Value: []byte("disabled")}},
		{Key: []byte("schedule"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("cron"), Node: &Node{Value: []byte("0 * * * *")}},
			{Key: []byte("retries"), Node: &Node{Children: []*NamedNode{
				{Key: []byte("enabled"), Node: &Node{Value: []byte("true")}},
				{Key: []byte("count"), Node: &Node{Value: []byte("3")}},
				{Key: []byte("interval"), Node: &Node{Value: []byte("5m")}},
			}}},
		}}},
	}}
	if len(validateSchedule(fn, "fn")) != 0 {
		t.Error("expected 0")
	}
}

// TestValidateScheduleNoSchedule verifies no failures without schedule.
func TestValidateScheduleNoSchedule(t *testing.T) {
	if len(validateSchedule(&Node{}, "fn")) != 0 {
		t.Error("expected 0")
	}
}

// TestValidateRuntimeLessThanGlobal verifies max_runtime < global.
func TestValidateRuntimeLessThanGlobal(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("max_runtime"), Node: &Node{Value: []byte("10"), Line: 5}},
	}}
	if len(validateRuntime(fn, "fn", 3600)) != 0 {
		t.Error("expected 0")
	}
}

// TestValidateRuntimeEqualToGlobal verifies == fails.
func TestValidateRuntimeEqualToGlobal(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("max_runtime"), Node: &Node{Value: []byte("3600"), Line: 5}},
	}}
	if len(validateRuntime(fn, "fn", 3600)) == 0 {
		t.Error("expected failure")
	}
}

// TestValidateRuntimeGreaterThanGlobal verifies > fails.
func TestValidateRuntimeGreaterThanGlobal(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("max_runtime"), Node: &Node{Value: []byte("7200"), Line: 5}},
	}}
	failures := validateRuntime(fn, "fn", 3600)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "must be less than") {
			found = true
		}
	}
	if !found {
		t.Error("expected 'must be less than'")
	}
}

// TestValidateRuntimeNotNumber verifies non-numeric max_runtime.
func TestValidateRuntimeNotNumber(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("max_runtime"), Node: &Node{Value: []byte("abc"), Line: 5}},
	}}
	failures := validateRuntime(fn, "fn", 3600)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "must be a number") {
			found = true
		}
	}
	if !found {
		t.Error("expected 'must be a number'")
	}
}

// TestValidateRuntimeNoMaxRuntime verifies no failure when absent.
func TestValidateRuntimeNoMaxRuntime(t *testing.T) {
	if len(validateRuntime(&Node{}, "fn", 3600)) != 0 {
		t.Error("expected 0")
	}
}

// TestValidateRuntimeNoGlobal verifies no failure when global is 0.
func TestValidateRuntimeNoGlobal(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("max_runtime"), Node: &Node{Value: []byte("100")}},
	}}
	if len(validateRuntime(fn, "fn", 0)) != 0 {
		t.Error("expected 0")
	}
}

// TestValidateSecretsValid verifies valid secret names.
func TestValidateSecretsValid(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("secrets"), Node: &Node{Items: []*Node{
			{Value: []byte("mailApiKey")}, {Value: []byte("dbPassword")},
		}}},
	}}
	if len(validateSecrets(fn, "fn")) != 0 {
		t.Error("expected 0")
	}
}

// TestValidateSecretsInvalid verifies invalid secret names.
func TestValidateSecretsInvalid(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("secrets"), Node: &Node{Items: []*Node{
			{Value: []byte("MAIL_API_KEY")}, {Value: []byte("db-password")},
		}}},
	}}
	if len(validateSecrets(fn, "fn")) != 2 {
		t.Error("expected 2 failures")
	}
}

// TestValidateSecretsNone verifies no secrets section.
func TestValidateSecretsNone(t *testing.T) {
	if len(validateSecrets(&Node{}, "fn")) != 0 {
		t.Error("expected 0")
	}
}

// TestValidateSecretsEmpty verifies empty secret name skipped.
func TestValidateSecretsEmpty(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("secrets"), Node: &Node{Items: []*Node{{Value: []byte("")}}}},
	}}
	if len(validateSecrets(fn, "fn")) != 0 {
		t.Error("expected 0")
	}
}

// TestValidateHostsAtLeastOne verifies at least one host.
func TestValidateHostsAtLeastOne(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("platform"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("hosts"), Node: &Node{}},
		}}},
	}}
	failures := validateHosts(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "at least one host") {
			found = true
		}
	}
	if !found {
		t.Error("expected failure")
	}
}

// TestValidateHostsNoneAvailable verifies at least one available.
func TestValidateHostsNoneAvailable(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("platform"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("hosts"), Node: &Node{Items: []*Node{
				{Children: []*NamedNode{
					{Key: []byte("ip"), Node: &Node{Value: []byte("1.2.3.4")}},
					{Key: []byte("available"), Node: &Node{Value: []byte("false")}},
				}},
			}}},
		}}},
	}}
	failures := validateHosts(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "available") {
			found = true
		}
	}
	if !found {
		t.Error("expected available failure")
	}
}

// TestValidateHostsOneAvailable verifies at least one available passes.
func TestValidateHostsOneAvailable(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("platform"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("hosts"), Node: &Node{Items: []*Node{
				{Children: []*NamedNode{
					{Key: []byte("ip"), Node: &Node{Value: []byte("1.2.3.4")}},
					{Key: []byte("available"), Node: &Node{Value: []byte("true")}},
				}},
			}}},
		}}},
	}}
	if len(validateHosts(root)) != 0 {
		t.Error("expected 0")
	}
}

// TestValidateHostsDefaultAvailable verifies default true.
func TestValidateHostsDefaultAvailable(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("platform"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("hosts"), Node: &Node{Items: []*Node{
				{Children: []*NamedNode{
					{Key: []byte("ip"), Node: &Node{Value: []byte("1.2.3.4")}},
				}},
			}}},
		}}},
	}}
	if len(validateHosts(root)) != 0 {
		t.Error("expected 0")
	}
}

// TestValidateHostsNoPlatform verifies no failure without platform.
func TestValidateHostsNoPlatform(t *testing.T) {
	if len(validateHosts(&Node{})) != 0 {
		t.Error("expected 0")
	}
}

// TestValidateHostsNoHosts verifies missing hosts.
func TestValidateHostsNoHosts(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("platform"), Node: &Node{}},
	}}
	found := false
	for _, f := range validateHosts(root) {
		if strings.Contains(f.Message, "at least one host") {
			found = true
		}
	}
	if !found {
		t.Error("expected failure")
	}
}

// TestGetGlobalMaxRuntime verifies extraction.
func TestGetGlobalMaxRuntime(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("platform"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("services"), Node: &Node{Children: []*NamedNode{
				{Key: []byte("zombied"), Node: &Node{Children: []*NamedNode{
					{Key: []byte("max_runtime"), Node: &Node{Value: []byte("3600")}},
				}}},
			}}},
		}}},
	}}
	if getGlobalMaxRuntime(root) != 3600 {
		t.Error("expected 3600")
	}
}

// TestGetGlobalMaxRuntimeMissing verifies 0 when not set.
func TestGetGlobalMaxRuntimeMissing(t *testing.T) {
	if getGlobalMaxRuntime(&Node{}) != 0 {
		t.Error("expected 0")
	}
}

// TestGetGlobalMaxRuntimeNoPlatform verifies 0.
func TestGetGlobalMaxRuntimeNoPlatform(t *testing.T) {
	if getGlobalMaxRuntime(&Node{Children: []*NamedNode{}}) != 0 {
		t.Error("expected 0")
	}
}

// TestGetGlobalMaxRuntimeNoServices verifies 0.
func TestGetGlobalMaxRuntimeNoServices(t *testing.T) {
	root := &Node{Children: []*NamedNode{{Key: []byte("platform"), Node: &Node{}}}}
	if getGlobalMaxRuntime(root) != 0 {
		t.Error("expected 0")
	}
}

// TestGetGlobalMaxRuntimeNoZombied verifies 0.
func TestGetGlobalMaxRuntimeNoZombied(t *testing.T) {
	root := &Node{Children: []*NamedNode{{Key: []byte("platform"), Node: &Node{
		Children: []*NamedNode{{Key: []byte("services"), Node: &Node{}}},
	}}}}
	if getGlobalMaxRuntime(root) != 0 {
		t.Error("expected 0")
	}
}

// TestGetGlobalMaxRuntimeNoMaxRuntime verifies 0.
func TestGetGlobalMaxRuntimeNoMaxRuntime(t *testing.T) {
	root := &Node{Children: []*NamedNode{{Key: []byte("platform"), Node: &Node{
		Children: []*NamedNode{{Key: []byte("services"), Node: &Node{
			Children: []*NamedNode{{Key: []byte("zombied"), Node: &Node{}}},
		}}},
	}}}}
	if getGlobalMaxRuntime(root) != 0 {
		t.Error("expected 0")
	}
}

// TestGetGlobalMaxRuntimeInvalid verifies 0 for non-numeric.
func TestGetGlobalMaxRuntimeInvalid(t *testing.T) {
	root := &Node{Children: []*NamedNode{{Key: []byte("platform"), Node: &Node{
		Children: []*NamedNode{{Key: []byte("services"), Node: &Node{
			Children: []*NamedNode{{Key: []byte("zombied"), Node: &Node{
				Children: []*NamedNode{{Key: []byte("max_runtime"), Node: &Node{Value: []byte("abc")}}},
			}}},
		}}},
	}}}}
	if getGlobalMaxRuntime(root) != 0 {
		t.Error("expected 0")
	}
}

// TestValidateSchedulesWithName verifies prefix uses function name.
func TestValidateSchedulesWithName(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("functions"), Node: &Node{Items: []*Node{
			{Children: []*NamedNode{
				{Key: []byte("name"), Node: &Node{Value: []byte("myFunc")}},
				{Key: []byte("max_runtime"), Node: &Node{Value: []byte("5000"), Line: 5}},
			}},
		}}},
		{Key: []byte("platform"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("services"), Node: &Node{Children: []*NamedNode{
				{Key: []byte("zombied"), Node: &Node{Children: []*NamedNode{
					{Key: []byte("max_runtime"), Node: &Node{Value: []byte("3600")}},
				}}},
			}}},
			{Key: []byte("hosts"), Node: &Node{Items: []*Node{
				{Children: []*NamedNode{
					{Key: []byte("ip"), Node: &Node{Value: []byte("1.2.3.4")}},
					{Key: []byte("available"), Node: &Node{Value: []byte("true")}},
				}},
			}}},
		}}},
	}}
	failures := ValidateSchedules(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "myFunc") {
			found = true
		}
	}
	if !found {
		t.Error("expected function name in message")
	}
}

// TestValidateSchedulesNoName verifies prefix uses index.
func TestValidateSchedulesNoName(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("functions"), Node: &Node{Items: []*Node{
			{Children: []*NamedNode{
				{Key: []byte("max_runtime"), Node: &Node{Value: []byte("5000"), Line: 5}},
			}},
		}}},
		{Key: []byte("platform"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("services"), Node: &Node{Children: []*NamedNode{
				{Key: []byte("zombied"), Node: &Node{Children: []*NamedNode{
					{Key: []byte("max_runtime"), Node: &Node{Value: []byte("3600")}},
				}}},
			}}},
			{Key: []byte("hosts"), Node: &Node{Items: []*Node{
				{Children: []*NamedNode{
					{Key: []byte("ip"), Node: &Node{Value: []byte("1.2.3.4")}},
					{Key: []byte("available"), Node: &Node{Value: []byte("true")}},
				}},
			}}},
		}}},
	}}
	failures := ValidateSchedules(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "functions[0]") {
			found = true
		}
	}
	if !found {
		t.Error("expected functions[0]")
	}
}
