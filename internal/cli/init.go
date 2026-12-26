package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var (
	ErrInitNoIP       = errors.New("init: IP address required")
	ErrInitRootUser   = errors.New("init: refusing to connect as root")
	ErrInitHarden     = errors.New("init: CIS hardening failed")
	ErrInitTimeSync   = errors.New("init: time sync installation failed")
	ErrInitSigningKey = errors.New("init: signing key creation failed")
	ErrInitClusterKey = errors.New("init: cluster key creation failed")
	ErrInitInstall    = errors.New("init: installation failed")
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

	// Detect OS and install time synchronization.
	osFamily, err := deps.TimeSync.DetectOS(deps.SSH)
	if err != nil {
		return fmt.Errorf("%w: detect OS: %v", ErrInitTimeSync, err)
	}
	if err := deps.TimeSync.Install(deps.SSH, osFamily); err != nil {
		return fmt.Errorf("%w: install: %v", ErrInitTimeSync, err)
	}

	// CIS Level 1 hardening.
	if err := deps.CIS.Harden(deps.SSH); err != nil {
		return fmt.Errorf("%w: %v", ErrInitHarden, err)
	}

	// Create signing key and save to operator's machine.
	signingKeyPEM, err := deps.SigningKey.CreateSigningKey()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInitSigningKey, err)
	}
	zombieDir := filepath.Join(os.Getenv("HOME"), ".zombie")
	if err := os.MkdirAll(zombieDir, 0o700); err != nil {
		return fmt.Errorf("%w: create ~/.zombie: %v", ErrInitInstall, err)
	}
	if err := os.WriteFile(filepath.Join(zombieDir, "signing-key.pem"), signingKeyPEM, 0o600); err != nil {
		return fmt.Errorf("%w: write signing key: %v", ErrInitInstall, err)
	}

	// Create cluster key and save to operator's machine.
	clusterKeyPEM, err := deps.SigningKey.CreateClusterKey()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInitClusterKey, err)
	}
	if err := os.WriteFile(filepath.Join(zombieDir, "cluster-key.pem"), clusterKeyPEM, 0o600); err != nil {
		return fmt.Errorf("%w: write cluster key: %v", ErrInitInstall, err)
	}

	// Create directories on the host.
	for _, dir := range []string{
		"/etc/zombie",
		"/var/lib/zombie/cfg",
		"/var/lib/zombie/hub",
		"/var/lib/zombie/logs",
		"/var/lib/zombie/stats",
		"/var/run/zombie",
	} {
		if _, err := deps.SSH.RunCommand([]byte("sudo mkdir -p " + dir)); err != nil {
			return fmt.Errorf("%w: mkdir %s: %v", ErrInitInstall, dir, err)
		}
	}

	// Write cluster config to the host.
	configYAML := fmt.Sprintf("cluster_addr: %s:9200\nhost_id: %s\n", string(ip), string(ip))
	if _, err := deps.SSH.RunCommand([]byte("sudo tee /etc/zombie/config.yaml <<'ZOMBIECFG'\n" + configYAML + "ZOMBIECFG")); err != nil {
		return fmt.Errorf("%w: write config: %v", ErrInitInstall, err)
	}

	// Install and start zombied via systemd.
	if err := deps.Systemd.InstallUnit(deps.SSH, []byte("zombied")); err != nil {
		return fmt.Errorf("%w: install systemd unit: %v", ErrInitInstall, err)
	}
	if err := deps.Systemd.EnableUnit(deps.SSH, []byte("zombied")); err != nil {
		return fmt.Errorf("%w: enable systemd unit: %v", ErrInitInstall, err)
	}
	if err := deps.Systemd.StartUnit(deps.SSH, []byte("zombied")); err != nil {
		return fmt.Errorf("%w: start zombied: %v", ErrInitInstall, err)
	}

	_, _ = fmt.Fprintf(deps.Stdout, "Cluster initialized on %s\n", string(ip))
	_, _ = fmt.Fprintf(deps.Stdout, "Signing key saved to %s/signing-key.pem\n", zombieDir)
	return nil
}
