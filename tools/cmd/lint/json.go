package lint

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// checkJSON validates JSON files using encoding/json.
func checkJSON(root string, files []string) []Failure {
	var jsonFiles []string
	for _, f := range files {
		if hasExtension(f, ".json") {
			jsonFiles = append(jsonFiles, f)
		}
	}
	if len(jsonFiles) == 0 {
		return nil
	}

	var failures []Failure
	for _, f := range jsonFiles {
		failures = append(failures, validateJSON(root, f)...)
	}
	return failures
}

// validateJSON checks that a file is valid JSON.
func validateJSON(root, rel string) []Failure {
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return []Failure{{File: rel, Message: "cannot read file: " + err.Error()}}
	}

	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return []Failure{{
			File:    rel,
			Message: "invalid JSON: " + err.Error(),
		}}
	}
	return nil
}

func init() {
	registerChecker("json", checkJSON)
}
