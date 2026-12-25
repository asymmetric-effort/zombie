// Package main provides the zombie CLI entry point.
package main

import (
	"fmt"
	"os"

	"github.com/asymmetric-effort/zombie/internal/cli"
)

func main() {
	deps := &cli.Deps{
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Stdin:  os.Stdin,
	}
	cmd := cli.NewRootCmd(deps)
	if err := cmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "zombie: %v\n", err)
		os.Exit(1)
	}
}
