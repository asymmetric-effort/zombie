package lint

import (
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// checkWorkflows validates GitHub Actions workflow YAML files.
func checkWorkflows(root string, files []string) []Failure {
	var wfFiles []string
	for _, f := range files {
		if strings.HasPrefix(f, filepath.Join(".github", "workflows")) &&
			hasExtension(f, ".yaml", ".yml") {
			wfFiles = append(wfFiles, f)
		}
	}
	if len(wfFiles) == 0 {
		return nil
	}

	var failures []Failure
	for _, f := range wfFiles {
		failures = append(failures, validateWorkflow(root, f)...)
	}
	return failures
}

// validateWorkflow checks a GitHub Actions workflow file for required keys.
func validateWorkflow(root, rel string) []Failure {
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return []Failure{{File: rel, Message: "cannot read file: " + err.Error()}}
	}

	if !utf8.Valid(data) {
		return []Failure{{File: rel, Message: "file is not valid UTF-8"}}
	}

	content := string(data)
	var failures []Failure

	// Run generic YAML checks.
	failures = append(failures, validateYAML(root, rel)...)

	// Workflow-specific checks: must have 'name:', 'on:', and 'jobs:' keys.
	requiredKeys := []string{"name:", "on:", "jobs:"}
	for _, key := range requiredKeys {
		found := false
		for _, line := range strings.Split(content, "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, key) {
				found = true
				break
			}
		}
		if !found {
			failures = append(failures, Failure{
				File:    rel,
				Message: "workflow missing required key: " + strings.TrimSuffix(key, ":"),
			})
		}
	}

	return failures
}

func init() {
	registerChecker("workflow", checkWorkflows)
}
