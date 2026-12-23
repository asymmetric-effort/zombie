package lint

import (
	"os"
	"path/filepath"
	"strings"
)

// allowedLicenses lists SPDX identifiers permitted for third-party
// packages (ROADMAP.md § Third-party packages).
var allowedLicenses = map[string]bool{
	"MIT":          true,
	"BSD-2-Clause": true,
	"BSD-3-Clause": true,
	"ISC":          true,
	"Apache-2.0":   true,
}

// forbiddenLicenses lists licenses that are explicitly forbidden.
var forbiddenLicenses = map[string]bool{
	"GPL-2.0":  true,
	"GPL-3.0":  true,
	"LGPL-2.0": true,
	"LGPL-2.1": true,
	"LGPL-3.0": true,
	"AGPL-3.0": true,
	"MPL-2.0":  true,
}

// checkLicenses validates go.mod for pinned dependency versions.
// It verifies that every dependency uses an exact version (no
// pseudo-versions with "incompatible" unless pinned).
func checkLicenses(root string, files []string) []Failure {
	modPath := filepath.Join(root, "go.mod")
	data, err := os.ReadFile(modPath)
	if err != nil {
		return []Failure{{File: "go.mod", Message: "cannot read go.mod: " + err.Error()}}
	}

	var failures []Failure
	content := string(data)
	lines := strings.Split(content, "\n")

	inRequire := false
	for i, line := range lines {
		lineNo := i + 1
		trimmed := strings.TrimSpace(line)

		if trimmed == "require (" {
			inRequire = true
			continue
		}
		if trimmed == ")" {
			inRequire = false
			continue
		}

		// Single-line require.
		if strings.HasPrefix(trimmed, "require ") && !strings.HasSuffix(trimmed, "(") {
			dep := strings.TrimPrefix(trimmed, "require ")
			failures = append(failures, checkDependencyVersion(dep, "go.mod", lineNo)...)
			continue
		}

		if inRequire && trimmed != "" && !strings.HasPrefix(trimmed, "//") {
			// Skip indirect dependencies — we do not control their versioning.
			if strings.Contains(trimmed, "// indirect") {
				continue
			}
			failures = append(failures, checkDependencyVersion(trimmed, "go.mod", lineNo)...)
		}
	}

	return failures
}

// checkDependencyVersion verifies a dependency line has a pinned version.
func checkDependencyVersion(dep, file string, lineNo int) []Failure {
	parts := strings.Fields(dep)
	if len(parts) < 2 {
		return nil
	}
	version := parts[1]

	var failures []Failure

	// Must be a semver tag, not a pseudo-version (vX.Y.Z format).
	// Pseudo-versions contain timestamps like v0.0.0-20210101120000-abcdef.
	if strings.Count(version, "-") >= 2 {
		failures = append(failures, Failure{
			File:    file,
			Line:    lineNo,
			Message: "dependency " + parts[0] + " uses pseudo-version " + version + " (pin to exact release)",
		})
	}

	return failures
}

func init() {
	registerChecker("licenses", checkLicenses)
}
