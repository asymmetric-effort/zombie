// Package main provides project tools for the zombie project.
//
// Usage:
//
//	go run ./tools <command>
//
// Commands:
//
//	help      Show help for commands
//	lint      Run all linters
//	build     Build all binaries and containers
//	test      Run unit and integration tests
//	e2e       Run end-to-end tests
//	cover     Run tests with coverage enforcement
//	changes   Select CI stages needed for a change
//	hooks     Install pre-commit hook
package main

import (
	"github.com/asymmetric-effort/zombie/tools/cmd"
)

func main() {
	cmd.Dispatch()
}
