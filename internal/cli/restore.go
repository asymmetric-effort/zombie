package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

var (
	ErrRestoreNoFile = errors.New("restore: input file required (-f)")
	ErrRestoreLock   = errors.New("restore: function lock failed")
	ErrRestoreGPG    = errors.New("restore: GPG operation failed")
	ErrRestoreSend   = errors.New("restore: send to server failed")
)

func newRestoreCmd(deps *Deps) *cobra.Command {
	var file string
	cmd := &cobra.Command{
		Use:   "restore",
		Short: "Restore a backup to the cluster",
		Long: `Function-locks the cluster, waits for drain, extracts the session
key via GPG (using a dummy message so the full backup is never decrypted
on the operator's machine), sends session key and encrypted data to the
server, which decrypts and re-encrypts with the new cluster's keys.
Unlocks on success; lock stays on failure.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRestore(deps, []byte(file))
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "backup file path")
	return cmd
}

func runRestore(deps *Deps, file []byte) error {
	if len(file) == 0 {
		return ErrRestoreNoFile
	}

	wasLocked, err := deps.Cluster.IsLocked()
	if err != nil {
		return fmt.Errorf("restore: check lock: %w", err)
	}
	_ = wasLocked

	if err := deps.Cluster.FunctionLock(); err != nil {
		return fmt.Errorf("%w: %v", ErrRestoreLock, err)
	}

	encryptedData := file
	sessionKey, err := deps.GPG.ExtractSessionKey(encryptedData)
	if err != nil {
		return fmt.Errorf("%w: extract session key: %v", ErrRestoreGPG, err)
	}

	if err := deps.Cluster.Restore(sessionKey, encryptedData); err != nil {
		deps.GPG.Zeroize(sessionKey)
		return fmt.Errorf("%w: %v", ErrRestoreSend, err)
	}

	deps.GPG.Zeroize(sessionKey)

	if err := deps.Cluster.FunctionUnlock(); err != nil {
		return fmt.Errorf("restore: function unlock: %w", err)
	}

	_, _ = fmt.Fprintln(deps.Stdout, "Restore complete.")
	return nil
}
