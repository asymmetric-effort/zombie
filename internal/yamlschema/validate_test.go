package yamlschema

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestValidateFullValid verifies a complete valid zombie.yaml passes.
func TestValidateFullValid(t *testing.T) {
	dir := t.TempDir()
	for _, fn := range []struct{ dir, entry string }{
		{"functions/create-order", "CreateOrder"},
		{"functions/send-receipt", "SendReceipt"},
		{"functions/nightly-report", "NightlyReport"},
	} {
		srcDir := filepath.Join(dir, fn.dir)
		if err := os.MkdirAll(srcDir, 0o755); err != nil {
			t.Fatal(err)
		}
		code := "package myfunc\n\nfunc " + fn.entry + "() error {\n\treturn nil\n}\n"
		if err := os.WriteFile(filepath.Join(srcDir, "main.go"), []byte(code), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	orig := GoVetRunner
	defer func() { GoVetRunner = orig }()
	GoVetRunner = func(d string) ([]byte, error) { return nil, nil }

	input := "version: 1\n\nplatform:\n  zombie_version: 1.0.0\n  hosts:\n    - ip: 192.0.2.11\n      ssh_user: zombie\n    - ip: 192.0.2.12\n      ssh_user: zombie\n      available: false\n  services:\n    zombied:\n      drain_timeout: 10m\n      max_runtime: 3600\n    zombie-edge:\n      tls:\n        method: letsencrypt\n\nfunctions:\n  - name: createOrder\n    source: ./functions/create-order\n    entry_point: CreateOrder\n    max_runtime: 10\n    resources:\n      memory: 128MiB\n      cpu: 0.5\n      max_replicas: 50\n    ingress:\n      external:\n        - protocol: https\n          bind: orders.example.com\n          rate_limit: 100\n    egress:\n      endpoints:\n        - sendReceipt\n    retries:\n      count: 1\n      delay: 2s\n\n  - name: sendReceipt\n    source: ./functions/send-receipt\n    entry_point: SendReceipt\n    max_runtime: 15\n    resources:\n      memory: 64MiB\n      cpu: 0.25\n      max_replicas: 50\n    ingress:\n      endpoints:\n        - createOrder\n    egress:\n      external:\n        - destination: api.mail.example.com\n          protocol: https\n          port: 443\n    secrets:\n      - mailApiKey\n\n  - name: nightlyReport\n    source: ./functions/nightly-report\n    entry_point: NightlyReport\n    max_runtime: 1800\n    resources:\n      memory: 512MiB\n      cpu: 1\n      max_replicas: 1\n    ingress: disabled\n    egress:\n      external:\n        - destination: db.example.com\n          protocol: tcp\n          port: 5432\n    secrets:\n      - dbPassword\n    schedule:\n      cron: \"0 2 * * *\"\n      retries:\n        enabled: true\n        count: 2\n        interval: 5m\n"

	err := Validate([]byte(input), dir)
	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
}

// TestValidateParseError verifies parse errors are returned.
func TestValidateParseError(t *testing.T) {
	if Validate([]byte{}, "/tmp") == nil {
		t.Error("expected error")
	}
}

// TestValidateWithFailures verifies validation failures are returned.
func TestValidateWithFailures(t *testing.T) {
	input := "version: 1\n\nplatform:\n  zombie_version: 1.0.0\n  hosts:\n    - ip: 192.0.2.11\n      available: false\n\nfunctions:\n  - name: Create_Order\n    source: /nonexistent\n    entry_point: Run\n    resources:\n      memory: 128MiB\n      cpu: 0.5\n      max_replicas: 50\n    ingress:\n      external:\n        - protocol: https\n          bind: orders.example.com\n    egress:\n      endpoints:\n        - sendReceipt\n"
	err := Validate([]byte(input), "/tmp")
	if err == nil {
		t.Error("expected error")
	}
	ve, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}
	hasName := false
	hasHost := false
	for _, f := range ve.Failures {
		if strings.Contains(f.Message, "camelCase") {
			hasName = true
		}
		if strings.Contains(f.Message, "available") {
			hasHost = true
		}
	}
	if !hasName {
		t.Error("expected camelCase failure")
	}
	if !hasHost {
		t.Error("expected host availability failure")
	}
}

// TestValidateDuplicateNetwork verifies network validation.
func TestValidateDuplicateNetwork(t *testing.T) {
	dir := t.TempDir()
	srcDir := filepath.Join(dir, "fn")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "main.go"), []byte("package fn\n\nfunc Run() error { return nil }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	orig := GoVetRunner
	defer func() { GoVetRunner = orig }()
	GoVetRunner = func(d string) ([]byte, error) { return nil, nil }

	input := "version: 1\n\nplatform:\n  zombie_version: 1.0.0\n  hosts:\n    - ip: 192.0.2.11\n      ssh_user: zombie\n  services:\n    zombie-edge:\n      tls:\n        method: letsencrypt\n\nfunctions:\n  - name: foo\n    source: ./fn\n    entry_point: Run\n    resources:\n      memory: 128MiB\n      cpu: 0.5\n      max_replicas: 50\n    ingress:\n      external:\n        - protocol: https\n          bind: orders.example.com\n    egress:\n      endpoints:\n        - bar\n  - name: bar\n    source: ./fn\n    entry_point: Run\n    resources:\n      memory: 128MiB\n      cpu: 0.5\n      max_replicas: 50\n    ingress:\n      external:\n        - protocol: https\n          bind: orders.example.com\n    egress:\n      endpoints:\n        - foo\n"
	err := Validate([]byte(input), dir)
	if err == nil {
		t.Error("expected error")
	}
	ve, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}
	found := false
	for _, f := range ve.Failures {
		if strings.Contains(f.Message, "duplicate bind") {
			found = true
		}
	}
	if !found {
		t.Error("expected duplicate bind failure")
	}
}
