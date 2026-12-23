// Package main provides project tools for the zombie project.
//
// Usage:
//
//	go run ./tools <command>
//
// Commands:
//
//	help      Show help
//	lint      Run all linters
//	build     Build all binaries and containers
//	test      Run unit and integration tests
//	e2e       Run end-to-end tests
//	cover     Run tests with coverage enforcement
//	changes   Select CI stages needed for a change
//	hooks     Install pre-commit hook
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintf(os.Stdout, "Usage: go run ./tools <command>\n\nCommands:\n  help      Show help\n  lint      Run all linters\n  build     Build all binaries and containers\n  test      Run unit and integration tests\n  e2e       Run end-to-end tests\n  cover     Run tests with coverage enforcement\n  changes   Select CI stages needed for a change\n  hooks     Install pre-commit hook\n")
}
