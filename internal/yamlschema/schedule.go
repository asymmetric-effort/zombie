package yamlschema

import (
	"fmt"
	"strconv"
	"strings"
)

// ValidateSchedules checks schedule-related rules, runtime limits,
// host requirements and secret name validation for all functions.
func ValidateSchedules(root *Node) []Failure {
	var failures []Failure

	functions := root.Get("functions")
	if functions == nil {
		return nil
	}

	globalMaxRuntime := getGlobalMaxRuntime(root)

	for idx, item := range functions.Items {
		prefix := fmt.Sprintf("functions[%d]", idx)
		name := item.GetValue("name")
		if name != "" {
			prefix = fmt.Sprintf("function %q", name)
		}

		failures = append(failures, validateSchedule(item, prefix)...)
		failures = append(failures, validateRuntime(item, prefix, globalMaxRuntime)...)
		failures = append(failures, validateSecrets(item, prefix)...)
	}

	failures = append(failures, validateHosts(root)...)

	return failures
}

// validateSchedule checks that a function with a schedule has
// ingress: disabled.
func validateSchedule(fn *Node, prefix string) []Failure {
	schedule := fn.Get("schedule")
	if schedule == nil {
		return nil
	}

	var failures []Failure

	ingress := fn.Get("ingress")
	if ingress == nil {
		failures = append(failures, Failure{
			Line:    fn.Line,
			Message: fmt.Sprintf("%s: schedule requires ingress to be 'disabled'", prefix),
		})
	} else {
		val := strings.TrimSpace(string(ingress.Value))
		if val != "disabled" {
			failures = append(failures, Failure{
				Line:    ingress.Line,
				Message: fmt.Sprintf("%s: schedule requires ingress to be 'disabled', got %q", prefix, val),
			})
		}
	}

	retries := schedule.Get("retries")
	if retries != nil {
		enabled := retries.GetValue("enabled")
		if enabled == "true" {
			if retries.Get("count") == nil {
				failures = append(failures, Failure{
					Line:    retries.Line,
					Message: fmt.Sprintf("%s: schedule.retries.count is required when retries are enabled", prefix),
				})
			}
			if retries.Get("interval") == nil {
				failures = append(failures, Failure{
					Line:    retries.Line,
					Message: fmt.Sprintf("%s: schedule.retries.interval is required when retries are enabled", prefix),
				})
			}
		}
	}

	return failures
}

// validateRuntime checks that a function's max_runtime is less than
// the global max_runtime.
func validateRuntime(fn *Node, prefix string, globalMaxRuntime int) []Failure {
	mr := fn.Get("max_runtime")
	if mr == nil || globalMaxRuntime <= 0 {
		return nil
	}

	val, err := strconv.Atoi(strings.TrimSpace(string(mr.Value)))
	if err != nil {
		return []Failure{{
			Line:    mr.Line,
			Message: fmt.Sprintf("%s: max_runtime must be a number", prefix),
		}}
	}

	if val >= globalMaxRuntime {
		return []Failure{{
			Line:    mr.Line,
			Message: fmt.Sprintf("%s: max_runtime (%d) must be less than global max_runtime (%d)", prefix, val, globalMaxRuntime),
		}}
	}

	return nil
}

// validateSecrets checks that all secret names are camelCase
// identifiers.
func validateSecrets(fn *Node, prefix string) []Failure {
	secrets := fn.Get("secrets")
	if secrets == nil {
		return nil
	}

	var failures []Failure
	for _, item := range secrets.Items {
		name := strings.TrimSpace(string(item.Value))
		if name == "" {
			continue
		}
		if !IsCamelCase(name) {
			failures = append(failures, Failure{
				Line:    item.Line,
				Message: fmt.Sprintf("%s: secret name %q is not a valid camelCase identifier", prefix, name),
			})
		}
	}

	return failures
}

// validateHosts checks the hosts subsection: at least one host must
// exist, and at least one must be available.
func validateHosts(root *Node) []Failure {
	platform := root.Get("platform")
	if platform == nil {
		return nil
	}

	hosts := platform.Get("hosts")
	if hosts == nil || len(hosts.Items) == 0 {
		return []Failure{{
			Line:    platform.Line,
			Message: "hosts: at least one host is required",
		}}
	}

	anyAvailable := false
	for _, host := range hosts.Items {
		avail := host.GetValue("available")
		if avail == "" || avail == "true" {
			anyAvailable = true
			break
		}
	}

	if !anyAvailable {
		return []Failure{{
			Line:    hosts.Line,
			Message: "hosts: at least one host must be available",
		}}
	}

	return nil
}

// getGlobalMaxRuntime returns the global max_runtime from
// platform.services.zombied.max_runtime, or 0 if not set.
func getGlobalMaxRuntime(root *Node) int {
	platform := root.Get("platform")
	if platform == nil {
		return 0
	}
	services := platform.Get("services")
	if services == nil {
		return 0
	}
	zombied := services.Get("zombied")
	if zombied == nil {
		return 0
	}
	mr := zombied.GetValue("max_runtime")
	if mr == "" {
		return 0
	}
	val, err := strconv.Atoi(strings.TrimSpace(mr))
	if err != nil {
		return 0
	}
	return val
}
