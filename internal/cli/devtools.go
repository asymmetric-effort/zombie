package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

var (
	ErrDevLint       = errors.New("dev lint: lint failed")
	ErrDevTest       = errors.New("dev test: tests failed")
	ErrDevLocalStart = errors.New("dev local start: failed")
	ErrDevLocalStop  = errors.New("dev local stop: failed")
	ErrDevLocalReset = errors.New("dev local reset: failed")
	ErrDevLocalLogs  = errors.New("dev local logs: failed")
)

func newDevCmd(deps *Deps) *cobra.Command {
	cmd := &cobra.Command{Use: "dev", Short: "Developer tools"}
	cmd.AddCommand(newDevLintCmd(deps))
	cmd.AddCommand(newDevBuildCmd(deps))
	cmd.AddCommand(newDevTestCmd(deps))
	cmd.AddCommand(newDevLocalCmd(deps))
	return cmd
}

func newDevLintCmd(deps *Deps) *cobra.Command {
	return &cobra.Command{
		Use: "lint", Short: "Check zombie.yaml and the function code", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runDevLint(deps) },
	}
}

func newDevTestCmd(deps *Deps) *cobra.Command {
	return &cobra.Command{
		Use: "test", Short: "Run the unit and end-to-end tests", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runDevTest(deps) },
	}
}

func newDevLocalCmd(deps *Deps) *cobra.Command {
	cmd := &cobra.Command{Use: "local", Short: "Manage the local development environment"}
	cmd.AddCommand(newDevLocalStartCmd(deps))
	cmd.AddCommand(newDevLocalStopCmd(deps))
	cmd.AddCommand(newDevLocalResetCmd(deps))
	cmd.AddCommand(newDevLocalLogsCmd(deps))
	return cmd
}

func newDevLocalStartCmd(deps *Deps) *cobra.Command {
	return &cobra.Command{
		Use: "start", Short: "Start the local environment", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runDevLocalStart(deps) },
	}
}

func newDevLocalStopCmd(deps *Deps) *cobra.Command {
	return &cobra.Command{
		Use: "stop", Short: "Stop the local environment, keep its state", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runDevLocalStop(deps) },
	}
}

func newDevLocalResetCmd(deps *Deps) *cobra.Command {
	return &cobra.Command{
		Use: "reset", Short: "Return it to factory defaults", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runDevLocalReset(deps) },
	}
}

func newDevLocalLogsCmd(deps *Deps) *cobra.Command {
	var follow bool
	cmd := &cobra.Command{
		Use: "logs", Short: "Show the logs", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runDevLocalLogs(deps, follow) },
	}
	cmd.Flags().BoolVarP(&follow, "follow", "f", false, "follow and stream new records")
	return cmd
}

func runDevLint(deps *Deps) error {
	_, _ = fmt.Fprintln(deps.Stdout, "Running lint...")
	if err := deps.Lint.Run(); err != nil {
		return fmt.Errorf("%w: %v", ErrDevLint, err)
	}
	_, _ = fmt.Fprintln(deps.Stdout, "Lint passed.")
	return nil
}

func runDevTest(deps *Deps) error {
	_, _ = fmt.Fprintln(deps.Stdout, "Running unit tests...")
	if err := deps.Test.RunUnit(); err != nil {
		return fmt.Errorf("%w: unit: %v", ErrDevTest, err)
	}
	_, _ = fmt.Fprintln(deps.Stdout, "Running end-to-end tests...")
	if err := deps.Test.RunE2E(); err != nil {
		return fmt.Errorf("%w: e2e: %v", ErrDevTest, err)
	}
	_, _ = fmt.Fprintln(deps.Stdout, "All tests passed.")
	return nil
}

func runDevLocalStart(deps *Deps) error {
	_, _ = fmt.Fprintln(deps.Stdout, "Starting local environment...")
	if err := deps.LocalEnv.Start(); err != nil {
		return fmt.Errorf("%w: %v", ErrDevLocalStart, err)
	}
	_, _ = fmt.Fprintln(deps.Stdout, "Local environment started.")
	return nil
}

func runDevLocalStop(deps *Deps) error {
	_, _ = fmt.Fprintln(deps.Stdout, "Stopping local environment...")
	if err := deps.LocalEnv.Stop(); err != nil {
		return fmt.Errorf("%w: %v", ErrDevLocalStop, err)
	}
	_, _ = fmt.Fprintln(deps.Stdout, "Local environment stopped.")
	return nil
}

func runDevLocalReset(deps *Deps) error {
	_, _ = fmt.Fprintln(deps.Stdout, "Resetting local environment...")
	if err := deps.LocalEnv.Reset(); err != nil {
		return fmt.Errorf("%w: %v", ErrDevLocalReset, err)
	}
	_, _ = fmt.Fprintln(deps.Stdout, "Local environment reset to factory defaults.")
	return nil
}

func runDevLocalLogs(deps *Deps, follow bool) error {
	if err := deps.LocalEnv.Logs(follow, deps.Stdout); err != nil {
		return fmt.Errorf("%w: %v", ErrDevLocalLogs, err)
	}
	return nil
}
