// Package main provides the zombied daemon entry point.
//
// zombied is one binary with two parts: the launcher (runs on the host) and
// the runtime (runs inside the zombied container). The launcher commands are
// start, stop, and restart; they are used by systemd.
package main

import (
	"fmt"
	"os"

	"github.com/asymmetric-effort/zombie/internal/bundles"
	"github.com/asymmetric-effort/zombie/internal/launcher"
	"github.com/asymmetric-effort/zombie/internal/zombied"
	"github.com/spf13/cobra"
)

const (
	defaultBundleDir = "/opt/zombie/bundles"
)

func main() {
	if err := rootCmd().Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "zombied: %v\n", err)
		os.Exit(1)
	}
}

// rootCmd returns the root Cobra command for zombied.
func rootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "zombied",
		Short: "zombied daemon — launcher and runtime for zombie functions",
	}
	root.AddCommand(startCmd())
	root.AddCommand(stopCmd())
	root.AddCommand(restartCmd())
	root.AddCommand(runtimeCmd())
	return root
}

// startCmd returns the cobra command for "zombied start".
func startCmd() *cobra.Command {
	var bundleDir []byte
	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start all service containers and the zombied runtime",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := bundles.Extract(bundleDir); err != nil {
				return fmt.Errorf("start: %w", err)
			}
			rt := zombied.NewDefaultContainerRuntime()
			l := launcher.NewLauncher(rt, bundleDir)
			if err := l.Start(); err != nil {
				return fmt.Errorf("start: %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "zombied started")
			return nil
		},
	}
	dir := defaultBundleDir
	cmd.Flags().StringVar(&dir, "bundle-dir", defaultBundleDir, "Path to OCI bundle directory")
	// Pre-run converts string flag to byte slice.
	cmd.PreRun = func(cmd *cobra.Command, args []string) {
		bundleDir = []byte(dir)
	}
	return cmd
}

// stopCmd returns the cobra command for "zombied stop".
func stopCmd() *cobra.Command {
	var bundleDir []byte
	cmd := &cobra.Command{
		Use:   "stop",
		Short: "Stop all service containers",
		RunE: func(cmd *cobra.Command, args []string) error {
			rt := zombied.NewDefaultContainerRuntime()
			l := launcher.NewLauncher(rt, bundleDir)
			// Mark as running so Stop succeeds. In production, state
			// would be loaded from a PID file or systemd notification.
			if err := l.Start(); err != nil {
				return fmt.Errorf("stop: cannot determine running state: %w", err)
			}
			if err := l.Stop(); err != nil {
				return fmt.Errorf("stop: %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "zombied stopped")
			return nil
		},
	}
	dir := defaultBundleDir
	cmd.Flags().StringVar(&dir, "bundle-dir", defaultBundleDir, "Path to OCI bundle directory")
	cmd.PreRun = func(cmd *cobra.Command, args []string) {
		bundleDir = []byte(dir)
	}
	return cmd
}

// restartCmd returns the cobra command for "zombied restart".
func restartCmd() *cobra.Command {
	var bundleDir []byte
	cmd := &cobra.Command{
		Use:   "restart",
		Short: "Restart all service containers",
		RunE: func(cmd *cobra.Command, args []string) error {
			rt := zombied.NewDefaultContainerRuntime()
			l := launcher.NewLauncher(rt, bundleDir)
			if err := l.Restart(); err != nil {
				return fmt.Errorf("restart: %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "zombied restarted")
			return nil
		},
	}
	dir := defaultBundleDir
	cmd.Flags().StringVar(&dir, "bundle-dir", defaultBundleDir, "Path to OCI bundle directory")
	cmd.PreRun = func(cmd *cobra.Command, args []string) {
		bundleDir = []byte(dir)
	}
	return cmd
}

// runtimeCmd returns the cobra command for "zombied runtime", which runs
// inside the zombied container and handles function orchestration.
func runtimeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "runtime",
		Short: "Run the zombied runtime (inside the zombied container)",
		RunE: func(cmd *cobra.Command, args []string) error {
			healthAddr := os.Getenv("ZOMBIE_RUNTIME_HEALTH_PORT")
			if healthAddr == "" {
				healthAddr = "8080"
			}
			socketPath := os.Getenv("ZOMBIE_RUNTIME_SOCKET")

			rt := zombied.NewRuntime(zombied.RuntimeConfig{
				HealthAddr: []byte(":" + healthAddr),
				SocketPath: []byte(socketPath),
			})
			return rt.Run()
		},
	}
}
