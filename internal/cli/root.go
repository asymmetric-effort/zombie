package cli

import (
	"io"

	"github.com/spf13/cobra"
)

// Deps holds the injected dependencies for all CLI commands.
type Deps struct {
	SSH        SSHClient
	CIS        CISHardener
	TimeSync   TimeSyncInstaller
	Cluster    ClusterClient
	GPG        GPGClient
	SigningKey SigningKeyManager
	Systemd    SystemdClient
	Lint       LintRunner
	Build      BuildRunner
	Test       TestRunner
	LocalEnv   LocalEnvManager
	YAML       YAMLParser
	Stdout     io.Writer
	Stderr     io.Writer
	Stdin      io.Reader
}

// NewRootCmd creates the root cobra command and registers all subcommands.
func NewRootCmd(deps *Deps) *cobra.Command {
	root := &cobra.Command{
		Use:   "zombie",
		Short: "Zombie CLI — serverless function execution environment",
		Long: `Zombie is an open-source serverless function execution environment.
The CLI builds, tests and deploys functions and manages the cluster.`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.AddCommand(newInitCmd(deps))
	root.AddCommand(newJoinCmd(deps))
	root.AddCommand(newPlanCmd(deps))
	root.AddCommand(newApplyCmd(deps))
	root.AddCommand(newLockCmd(deps))
	root.AddCommand(newUnlockCmd(deps))
	root.AddCommand(newFunctionCmd(deps))
	root.AddCommand(newSecretCmd(deps))
	root.AddCommand(newBackupCmd(deps))
	root.AddCommand(newRestoreCmd(deps))
	root.AddCommand(newDevCmd(deps))

	return root
}
