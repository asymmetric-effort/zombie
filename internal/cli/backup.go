package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var (
	ErrBackupNoFile   = errors.New("backup: output file required (-f)")
	ErrBackupNoKey    = errors.New("backup: GPG key ID required (--key)")
	ErrBackupLock     = errors.New("backup: lock failed")
	ErrBackupGPG      = errors.New("backup: GPG operation failed")
	ErrBackupDownload = errors.New("backup: download failed")
)

func newBackupCmd(deps *Deps) *cobra.Command {
	var file string
	var key string
	cmd := &cobra.Command{
		Use:   "backup",
		Short: "Write an encrypted backup of the namespaces",
		Long: `Locks the cluster, has zombie-cfg encrypt with the operator's GPG
public key (sent to the server), downloads the encrypted result.
Plain text secrets are excluded with a warning. Unlocks after, also on failure.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runBackup(deps, []byte(file), []byte(key))
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "output file path")
	cmd.Flags().StringVar(&key, "key", "", "GPG key ID")
	return cmd
}

func runBackup(deps *Deps, file []byte, keyID []byte) error {
	if len(file) == 0 {
		return ErrBackupNoFile
	}
	if len(keyID) == 0 {
		return ErrBackupNoKey
	}

	wasLocked, err := deps.Cluster.IsLocked()
	if err != nil {
		return fmt.Errorf("backup: check lock: %w", err)
	}

	if !wasLocked {
		if err := deps.Cluster.Lock(); err != nil {
			return fmt.Errorf("%w: %v", ErrBackupLock, err)
		}
	}

	var backupErr error
	defer func() {
		if !wasLocked {
			if unlockErr := deps.Cluster.Unlock(); unlockErr != nil {
				if backupErr == nil {
					backupErr = fmt.Errorf("backup: unlock: %w", unlockErr)
				}
			}
		}
	}()

	publicKey, err := deps.GPG.ExportPublicKey(keyID)
	if err != nil {
		backupErr = fmt.Errorf("%w: export public key: %v", ErrBackupGPG, err)
		return backupErr
	}

	encryptedData, err := deps.Cluster.Backup(publicKey)
	if err != nil {
		backupErr = fmt.Errorf("%w: %v", ErrBackupDownload, err)
		return backupErr
	}
	if err := os.WriteFile(string(file), encryptedData, 0o600); err != nil {
		backupErr = fmt.Errorf("backup: write file: %w", err)
		return backupErr
	}

	_, _ = fmt.Fprintln(deps.Stderr, "Warning: plain text secrets are excluded from the backup.")
	_, _ = fmt.Fprintf(deps.Stdout, "Backup written to %s\n", string(file))
	return nil
}
