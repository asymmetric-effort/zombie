package lint

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// licenseText identifies a license by a part of its text.
type licenseText struct {
	name string
	text string
}

// permittedLicenses has the licenses that ROADMAP.md permits, § Third-party
// packages.
var permittedLicenses = []licenseText{
	{"MIT", "permission is hereby granted, free of charge, to any person obtaining a copy"},
	{"BSD", "redistribution and use in source and binary forms, with or without modification, are permitted"},
	{"ISC", "permission to use, copy, modify, and/or distribute this software for any purpose with or without fee"},
	{"ISC", "permission to use, copy, modify, and distribute this software for any purpose with or without fee"},
	{"Apache 2.0", "apache license version 2.0"},
}

// forbiddenLicenses has the licenses that a package must not have, even if it
// has a permitted license too.
var forbiddenLicenses = []licenseText{
	{"AGPL", "gnu affero general public license"},
	{"LGPL", "gnu lesser general public license"},
	{"LGPL", "gnu library general public license"},
	{"GPL", "gnu general public license"},
	{"MPL", "mozilla public license"},
}

// licenseFile matches the name of a file that has a license.
var licenseFile = regexp.MustCompile(`(?i)^(licen[sc]e|copying)([.-].*)?$`)

// pseudoVersion matches a version that Go makes from the time and the hash of a
// commit that has no release.
var pseudoVersion = regexp.MustCompile(`[-.]\d{14}-[0-9a-f]{12}(\+incompatible)?$`)

// goModule is one module, as "go mod download -json" reports it.
type goModule struct {
	Path    string
	Version string
	Dir     string
	Error   string
}

// checkLicenses checks that each Go module has an exact version and only
// permitted licenses.
func checkLicenses(root string, _ []string) []Failure {
	data, failures := readText(root, "go.mod")
	if failures != nil {
		return failures
	}
	stdout, stderr, err := defaultCmdRunner(root, "go", "mod", "download", "-json")
	decoder := json.NewDecoder(bytes.NewReader(stdout))
	for {
		var m goModule
		if decodeErr := decoder.Decode(&m); decodeErr != nil {
			if err != nil && failures == nil {
				failures = append(failures, fileFailure("go.mod", "go mod download: "+strings.TrimSpace(string(stderr))))
			} else if !errors.Is(decodeErr, io.EOF) {
				failures = append(failures, fileFailure("go.mod", "go mod download: "+decodeErr.Error()))
			}
			return failures
		}
		line, text := requireLine(data, m)
		for _, message := range moduleProblems(m, strings.Contains(text, "// indirect")) {
			failures = append(failures, Failure{File: "go.mod", Line: line, Message: m.Path + " " + message})
		}
	}
}

// requireLine finds the line of a module in go.mod. A replaced module is on
// the line that names its replacement.
func requireLine(data []byte, m goModule) (int, string) {
	number := 0
	for line := range strings.Lines(string(data)) {
		number++
		if strings.Contains(" "+line, " "+m.Path+" "+m.Version) || strings.Contains(line, "\t"+m.Path+" "+m.Version) {
			return number, line
		}
	}
	return 1, ""
}

// moduleProblems returns the problems of one module.
func moduleProblems(m goModule, indirect bool) []string {
	if m.Error != "" {
		return []string{"cannot be examined: " + m.Error}
	}
	var problems []string
	// The version of an indirect module is not our choice, and a
	// pseudo-version names one exact commit.
	if pseudoVersion.MatchString(m.Version) && !indirect {
		problems = append(problems, "uses pseudo-version "+m.Version+" (pin to an exact release)")
	}
	return append(problems, licenseProblems(m.Dir)...)
}

// licenseProblems examines every license file in a directory tree, because a
// package can have code with another license in it.
func licenseProblems(dir string) []string {
	var problems []string
	found := false
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() || !licenseFile.MatchString(entry.Name()) || hasExtension(path, ".go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		found = found || filepath.Dir(path) == filepath.Clean(dir)
		name, _ := filepath.Rel(dir, path)
		if problem := licenseProblem(data); problem != "" {
			problems = append(problems, problem+" in "+name)
		}
		return nil
	})
	if err != nil {
		problems = append(problems, "cannot be examined: "+err.Error())
	} else if !found {
		problems = append(problems, "has no license file")
	}
	return problems
}

// licenseProblem returns the problem of one license, or an empty string.
func licenseProblem(data []byte) string {
	text := strings.ToLower(strings.Join(strings.Fields(string(data)), " "))
	text = strings.ReplaceAll(text, "apache license, version", "apache license version")
	for _, license := range forbiddenLicenses {
		if strings.Contains(text, license.text) {
			return "has the forbidden license " + license.name
		}
	}
	for _, license := range permittedLicenses {
		if strings.Contains(text, license.text) {
			return ""
		}
	}
	return "has an unknown license"
}

func init() {
	registerChecker("licenses", checkLicenses)
}
