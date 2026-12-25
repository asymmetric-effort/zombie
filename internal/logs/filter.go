package logs

import (
	"bytes"

	logpb "github.com/asymmetric-effort/zombie/proto/log"
)

// encryptionKeywords lists byte patterns that indicate encryption-related
// content. Any log record whose message contains one of these (case-insensitive)
// is blocked unless it matches an allowed exception.
var encryptionKeywords = [][]byte{
	[]byte("encrypt"),
	[]byte("decrypt"),
	[]byte("cipher"),
	[]byte("gpg"),
	[]byte("private key"),
	[]byte("secret key"),
	[]byte("certificate key"),
	[]byte("encryption key"),
	[]byte("aes key"),
	[]byte("rsa key"),
	[]byte("tls key"),
	[]byte("key material"),
	[]byte("keystore"),
	[]byte("key pair"),
}

// allowedExceptions lists byte prefixes that are permitted even when they
// contain an encryption keyword. For example "certificate renewal failed"
// is allowed so operators can see domain renewal errors.
var allowedExceptions = [][]byte{
	[]byte("certificate renewal failed"),
}

// SanitizeLogRecord checks whether a log record contains encryption-related
// content. It returns true if the record is safe to pass through. If the
// record is blocked the message is replaced with a sanitised placeholder
// and false is returned.
func SanitizeLogRecord(record *logpb.LogRecord) bool {
	if record == nil {
		return true
	}

	msg := bytes.ToLower(record.GetMessage())
	if !containsEncryptionKeyword(msg) {
		return true
	}

	// Check allowed exceptions.
	for _, ex := range allowedExceptions {
		if bytes.Contains(msg, ex) {
			return true
		}
	}

	// Block: replace message with sanitised placeholder.
	record.Message = []byte("log record redacted: contained encryption-related content")
	return false
}

// containsEncryptionKeyword reports whether msg contains any encryption
// keyword (case-insensitive comparison already done by caller lowering msg).
func containsEncryptionKeyword(lower []byte) bool {
	for _, kw := range encryptionKeywords {
		if bytes.Contains(lower, kw) {
			return true
		}
	}
	return false
}

// SanitizeLogRecords filters a slice of log records in place, returning
// the count of blocked records.
func SanitizeLogRecords(records []*logpb.LogRecord) int {
	blocked := 0
	for _, r := range records {
		if !SanitizeLogRecord(r) {
			blocked++
		}
	}
	return blocked
}
