package logs

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	logpb "github.com/asymmetric-effort/zombie/proto/log"
)

// TestWriteParquetFileCreatesFile verifies that writeParquetFile produces
// a file on disk.
func TestWriteParquetFileCreatesFile(t *testing.T) {
	dir := t.TempDir()

	records := []*logpb.LogRecord{
		{
			TimestampUnixNano: time.Now().UnixNano(),
			Severity:          logpb.Severity_SEVERITY_INFORMATIONAL,
			Message:           []byte("test message"),
			StructuredData:    map[string][]byte{"host": []byte("node-1")},
		},
	}

	n, path, err := writeParquetFile(dir, []byte("test-svc"), records)
	if err != nil {
		t.Fatalf("writeParquetFile: %v", err)
	}
	if n <= 0 {
		t.Errorf("bytes written = %d, want > 0", n)
	}
	if len(path) == 0 {
		t.Fatal("path is empty")
	}

	info, err := os.Stat(string(path))
	if err != nil {
		t.Fatalf("stat %s: %v", string(path), err)
	}
	if info.Size() != n {
		t.Errorf("file size = %d, writeParquetFile reported %d", info.Size(), n)
	}
}

// TestWriteParquetFileHasMagic verifies that the file starts and ends
// with the Parquet magic bytes PAR1.
func TestWriteParquetFileHasMagic(t *testing.T) {
	dir := t.TempDir()

	records := []*logpb.LogRecord{
		{
			TimestampUnixNano: 12345,
			Severity:          logpb.Severity_SEVERITY_DEBUG,
			Message:           []byte("magic check"),
		},
	}

	_, path, err := writeParquetFile(dir, []byte("magic-svc"), records)
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(string(path))
	if err != nil {
		t.Fatal(err)
	}

	if len(data) < 8 {
		t.Fatal("file too small")
	}

	if !bytes.Equal(data[:4], parquetMagic) {
		t.Errorf("missing leading magic: got %x", data[:4])
	}
	if !bytes.Equal(data[len(data)-4:], parquetMagic) {
		t.Errorf("missing trailing magic: got %x", data[len(data)-4:])
	}
}

// TestWriteParquetFileEmptyRecords verifies that an empty record slice
// does not produce a file.
func TestWriteParquetFileEmptyRecords(t *testing.T) {
	dir := t.TempDir()

	n, path, err := writeParquetFile(dir, []byte("empty-svc"), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != 0 {
		t.Errorf("bytes = %d, want 0", n)
	}
	if path != nil {
		t.Errorf("path = %q, want nil", string(path))
	}
}

// TestWriteParquetFileMultipleRecords verifies writing multiple records.
func TestWriteParquetFileMultipleRecords(t *testing.T) {
	dir := t.TempDir()

	records := []*logpb.LogRecord{
		{
			TimestampUnixNano: 100,
			Severity:          logpb.Severity_SEVERITY_ERROR,
			Message:           []byte("error one"),
		},
		{
			TimestampUnixNano: 200,
			Severity:          logpb.Severity_SEVERITY_WARNING,
			Message:           []byte("warning two"),
			StructuredData:    map[string][]byte{"k": []byte("v")},
		},
		{
			TimestampUnixNano: 300,
			Severity:          logpb.Severity_SEVERITY_NOTICE,
			Message:           []byte("notice three"),
		},
	}

	n, path, err := writeParquetFile(dir, []byte("multi-svc"), records)
	if err != nil {
		t.Fatal(err)
	}
	if n <= 0 {
		t.Error("expected positive byte count")
	}

	// Verify file exists and is a valid parquet (at least starts/ends with magic).
	data, err := os.ReadFile(string(path))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data[:4], parquetMagic) || !bytes.Equal(data[len(data)-4:], parquetMagic) {
		t.Error("missing parquet magic bytes")
	}
}

// TestWriteParquetFileSeparateLoggers verifies that different loggers
// produce different files.
func TestWriteParquetFileSeparateLoggers(t *testing.T) {
	dir := t.TempDir()

	records := []*logpb.LogRecord{
		{TimestampUnixNano: 1, Severity: logpb.Severity_SEVERITY_DEBUG, Message: []byte("x")},
	}

	_, p1, err := writeParquetFile(dir, []byte("logger-x"), records)
	if err != nil {
		t.Fatal(err)
	}
	_, p2, err := writeParquetFile(dir, []byte("logger-y"), records)
	if err != nil {
		t.Fatal(err)
	}

	if bytes.Equal(p1, p2) {
		t.Error("different loggers produced the same file path")
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	names := make(map[string]bool)
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".parquet" {
			names[e.Name()] = true
		}
	}
	if len(names) < 2 {
		t.Errorf("expected at least 2 parquet files, got %d", len(names))
	}
}
