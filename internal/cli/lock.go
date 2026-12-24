package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

var (
	ErrLockFailed           = errors.New("lock: failed to acquire operator lock")
	ErrUnlockFailed         = errors.New("unlock: failed to release operator lock")
	ErrFunctionLockFailed   = errors.New("function lock: failed to acquire function lock")
	ErrFunctionUnlockFailed = errors.New("function unlock: failed to release function lock")
)

func newLockCmd(deps *Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "lock",
		Short: "Refuse all configuration changes",
		Long:  `Acquires the operator lock, which prevents all configuration changes.`,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLock(deps)
		},
	}
}

func newUnlockCmd(deps *Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "unlock",
		Short: "Allow configuration changes again",
		Long:  `Releases the operator lock, allowing configuration changes.`,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runUnlock(deps)
		},
	}
}

func newFunctionCmd(deps *Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "function",
		Short: "Function lock and unlock",
	}
	cmd.AddCommand(newFunctionLockCmd(deps))
	cmd.AddCommand(newFunctionUnlockCmd(deps))
	return cmd
}

func newFunctionLockCmd(deps *Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "lock",
		Short: "Lock the cluster and stop functions from starting",
		Long:  `Acquires the function lock, drains running functions, and prevents new ones from starting.`,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFunctionLock(deps)
		},
	}
}

func newFunctionUnlockCmd(deps *Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "unlock",
		Short: "Unlock the cluster and let functions start again",
		Long:  `Releases the function lock, allowing functions to start.`,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFunctionUnlock(deps)
		},
	}
}

func runLock(deps *Deps) error {
	if err := deps.Cluster.Lock(); err != nil {
		return fmt.Errorf("%w: %v", ErrLockFailed, err)
	}
	_, _ = fmt.Fprintln(deps.Stdout, "Operator lock acquired.")
	return nil
}

func runUnlock(deps *Deps) error {
	if err := deps.Cluster.Unlock(); err != nil {
		return fmt.Errorf("%w: %v", ErrUnlockFailed, err)
	}
	_, _ = fmt.Fprintln(deps.Stdout, "Operator lock released.")
	return nil
}

func runFunctionLock(deps *Deps) error {
	if err := deps.Cluster.FunctionLock(); err != nil {
		return fmt.Errorf("%w: %v", ErrFunctionLockFailed, err)
	}
	_, _ = fmt.Fprintln(deps.Stdout, "Function lock acquired. Functions are draining.")
	return nil
}

func runFunctionUnlock(deps *Deps) error {
	if err := deps.Cluster.FunctionUnlock(); err != nil {
		return fmt.Errorf("%w: %v", ErrFunctionUnlockFailed, err)
	}
	_, _ = fmt.Fprintln(deps.Stdout, "Function lock released. Functions can start.")
	return nil
}
