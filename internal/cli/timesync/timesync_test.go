package timesync

import (
	"bytes"
	"errors"
	"testing"
)

type mockSSH struct {
	runCommands [][]byte
	runFunc     func(cmd []byte) ([]byte, error)
	runOutput   []byte
	runErr      error
}

func (m *mockSSH) Connect(host []byte, user []byte, fingerprint []byte) error { return nil }
func (m *mockSSH) RunCommand(cmd []byte) ([]byte, error) {
	m.runCommands = append(m.runCommands, append([]byte(nil), cmd...))
	if m.runFunc != nil {
		return m.runFunc(cmd)
	}
	return m.runOutput, m.runErr
}
func (m *mockSSH) Upload(localPath []byte, remotePath []byte) error { return nil }
func (m *mockSSH) Close() error                                     { return nil }

func TestNew(t *testing.T) {
	ins := New()
	if ins == nil {
		t.Fatal("New returned nil")
	}
}

func TestDetectOSRHEL(t *testing.T) {
	m := &mockSSH{runOutput: []byte("rhel\n")}
	ins := New()
	os, err := ins.DetectOS(m)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !bytes.Equal(os, OSFamilyRHEL) {
		t.Errorf("expected rhel, got %s", os)
	}
}

func TestDetectOSDebian(t *testing.T) {
	m := &mockSSH{runOutput: []byte("debian\n")}
	ins := New()
	os, err := ins.DetectOS(m)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !bytes.Equal(os, OSFamilyDebian) {
		t.Errorf("expected debian, got %s", os)
	}
}

func TestDetectOSUnknown(t *testing.T) {
	m := &mockSSH{runOutput: []byte("unknown\n")}
	ins := New()
	_, err := ins.DetectOS(m)
	if !errors.Is(err, ErrUnknownOS) {
		t.Errorf("expected ErrUnknownOS, got %v", err)
	}
}

func TestDetectOSError(t *testing.T) {
	m := &mockSSH{runErr: errors.New("ssh failed")}
	ins := New()
	_, err := ins.DetectOS(m)
	if err == nil {
		t.Error("expected error")
	}
}

func TestInstallRHEL(t *testing.T) {
	m := &mockSSH{}
	ins := New()
	err := ins.Install(m, OSFamilyRHEL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(m.runCommands) != 3 {
		t.Errorf("expected 3 commands, got %d", len(m.runCommands))
	}
}

func TestInstallDebian(t *testing.T) {
	m := &mockSSH{}
	ins := New()
	err := ins.Install(m, OSFamilyDebian)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(m.runCommands) != 4 {
		t.Errorf("expected 4 commands, got %d", len(m.runCommands))
	}
}

func TestInstallUnknownOS(t *testing.T) {
	m := &mockSSH{}
	ins := New()
	err := ins.Install(m, []byte("freebsd"))
	if !errors.Is(err, ErrUnknownOS) {
		t.Errorf("expected ErrUnknownOS, got %v", err)
	}
}

func TestInstallRHELError(t *testing.T) {
	m := &mockSSH{runErr: errors.New("install failed")}
	ins := New()
	err := ins.Install(m, OSFamilyRHEL)
	if err == nil {
		t.Error("expected error")
	}
}

func TestInstallDebianError(t *testing.T) {
	m := &mockSSH{runErr: errors.New("install failed")}
	ins := New()
	err := ins.Install(m, OSFamilyDebian)
	if err == nil {
		t.Error("expected error")
	}
}

func TestVerifySynced(t *testing.T) {
	m := &mockSSH{runOutput: []byte("yes\n")}
	ins := New()
	ok, err := ins.Verify(m)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("expected synced")
	}
}

func TestVerifyNotSynced(t *testing.T) {
	m := &mockSSH{runOutput: []byte("no\n")}
	ins := New()
	ok, err := ins.Verify(m)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected not synced")
	}
}

func TestVerifyFallbackChrony(t *testing.T) {
	m := &mockSSH{
		runFunc: func(cmd []byte) ([]byte, error) {
			s := string(cmd)
			if s == "timedatectl show --property=NTPSynchronized --value" {
				return nil, errors.New("not available")
			}
			if s == "chronyc tracking" {
				return []byte("Reference ID    : 1.2.3.4\nLeap status     : Normal\n"), nil
			}
			return nil, errors.New("not available")
		},
	}
	ins := New()
	ok, err := ins.Verify(m)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("expected synced via chrony")
	}
}

func TestVerifyFallbackNTP(t *testing.T) {
	m := &mockSSH{
		runFunc: func(cmd []byte) ([]byte, error) {
			s := string(cmd)
			if s == "timedatectl show --property=NTPSynchronized --value" {
				return nil, errors.New("not available")
			}
			if s == "chronyc tracking" {
				return nil, errors.New("not available")
			}
			if s == "ntpq -p" {
				return []byte("*pool.ntp.org  .GPS.  1 u  64  128  377"), nil
			}
			return nil, errors.New("not available")
		},
	}
	ins := New()
	ok, err := ins.Verify(m)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("expected synced via ntpq")
	}
}

func TestVerifyAllFail(t *testing.T) {
	m := &mockSSH{
		runFunc: func(cmd []byte) ([]byte, error) {
			return nil, errors.New("not available")
		},
	}
	ins := New()
	ok, err := ins.Verify(m)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected not synced when all checks fail")
	}
}

func TestOSFamilyConstants(t *testing.T) {
	if !bytes.Equal(OSFamilyRHEL, []byte("rhel")) {
		t.Error("unexpected RHEL value")
	}
	if !bytes.Equal(OSFamilyDebian, []byte("debian")) {
		t.Error("unexpected Debian value")
	}
}
