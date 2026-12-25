package yamlschema

import (
	"errors"
	"fmt"
)

// Errors returned by key validation.
var (
	ErrMissingKey       = errors.New("yamlschema: missing required key")
	ErrMissingPlatform  = errors.New("yamlschema: missing 'platform' section")
	ErrMissingFunctions = errors.New("yamlschema: missing 'functions' section")
)

// Defaults for optional keys. The map is keyed by the dotted path.
var Defaults = map[string][]byte{
	"platform.tombstone_ttl":                             []byte("48h"),
	"platform.services.zombie-cfg.quorum_lock":           []byte("5m"),
	"platform.services.zombie-cfg.host_lock":             []byte("10m"),
	"platform.services.zombie-hub.older_binary_versions": []byte("1"),
	"functions.retries.count":                            []byte("1"),
	"functions.schedule.retries.enabled":                 []byte("false"),
	"functions.hosts.available":                          []byte("true"),
}

// ValidationError holds a list of validation failures.
type ValidationError struct {
	Failures []Failure
}

// Failure represents a single validation failure with a line number
// and message.
type Failure struct {
	Line    int
	Message string
}

// Error implements the error interface.
func (ve *ValidationError) Error() string {
	if len(ve.Failures) == 0 {
		return "yamlschema: validation passed"
	}
	msg := fmt.Sprintf("yamlschema: %d validation failure(s):", len(ve.Failures))
	for _, f := range ve.Failures {
		if f.Line > 0 {
			msg += fmt.Sprintf("\n  line %d: %s", f.Line, f.Message)
		} else {
			msg += fmt.Sprintf("\n  %s", f.Message)
		}
	}
	return msg
}

// ValidateKeys checks that all required top-level and nested keys are
// present in the parsed YAML and applies documented defaults for
// optional keys that are absent. It returns a list of failures.
func ValidateKeys(root *Node) []Failure {
	var failures []Failure

	// Top-level required: version, platform, functions.
	if root.Get("version") == nil {
		failures = append(failures, Failure{
			Line:    root.Line,
			Message: "missing required key: version",
		})
	}

	platform := root.Get("platform")
	if platform == nil {
		failures = append(failures, Failure{
			Line:    root.Line,
			Message: "missing required key: platform",
		})
	} else {
		failures = append(failures, validatePlatformKeys(platform)...)
	}

	functions := root.Get("functions")
	if functions == nil {
		failures = append(failures, Failure{
			Line:    root.Line,
			Message: "missing required key: functions",
		})
	} else {
		for idx, item := range functions.Items {
			failures = append(failures, validateFunctionKeys(item, idx)...)
		}
	}

	return failures
}

// validatePlatformKeys checks the platform section.
func validatePlatformKeys(platform *Node) []Failure {
	var failures []Failure

	if platform.Get("zombie_version") == nil {
		failures = append(failures, Failure{
			Line:    platform.Line,
			Message: "missing required key: platform.zombie_version",
		})
	}

	hosts := platform.Get("hosts")
	if hosts == nil {
		failures = append(failures, Failure{
			Line:    platform.Line,
			Message: "missing required key: platform.hosts",
		})
	}

	// Apply default for tombstone_ttl.
	if platform.Get("tombstone_ttl") == nil {
		platform.Children = append(platform.Children, &NamedNode{
			Key:  []byte("tombstone_ttl"),
			Node: &Node{Value: Defaults["platform.tombstone_ttl"]},
		})
	}

	// Apply defaults for services.
	services := platform.Get("services")
	if services != nil {
		cfg := services.Get("zombie-cfg")
		if cfg != nil {
			applyDefault(cfg, "quorum_lock", Defaults["platform.services.zombie-cfg.quorum_lock"])
			applyDefault(cfg, "host_lock", Defaults["platform.services.zombie-cfg.host_lock"])
		}
		hub := services.Get("zombie-hub")
		if hub != nil {
			applyDefault(hub, "older_binary_versions", Defaults["platform.services.zombie-hub.older_binary_versions"])
		}
	}

	return failures
}

// validateFunctionKeys checks a single function's required keys.
func validateFunctionKeys(fn *Node, idx int) []Failure {
	var failures []Failure
	prefix := fmt.Sprintf("functions[%d]", idx)

	required := []string{"name", "source", "entry_point", "resources", "ingress", "egress"}
	for _, key := range required {
		if fn.Get(key) == nil {
			failures = append(failures, Failure{
				Line:    fn.Line,
				Message: fmt.Sprintf("missing required key: %s.%s", prefix, key),
			})
		}
	}

	// Resources sub-keys.
	res := fn.Get("resources")
	if res != nil {
		for _, sub := range []string{"memory", "cpu", "max_replicas"} {
			if res.Get(sub) == nil {
				failures = append(failures, Failure{
					Line:    res.Line,
					Message: fmt.Sprintf("missing required key: %s.resources.%s", prefix, sub),
				})
			}
		}
	}

	// Apply defaults for retries.count.
	retries := fn.Get("retries")
	if retries != nil {
		applyDefault(retries, "count", Defaults["functions.retries.count"])
	}

	// Apply default for schedule.retries.enabled.
	schedule := fn.Get("schedule")
	if schedule != nil {
		sr := schedule.Get("retries")
		if sr != nil {
			applyDefault(sr, "enabled", Defaults["functions.schedule.retries.enabled"])
		}
	}

	return failures
}

// applyDefault adds a default value for a key if it is not already
// present on the node.
func applyDefault(n *Node, key string, value []byte) {
	if n.Get(key) == nil {
		n.Children = append(n.Children, &NamedNode{
			Key:  []byte(key),
			Node: &Node{Value: value},
		})
	}
}

// ApplyHostDefaults applies documented defaults to host entries in the
// parsed tree. Each host that lacks an "available" key gets
// available: true.
func ApplyHostDefaults(root *Node) {
	platform := root.Get("platform")
	if platform == nil {
		return
	}
	hosts := platform.Get("hosts")
	if hosts == nil {
		return
	}
	for _, item := range hosts.Items {
		applyDefault(item, "available", Defaults["functions.hosts.available"])
	}
}
