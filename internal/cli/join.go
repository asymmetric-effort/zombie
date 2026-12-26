package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

const CertValidityDays = 3650
const RequiredServiceCount = 7

var (
	ErrJoinNoIP           = errors.New("join: IP address required")
	ErrJoinRootUser       = errors.New("join: refusing to connect as root")
	ErrJoinHarden         = errors.New("join: CIS hardening failed")
	ErrJoinTimeSync       = errors.New("join: time sync installation failed")
	ErrJoinTimeSyncVerify = errors.New("join: host clock not synchronized with NTP")
	ErrJoinCgroupV2       = errors.New("join: host does not support cgroup v2")
	ErrJoinUserNS         = errors.New("join: host does not support user namespaces")
	ErrJoinCert           = errors.New("join: certificate operation failed")
	ErrJoinSystemd        = errors.New("join: systemd operation failed")
	ErrJoinHealth         = errors.New("join: health check failed")
	ErrJoinCluster        = errors.New("join: cluster join failed")
)

func newJoinCmd(deps *Deps) *cobra.Command {
	var fingerprint string
	var sshUser string
	cmd := &cobra.Command{
		Use:   "join <ip>",
		Short: "Add a host to the cluster",
		Long: `Hardens the host to CIS Level 1, installs time synchronization,
uploads the mTLS certificate, starts zombied under systemd, and runs
health checks. Fails if cgroup v2, user namespaces, or NTP are missing.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runJoin(deps, []byte(args[0]), []byte(sshUser), []byte(fingerprint))
		},
	}
	cmd.Flags().StringVar(&fingerprint, "fingerprint", "", "expected SSH fingerprint")
	cmd.Flags().StringVar(&sshUser, "ssh-user", "", "SSH user for host connection")
	return cmd
}

func runJoin(deps *Deps, ip []byte, user []byte, fingerprint []byte) error {
	if len(ip) == 0 {
		return ErrJoinNoIP
	}
	if string(user) == "root" {
		return ErrJoinRootUser
	}
	if err := deps.SSH.Connect(ip, user, fingerprint); err != nil {
		return fmt.Errorf("join: SSH connect: %w", err)
	}
	defer deps.SSH.Close()

	osFamily, err := deps.TimeSync.DetectOS(deps.SSH)
	if err != nil {
		return fmt.Errorf("%w: detect OS: %v", ErrJoinTimeSync, err)
	}
	if err := deps.TimeSync.Install(deps.SSH, osFamily); err != nil {
		return fmt.Errorf("%w: install: %v", ErrJoinTimeSync, err)
	}
	synced, err := deps.TimeSync.Verify(deps.SSH)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrJoinTimeSyncVerify, err)
	}
	if !synced {
		return ErrJoinTimeSyncVerify
	}
	if err := deps.CIS.Harden(deps.SSH); err != nil {
		return fmt.Errorf("%w: %v", ErrJoinHarden, err)
	}

	cgroupOut, err := deps.SSH.RunCommand([]byte("test -f /sys/fs/cgroup/cgroup.controllers && echo ok"))
	if err != nil || string(cgroupOut) != "ok" {
		return ErrJoinCgroupV2
	}
	usernsOut, err := deps.SSH.RunCommand([]byte("cat /proc/sys/user/max_user_namespaces"))
	if err != nil || string(usernsOut) == "0" {
		return ErrJoinUserNS
	}

	certData, err := deps.SigningKey.SignCertificate(ip, CertValidityDays)
	if err != nil {
		return fmt.Errorf("%w: sign: %v", ErrJoinCert, err)
	}
	// Write cert to a temp file, upload it, then delete the temp file.
	tmpFile, err := os.CreateTemp("", "zombie-cert-*.pem")
	if err != nil {
		return fmt.Errorf("%w: create temp: %v", ErrJoinCert, err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)
	if _, err := tmpFile.Write(certData); err != nil {
		tmpFile.Close()
		return fmt.Errorf("%w: write temp: %v", ErrJoinCert, err)
	}
	tmpFile.Close()
	if err := deps.SSH.Upload([]byte(tmpPath), []byte("/etc/zombie/cert.pem")); err != nil {
		return fmt.Errorf("%w: upload: %v", ErrJoinCert, err)
	}
	if err := deps.Systemd.EnableUnit(deps.SSH, []byte("zombied")); err != nil {
		return fmt.Errorf("%w: enable: %v", ErrJoinSystemd, err)
	}
	if err := deps.Systemd.StartUnit(deps.SSH, []byte("zombied")); err != nil {
		return fmt.Errorf("%w: start: %v", ErrJoinSystemd, err)
	}
	if err := deps.Cluster.JoinHost(ip, certData); err != nil {
		return fmt.Errorf("%w: %v", ErrJoinCluster, err)
	}

	healthResults, err := deps.Cluster.GetHealthStatus(ip)
	if err != nil {
		return fmt.Errorf("%w: get status: %v", ErrJoinHealth, err)
	}
	if len(healthResults) < RequiredServiceCount {
		return fmt.Errorf("%w: expected %d services, got %d",
			ErrJoinHealth, RequiredServiceCount, len(healthResults))
	}
	for _, h := range healthResults {
		if !h.Healthy {
			return fmt.Errorf("%w: service %s unhealthy: %s",
				ErrJoinHealth, string(h.Name), string(h.Message))
		}
	}

	_, _ = fmt.Fprintln(deps.Stdout, "Your host has been bitten by a zombie.")
	return nil
}
