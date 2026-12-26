// Package main provides the zombie CLI entry point.
package main

import (
	"fmt"
	"os"

	"github.com/asymmetric-effort/zombie/internal/cli"
	"github.com/asymmetric-effort/zombie/internal/cli/cis"
	"github.com/asymmetric-effort/zombie/internal/cli/deps"
	"github.com/asymmetric-effort/zombie/internal/cli/timesync"
)

func main() {
	d := &cli.Deps{
		Stdout:     os.Stdout,
		Stderr:     os.Stderr,
		Stdin:      os.Stdin,
		SSH:        deps.NewSSHAdapter(),
		CIS:        cis.New(),
		TimeSync:   timesync.New(),
		Cluster:    deps.NewGRPCClusterClient(),
		GPG:        deps.NewGPGAdapter(),
		SigningKey: deps.NewSigningKeyClient(),
		Systemd:    deps.NewSystemdAdapter(),
		Lint:       deps.NewToolLintRunner(),
		Build:      deps.NewToolBuildRunner(),
		Test:       deps.NewToolTestRunner(),
		LocalEnv:   deps.NewLocalEnv(),
		YAML:       deps.NewYAMLParser(),
	}
	cmd := cli.NewRootCmd(d)
	if err := cmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "zombie: %v\n", err)
		os.Exit(1)
	}
}
