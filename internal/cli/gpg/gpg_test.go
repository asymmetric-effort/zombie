package gpg

import (
	"bytes"
	"errors"
	"os/exec"
	"testing"
)

func TestNewNotFound(t *testing.T) {
	orig := lookPath
	defer func() { lookPath = orig }()
	lookPath = func(string) (string, error) { return "", errors.New("not found") }
	if _, err := New(); !errors.Is(err, ErrGPGNotFound) {
		t.Errorf("expected ErrGPGNotFound, got %v", err)
	}
}

func TestNewSuccess(t *testing.T) {
	orig := lookPath
	defer func() { lookPath = orig }()
	lookPath = func(string) (string, error) { return "/usr/bin/gpg", nil }
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if string(c.gpgPath) != "/usr/bin/gpg" {
		t.Errorf("unexpected path: %s", c.gpgPath)
	}
}

func TestNewWithPath(t *testing.T) {
	c := NewWithPath([]byte("/usr/local/bin/gpg"))
	if string(c.gpgPath) != "/usr/local/bin/gpg" {
		t.Errorf("unexpected path: %s", c.gpgPath)
	}
}

func TestExportPublicKeyEmptyID(t *testing.T) {
	c := NewWithPath([]byte("gpg"))
	if _, err := c.ExportPublicKey(nil); !errors.Is(err, ErrEmptyKeyID) {
		t.Errorf("expected ErrEmptyKeyID, got %v", err)
	}
}

func TestExportPublicKeyFails(t *testing.T) {
	orig := newCommand
	defer func() { newCommand = orig }()
	newCommand = func(string, ...string) *exec.Cmd { return exec.Command("false") }
	c := NewWithPath([]byte("gpg"))
	if _, err := c.ExportPublicKey([]byte("DEAD")); err == nil {
		t.Error("expected error")
	}
}

func TestExportPublicKeyNoOutput(t *testing.T) {
	orig := newCommand
	defer func() { newCommand = orig }()
	newCommand = func(string, ...string) *exec.Cmd { return exec.Command("true") }
	c := NewWithPath([]byte("gpg"))
	if _, err := c.ExportPublicKey([]byte("DEAD")); err == nil {
		t.Error("expected error")
	}
}

func TestExportPublicKeySuccess(t *testing.T) {
	orig := newCommand
	defer func() { newCommand = orig }()
	newCommand = func(string, ...string) *exec.Cmd {
		return exec.Command("echo", "-----BEGIN PGP PUBLIC KEY BLOCK-----")
	}
	c := NewWithPath([]byte("gpg"))
	out, err := c.ExportPublicKey([]byte("DEAD"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte("BEGIN PGP")) {
		t.Errorf("unexpected: %s", out)
	}
}

func TestExtractSessionKeyEmptyData(t *testing.T) {
	c := NewWithPath([]byte("gpg"))
	if _, err := c.ExtractSessionKey(nil); !errors.Is(err, ErrEmptyData) {
		t.Errorf("expected ErrEmptyData, got %v", err)
	}
}

func TestExtractSessionKeyFails(t *testing.T) {
	orig := newCommand
	defer func() { newCommand = orig }()
	newCommand = func(string, ...string) *exec.Cmd { return exec.Command("false") }
	c := NewWithPath([]byte("gpg"))
	if _, err := c.ExtractSessionKey([]byte("data")); !errors.Is(err, ErrSessionKeyExtractFailed) {
		t.Errorf("expected ErrSessionKeyExtractFailed, got %v", err)
	}
}

func TestZeroize(t *testing.T) {
	c := NewWithPath([]byte("gpg"))
	data := []byte{1, 2, 3, 4, 5}
	c.Zeroize(data)
	for i, b := range data {
		if b != 0 {
			t.Errorf("byte %d not zeroed: %d", i, b)
		}
	}
}

func TestZeroizeEmpty(t *testing.T) {
	c := NewWithPath([]byte("gpg"))
	c.Zeroize([]byte{})
}

func TestExtractSessionKeyLine(t *testing.T) {
	for _, tt := range []struct {
		name   string
		input  []byte
		expect []byte
	}{
		{"valid", []byte("gpg: session key: '9:ABCDEF'\n"), []byte("9:ABCDEF")},
		{"no prefix", []byte("other"), nil},
		{"no close", []byte("gpg: session key: 'ABC"), nil},
		{"empty", []byte("gpg: session key: ''"), []byte{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := extractSessionKeyLine(tt.input)
			if !bytes.Equal(got, tt.expect) {
				t.Errorf("got %q, want %q", got, tt.expect)
			}
		})
	}
}
