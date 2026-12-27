package lint

import (
	"os"
	"path/filepath"
	"strings"
)

// restrictedExtensions lists file extensions that are forbidden.
var restrictedExtensions = map[string]string{
	".sh":   "shell script",
	".bash": "bash script",
	".zsh":  "zsh script",
	".py":   "Python file",
	".pl":   "Perl file",
	".pm":   "Perl module",
}

// restrictedBasenames lists file base names that are forbidden.
var restrictedBasenames = map[string]string{
	"Makefile":    "Makefile",
	"makefile":    "Makefile",
	"GNUmakefile": "Makefile",
}

// restrictedShebangs lists shebang prefixes that are forbidden.
var restrictedShebangs = []struct {
	prefix string
	kind   string
}{
	{"#!/bin/bash", "bash shebang"},
	{"#!/bin/sh", "shell shebang"},
	{"#!/usr/bin/env bash", "bash shebang"},
	{"#!/usr/bin/env sh", "shell shebang"},
	{"#!/bin/zsh", "zsh shebang"},
	{"#!/usr/bin/env zsh", "zsh shebang"},
	{"#!/usr/bin/env python", "Python shebang"},
	{"#!/usr/bin/python", "Python shebang"},
	{"#!/usr/bin/env perl", "Perl shebang"},
	{"#!/usr/bin/perl", "Perl shebang"},
}

// checkRestrictions scans for forbidden file types by extension, basename,
// and shebang line.
func checkRestrictions(root string, files []string) []Failure {
	var failures []Failure

	for _, f := range files {
		ext := strings.ToLower(filepath.Ext(f))
		base := filepath.Base(f)

		// Check forbidden extensions.
		if kind, ok := restrictedExtensions[ext]; ok {
			failures = append(failures, fileFailure(f, "restricted file type: "+kind))
			continue
		}

		// Check forbidden basenames.
		if kind, ok := restrictedBasenames[base]; ok {
			failures = append(failures, fileFailure(f, "restricted file type: "+kind))
			continue
		}

		// Check shebang lines.
		if isBinaryFile(root, f) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			failures = append(failures, fileFailure(f, "cannot read file: "+err.Error()))
			continue
		}
		if len(data) < 2 || data[0] != '#' || data[1] != '!' {
			continue
		}
		firstLine := strings.SplitN(string(data), "\n", 2)[0]
		for _, s := range restrictedShebangs {
			if strings.HasPrefix(firstLine, s.prefix) {
				failures = append(failures, Failure{
					File:    f,
					Line:    1,
					Message: "restricted shebang: " + s.kind,
				})
				break
			}
		}
	}

	return failures
}

func init() {
	registerChecker("restrictions", checkRestrictions)
}
