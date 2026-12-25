package logs

import (
	"bytes"
	"testing"

	logpb "github.com/asymmetric-effort/zombie/proto/log"
)

// TestSanitizeLogRecordBlocksEncryptionKey is a regression test verifying
// that log records containing encryption-related keywords are blocked.
// If the filter is removed, this test will fail.
func TestSanitizeLogRecordBlocksEncryptionKey(t *testing.T) {
	record := &logpb.LogRecord{
		TimestampUnixNano: 1,
		Severity:          logpb.Severity_SEVERITY_INFORMATIONAL,
		Message:           []byte("rotating encryption key for tenant abc"),
	}

	ok := SanitizeLogRecord(record)
	if ok {
		t.Error("expected record with 'encryption key' to be blocked")
	}

	expected := []byte("log record redacted: contained encryption-related content")
	if !bytes.Equal(record.GetMessage(), expected) {
		t.Errorf("message should be sanitized, got %q", record.GetMessage())
	}
}

// TestSanitizeLogRecordAllowsCertRenewalFailed is a regression test verifying
// that "certificate renewal failed" messages are allowed through even though
// they contain the word "certificate". If the exception is removed, this
// test will fail.
func TestSanitizeLogRecordAllowsCertRenewalFailed(t *testing.T) {
	record := &logpb.LogRecord{
		TimestampUnixNano: 1,
		Severity:          logpb.Severity_SEVERITY_WARNING,
		Message:           []byte("certificate renewal failed for example.com"),
	}

	ok := SanitizeLogRecord(record)
	if !ok {
		t.Error("expected 'certificate renewal failed for example.com' to be allowed")
	}

	if !bytes.Equal(record.GetMessage(), []byte("certificate renewal failed for example.com")) {
		t.Errorf("message should not be modified, got %q", record.GetMessage())
	}
}

// TestSanitizeLogRecordBlocksVariousKeywords verifies all encryption
// keywords are caught.
func TestSanitizeLogRecordBlocksVariousKeywords(t *testing.T) {
	keywords := []string{
		"starting encrypt process",
		"decrypt failed on block",
		"cipher suite negotiation",
		"gpg signature verified",
		"loaded private key from disk",
		"secret key rotation complete",
		"certificate key mismatch",
		"aes key derivation",
		"rsa key generation",
		"tls key exchange",
		"key material exported",
		"writing to keystore",
		"generating key pair",
	}

	for _, msg := range keywords {
		record := &logpb.LogRecord{
			TimestampUnixNano: 1,
			Severity:          logpb.Severity_SEVERITY_INFORMATIONAL,
			Message:           []byte(msg),
		}

		ok := SanitizeLogRecord(record)
		if ok {
			t.Errorf("expected message %q to be blocked", msg)
		}
	}
}

// TestSanitizeLogRecordAllowsSafeMessages verifies normal messages pass.
func TestSanitizeLogRecordAllowsSafeMessages(t *testing.T) {
	messages := []string{
		"function started successfully",
		"request completed in 42ms",
		"connection established to host-2",
		"parquet file written",
		"health check passed",
	}

	for _, msg := range messages {
		record := &logpb.LogRecord{
			TimestampUnixNano: 1,
			Severity:          logpb.Severity_SEVERITY_INFORMATIONAL,
			Message:           []byte(msg),
		}

		ok := SanitizeLogRecord(record)
		if !ok {
			t.Errorf("expected message %q to be allowed", msg)
		}
	}
}

// TestSanitizeLogRecordNil verifies nil record is safe.
func TestSanitizeLogRecordNil(t *testing.T) {
	ok := SanitizeLogRecord(nil)
	if !ok {
		t.Error("expected nil record to be safe")
	}
}

// TestSanitizeLogRecordCaseInsensitive verifies case-insensitive matching.
func TestSanitizeLogRecordCaseInsensitive(t *testing.T) {
	record := &logpb.LogRecord{
		TimestampUnixNano: 1,
		Severity:          logpb.Severity_SEVERITY_INFORMATIONAL,
		Message:           []byte("ENCRYPTION KEY rotated"),
	}

	ok := SanitizeLogRecord(record)
	if ok {
		t.Error("expected case-insensitive match for 'ENCRYPTION KEY'")
	}
}

// TestSanitizeLogRecords verifies batch filtering and blocked count.
func TestSanitizeLogRecords(t *testing.T) {
	records := []*logpb.LogRecord{
		{TimestampUnixNano: 1, Message: []byte("safe message")},
		{TimestampUnixNano: 2, Message: []byte("encryption key rotated")},
		{TimestampUnixNano: 3, Message: []byte("another safe message")},
		{TimestampUnixNano: 4, Message: []byte("private key loaded")},
	}

	blocked := SanitizeLogRecords(records)
	if blocked != 2 {
		t.Errorf("expected 2 blocked records, got %d", blocked)
	}

	redacted := []byte("log record redacted: contained encryption-related content")
	if !bytes.Equal(records[1].GetMessage(), redacted) {
		t.Errorf("record 1 should be redacted, got %q", records[1].GetMessage())
	}
	if !bytes.Equal(records[3].GetMessage(), redacted) {
		t.Errorf("record 3 should be redacted, got %q", records[3].GetMessage())
	}
	if !bytes.Equal(records[0].GetMessage(), []byte("safe message")) {
		t.Errorf("record 0 should be unchanged, got %q", records[0].GetMessage())
	}
}

// TestContainsEncryptionKeyword verifies the internal keyword check.
func TestContainsEncryptionKeyword(t *testing.T) {
	if !containsEncryptionKeyword([]byte("some encrypt text")) {
		t.Error("expected true for 'encrypt'")
	}
	if containsEncryptionKeyword([]byte("normal message")) {
		t.Error("expected false for normal message")
	}
}
