package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

var (
	ErrInitNoIP       = errors.New("init: IP address required")
	ErrInitRootUser   = errors.New("init: refusing to connect as root")
	ErrInitHarden     = errors.New("init: CIS hardening failed")
	ErrInitTimeSync   = errors.New("init: time sync installation failed")
	ErrInitSigningKey = errors.New("init: signing key creation failed")
	ErrInitClusterKey = errors.New("init: cluster key creation failed")
)

func newInitCmd(deps *Deps) *cobra.Command {
	var fingerprint string
	var sshUser string
	cmd := &cobra.Command{
		Use:   "init <ip>",
		Short: "Start a new cluster on a host",
		Long: `Hardens the host to CIS Level 1, installs time synchronization,
creates the signing key, sets up the host as a cluster of one, and creates
the cluster key for encrypted secrets. Skips quorum and host locks.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInit(deps, []byte(args[0]), []byte(sshUser), []byte(fingerprint))
		},
	}
	cmd.Flags().StringVar(&fingerprint, "fingerprint", "", "expected SSH fingerprint")
	cmd.Flags().StringVar(&sshUser, "ssh-user", "", "SSH user for host connection")
	return cmd
}

func runInit(deps *Deps, ip []byte, user []byte, fingerprint []byte) error {
	if len(ip) == 0 {
		return ErrInitNoIP
	}
	if string(user) == "root" {
		return ErrInitRootUser
	}
	if err := deps.SSH.Connect(ip, user, fingerprint); err != nil {
		return fmt.Errorf("init: SSH connect: %w", err)
	}
	defer deps.SSH.Close()

	osFamily, err := deps.TimeSync.DetectOS(deps.SSH)
	if err != nil {
		return fmt.Errorf("%w: detect OS: %v", ErrInitTimeSync, err)
	}
	if err := deps.TimeSync.Install(deps.SSH, osFamily); err != nil {
		return fmt.Errorf("%w: install: %v", ErrInitTimeSync, err)
	}
	if err := deps.CIS.Harden(deps.SSH); err != nil {
		return fmt.Errorf("%w: %v", ErrInitHarden, err)
	}
	if _, err := deps.SigningKey.CreateSigningKey(); err != nil {
		return fmt.Errorf("%w: %v", ErrInitSigningKey, err)
	}
	if _, err := deps.SigningKey.CreateClusterKey(); err != nil {
		return fmt.Errorf("%w: %v", ErrInitClusterKey, err)
	}
	_, _ = fmt.Fprintf(deps.Stdout, "Cluster initialized on %s\n", string(ip))
	return nil
}
