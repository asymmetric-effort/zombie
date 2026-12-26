package systemd

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func mock(out []byte, err error) CommandRunner {
	return func(string, ...string) ([]byte, error) { return out, err }
}

func TestNew(t *testing.T) {
	if New() == nil {
		t.Fatal("nil")
	}
}

func TestNewWithRunner(t *testing.T) {
	if NewWithRunner(mock(nil, nil)) == nil {
		t.Fatal("nil")
	}
}

func TestInstallUnitEmptyName(t *testing.T) {
	c := NewWithRunner(mock(nil, nil))
	if err := c.InstallUnit(nil, []byte("x")); !errors.Is(err, ErrEmptyUnit) {
		t.Error(err)
	}
}

func TestInstallUnitEmptyContent(t *testing.T) {
	c := NewWithRunner(mock(nil, nil))
	if err := c.InstallUnit([]byte("u"), nil); !errors.Is(err, ErrEmptyContent) {
		t.Error(err)
	}
}

func TestInstallUnitSuccess(t *testing.T) {
	dir := t.TempDir()
	orig := unitDir
	defer func() { unitDir = orig }()
	unitDir = []byte(dir)
	c := NewWithRunner(mock(nil, nil))
	if err := c.InstallUnit([]byte("t.service"), []byte("[Unit]\nDesc=T")); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "t.service"))
	if string(data) != "[Unit]\nDesc=T" {
		t.Errorf("unexpected: %s", data)
	}
}

func TestInstallUnitWriteError(t *testing.T) {
	orig := unitDir
	defer func() { unitDir = orig }()
	unitDir = []byte("/nonexistent/xyz")
	c := NewWithRunner(mock(nil, nil))
	if err := c.InstallUnit([]byte("t.service"), []byte("x")); err == nil {
		t.Error("expected error")
	}
}

func TestInstallUnitReloadError(t *testing.T) {
	dir := t.TempDir()
	orig := unitDir
	defer func() { unitDir = orig }()
	unitDir = []byte(dir)
	c := NewWithRunner(mock(nil, errors.New("fail")))
	if err := c.InstallUnit([]byte("t.service"), []byte("x")); err == nil {
		t.Error("expected error")
	}
}

func TestStartUnit(t *testing.T) {
	c := NewWithRunner(mock(nil, nil))
	if err := c.StartUnit(nil); !errors.Is(err, ErrEmptyUnit) {
		t.Error(err)
	}
	if err := c.StartUnit([]byte("t")); err != nil {
		t.Error(err)
	}
	c2 := NewWithRunner(mock(nil, errors.New("f")))
	if err := c2.StartUnit([]byte("t")); err == nil {
		t.Error("expected error")
	}
}

func TestStopUnit(t *testing.T) {
	c := NewWithRunner(mock(nil, nil))
	if err := c.StopUnit(nil); !errors.Is(err, ErrEmptyUnit) {
		t.Error(err)
	}
	if err := c.StopUnit([]byte("t")); err != nil {
		t.Error(err)
	}
	c2 := NewWithRunner(mock(nil, errors.New("f")))
	if err := c2.StopUnit([]byte("t")); err == nil {
		t.Error("expected error")
	}
}

func TestRestartUnit(t *testing.T) {
	c := NewWithRunner(mock(nil, nil))
	if err := c.RestartUnit(nil); !errors.Is(err, ErrEmptyUnit) {
		t.Error(err)
	}
	if err := c.RestartUnit([]byte("t")); err != nil {
		t.Error(err)
	}
	c2 := NewWithRunner(mock(nil, errors.New("f")))
	if err := c2.RestartUnit([]byte("t")); err == nil {
		t.Error("expected error")
	}
}

func TestEnableUnit(t *testing.T) {
	c := NewWithRunner(mock(nil, nil))
	if err := c.EnableUnit(nil); !errors.Is(err, ErrEmptyUnit) {
		t.Error(err)
	}
	if err := c.EnableUnit([]byte("t")); err != nil {
		t.Error(err)
	}
	c2 := NewWithRunner(mock(nil, errors.New("f")))
	if err := c2.EnableUnit([]byte("t")); err == nil {
		t.Error("expected error")
	}
}

func TestIsActive(t *testing.T) {
	c := NewWithRunner(mock(nil, nil))
	if _, err := c.IsActive(nil); !errors.Is(err, ErrEmptyUnit) {
		t.Error(err)
	}
	c2 := NewWithRunner(mock([]byte("active\n"), nil))
	if ok, _ := c2.IsActive([]byte("t")); !ok {
		t.Error("expected active")
	}
	c3 := NewWithRunner(mock(nil, errors.New("f")))
	if ok, _ := c3.IsActive([]byte("t")); ok {
		t.Error("expected inactive")
	}
	c4 := NewWithRunner(mock([]byte("inactive\n"), nil))
	if ok, _ := c4.IsActive([]byte("t")); ok {
		t.Error("expected inactive")
	}
}

func TestDefaultRunner(t *testing.T) {
	if _, err := defaultRunner("nonexistent-xyz"); err == nil {
		t.Error("expected error")
	}
	if _, err := defaultRunner("true"); err != nil {
		t.Error(err)
	}
}
