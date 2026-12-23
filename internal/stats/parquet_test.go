package stats

import (
	"os"
	"path/filepath"
	"testing"

	pb "github.com/asymmetric-effort/zombie/proto/stats"
	"github.com/parquet-go/parquet-go"
)

func TestParquetWriterAllTypes(t *testing.T) {
	tmpDir := t.TempDir()

	pw, err := NewParquetWriter([]byte(tmpDir), []byte("all-types"))
	if err != nil {
		t.Fatalf("NewParquetWriter: %v", err)
	}

	msg := &pb.StatsMessage{
		Healthy:   true,
		Heartbeat: 100,
		Entries: []*pb.StatsEntry{
			{Key: []byte("i32"), Value: &pb.StatsValue{Value: &pb.StatsValue_Int32Value{Int32Value: -42}}},
			{Key: []byte("i64"), Value: &pb.StatsValue{Value: &pb.StatsValue_Int64Value{Int64Value: -100000}}},
			{Key: []byte("u32"), Value: &pb.StatsValue{Value: &pb.StatsValue_Uint32Value{Uint32Value: 42}}},
			{Key: []byte("u64"), Value: &pb.StatsValue{Value: &pb.StatsValue_Uint64Value{Uint64Value: 100000}}},
			{Key: []byte("f32"), Value: &pb.StatsValue{Value: &pb.StatsValue_FloatValue{FloatValue: 3.14}}},
			{Key: []byte("f64"), Value: &pb.StatsValue{Value: &pb.StatsValue_DoubleValue{DoubleValue: 2.718281828}}},
			{Key: []byte("b"), Value: &pb.StatsValue{Value: &pb.StatsValue_BoolValue{BoolValue: true}}},
		},
	}

	if err := pw.Write(msg); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := pw.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Read back the Parquet file.
	nsDir := filepath.Join(tmpDir, "all-types")
	entries, err := os.ReadDir(nsDir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("expected at least one Parquet file")
	}

	filePath := filepath.Join(nsDir, entries[0].Name())
	rows, err := parquet.ReadFile[StatsRecord](filePath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	if len(rows) != 7 {
		t.Fatalf("expected 7 rows, got %d", len(rows))
	}

	// Verify each type.
	typeChecks := map[string]bool{
		"int32":  false,
		"int64":  false,
		"uint32": false,
		"uint64": false,
		"float":  false,
		"double": false,
		"bool":   false,
	}
	for _, row := range rows {
		typeChecks[row.ValueType] = true
		switch row.ValueType {
		case "int32":
			if row.Int32Value != -42 {
				t.Errorf("int32: expected -42, got %d", row.Int32Value)
			}
		case "int64":
			if row.Int64Value != -100000 {
				t.Errorf("int64: expected -100000, got %d", row.Int64Value)
			}
		case "uint32":
			if row.Uint32Value != 42 {
				t.Errorf("uint32: expected 42, got %d", row.Uint32Value)
			}
		case "uint64":
			if row.Uint64Value != 100000 {
				t.Errorf("uint64: expected 100000, got %d", row.Uint64Value)
			}
		case "float":
			if row.FloatValue < 3.13 || row.FloatValue > 3.15 {
				t.Errorf("float: expected ~3.14, got %f", row.FloatValue)
			}
		case "double":
			if row.DoubleValue < 2.71 || row.DoubleValue > 2.72 {
				t.Errorf("double: expected ~2.718, got %f", row.DoubleValue)
			}
		case "bool":
			if !row.BoolValue {
				t.Error("bool: expected true")
			}
		}
		if row.Namespace != "all-types" {
			t.Errorf("namespace: expected all-types, got %s", row.Namespace)
		}
		if !row.Healthy {
			t.Error("expected healthy=true")
		}
		if row.Heartbeat != 100 {
			t.Errorf("expected heartbeat=100, got %d", row.Heartbeat)
		}
	}

	for vt, found := range typeChecks {
		if !found {
			t.Errorf("missing value type: %s", vt)
		}
	}
}

func TestParquetWriterNoEntries(t *testing.T) {
	tmpDir := t.TempDir()

	pw, err := NewParquetWriter([]byte(tmpDir), []byte("empty"))
	if err != nil {
		t.Fatalf("NewParquetWriter: %v", err)
	}

	msg := &pb.StatsMessage{Healthy: true, Heartbeat: 1}
	if err := pw.Write(msg); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := pw.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	nsDir := filepath.Join(tmpDir, "empty")
	entries, err := os.ReadDir(nsDir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("expected at least one Parquet file")
	}

	filePath := filepath.Join(nsDir, entries[0].Name())
	rows, err := parquet.ReadFile[StatsRecord](filePath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 row for health/heartbeat, got %d", len(rows))
	}
	if rows[0].ValueType != "none" {
		t.Errorf("expected value_type=none, got %s", rows[0].ValueType)
	}
}

func TestParquetWriterFileRotation(t *testing.T) {
	tmpDir := t.TempDir()

	pw, err := NewParquetWriter([]byte(tmpDir), []byte("rotate"))
	if err != nil {
		t.Fatalf("NewParquetWriter: %v", err)
	}

	// Write more than maxRowsPerFile entries to trigger rotation.
	for i := range maxRowsPerFile + 1 {
		msg := &pb.StatsMessage{
			Healthy:   true,
			Heartbeat: uint64(i),
			Entries: []*pb.StatsEntry{
				{Key: []byte("k"), Value: &pb.StatsValue{Value: &pb.StatsValue_Int32Value{Int32Value: int32(i)}}},
			},
		}
		if err := pw.Write(msg); err != nil {
			t.Fatalf("Write %d: %v", i, err)
		}
	}
	if err := pw.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	nsDir := filepath.Join(tmpDir, "rotate")
	entries, err := os.ReadDir(nsDir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	// We expect at least 2 files (initial + rotated).
	if len(entries) < 2 {
		t.Errorf("expected at least 2 Parquet files after rotation, got %d", len(entries))
	}

	if pw.FilesWritten() < 2 {
		t.Errorf("expected at least 2 files written, got %d", pw.FilesWritten())
	}
}

func TestParquetWriterBytesWritten(t *testing.T) {
	tmpDir := t.TempDir()

	pw, err := NewParquetWriter([]byte(tmpDir), []byte("bytes"))
	if err != nil {
		t.Fatalf("NewParquetWriter: %v", err)
	}

	msg := &pb.StatsMessage{
		Healthy: true,
		Entries: []*pb.StatsEntry{
			{Key: []byte("test"), Value: &pb.StatsValue{Value: &pb.StatsValue_Int64Value{Int64Value: 123}}},
		},
	}
	if err := pw.Write(msg); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := pw.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if pw.BytesWritten() <= 0 {
		t.Error("expected positive bytes written")
	}
}
